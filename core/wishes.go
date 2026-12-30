package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A wish is what one person wants changed about a card that another Kandoo
// has. It goes along with the news about the share until the other end has
// settled it, so a lost connection needs no repair.

const (
	WishNew    = "new" // a task by hand for a role of the other. The card gets the id of the wish
	WishNote   = "note"
	WishEdit   = "edit"
	WishDrop   = "drop"
	WishReview = "review"
)

// How far a wish has come; "" is on its way. One that was carried out is gone
// at the end that sent it.
const (
	WishWaits   = "waits"   // for the user at the other end
	WishRefused = "refused" // the reason says why
	wishDone    = "done"
)

// Reasons for a refusal that no person gave.
const (
	RefusedGone = "gone" // no such task or role
	RefusedLate = "late" // the task is past that step
	RefusedBad  = "bad"
)

type Wish struct {
	ID     string
	Here   bool // this user's, and else that of the colleague
	Kind   string
	Who    string // a role, or a person: "" for this user
	Status string
	Reason string
	At     time.Time
	WishBody
	share, job string
}

type WishBody struct {
	RoleID  string    `json:",omitempty"` // for a new task
	Title   *string   `json:",omitempty"`
	Body    *string   `json:",omitempty"`
	Checks  *[]string `json:",omitempty"`
	Urgent  *bool     `json:",omitempty"`
	Files   *[]File   `json:",omitempty"` // all that the task has then
	Follows string    `json:",omitempty"` // for a new task, the one it goes on from
	Text    string    `json:",omitempty"` // a note, or why the work goes back
	OK      bool      `json:",omitempty"`
	Failed  []int     `json:",omitempty"`
}

type wireWish struct {
	ID   string   `json:"id"`
	Job  string   `json:"job"`
	Kind string   `json:"kind"`
	Who  string   `json:"who"`
	At   int64    `json:"at"`
	Body WishBody `json:"body"`
}

type wireHeard struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func (c *Core) wishes(ctx context.Context, q querier, where string, args ...any) ([]Wish, error) {
	me := c.Identity().ID()
	return list(ctx, q, func(scan func(...any) error) (Wish, error) {
		var w Wish
		var at int64
		var body string
		if err := scan(&w.ID, &w.share, &w.job, &w.Here, &w.Kind, &w.Who, &body, &w.Status, &w.Reason, &at); err != nil {
			return w, err
		}
		if w.At = time.UnixMilli(at); w.Who == me {
			w.Who = ""
		}
		return w, fromJSON(body, &w.WishBody)
	}, `SELECT id, share_id, job_id, here, kind, who, body, status, reason, at FROM job_wish `+where+` ORDER BY id`, args...)
}

/* ---------- at the end that wants something ---------- */

// wish sends one about a card of a colleague.
func (c *Core) wish(ctx context.Context, j Job, who, kind string, b WishBody) (Job, error) {
	if !j.Direct {
		return Job{}, fmt.Errorf("this task comes from somebody you share nothing with, so you can only look at it: %w", ErrNotAllowed)
	}
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		if kind != WishNote {
			if j.AskedBy != "" || who != "" && who != j.FromRole {
				return fmt.Errorf("only who asked for the task can do that: %w", ErrNotAllowed)
			}
			open, err := c.wishes(ctx, tx, `WHERE here AND job_id = ? AND kind = ? AND status <> ?`, j.ID, kind, WishRefused)
			if err != nil {
				return err
			}
			for _, old := range open {
				if kind != WishEdit {
					return fmt.Errorf("the last one is still on its way: %w", ErrConflict)
				}
				// The last text counts. It takes along what only the one before it changed.
				b.Title, b.Body, b.Checks, b.Urgent, b.Files = cmp.Or(b.Title, old.Title), cmp.Or(b.Body, old.Body), cmp.Or(b.Checks, old.Checks), cmp.Or(b.Urgent, old.Urgent), cmp.Or(b.Files, old.Files)
				if _, err := tx.ExecContext(ctx, `DELETE FROM job_wish WHERE id = ?`, old.ID); err != nil {
					return err
				}
			}
		}
		share, err := list(ctx, tx, scanString, `SELECT share_id FROM far_job f JOIN share s ON s.id = f.share_id WHERE f.id = ? AND s.peer_id = ?`, j.ID, j.PeerID)
		id, err := one(share, err, "task")
		if err != nil {
			return err
		}
		w := Wish{ID: newID(), Here: true, Kind: kind, Who: who, At: c.now(), WishBody: b, share: id, job: j.ID}
		if kind == WishDrop {
			// Nobody has to answer any more what was wanted of this task before.
			if _, err := tx.ExecContext(ctx, `DELETE FROM job_wish WHERE here AND job_id = ? AND kind IN (?, ?) AND status <> ?`, j.ID, WishEdit, WishReview, WishRefused); err != nil {
				return err
			}
		}
		if kind == WishDrop && b.Text != "" {
			// The end of a task needs no yes, the words about it do.
			why := w
			why.ID, why.Kind, w.Text = newID(), WishNote, ""
			if err := c.insertWish(ctx, tx, why); err != nil {
				return err
			}
		}
		return c.insertWish(ctx, tx, w)
	})
	if err != nil {
		return Job{}, err
	}
	return c.Job(ctx, j.ID)
}

func (c *Core) insertWish(ctx context.Context, tx *sql.Tx, w Wish) error {
	body := toJSON(w.WishBody)
	if w.Here && len(body) > maxCard {
		return fmt.Errorf("this text is too long to send: %w", ErrInvalid)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO job_wish (id, share_id, job_id, here, kind, who, body, status, reason, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.share, w.job, w.Here, w.Kind, cmp.Or(w.Who, c.Identity().ID()), body, w.Status, w.Reason, w.At.UnixMilli())
	return err
}

// askJob asks a colleague to put a task on the board of one of their roles.
func (c *Core) askJob(ctx context.Context, n NewJob) (Job, error) {
	if len(n.After) > 0 {
		return Job{}, fmt.Errorf("a task for a colleague cannot wait for others: %w", ErrInvalid)
	}
	files, err := c.takeJobFiles(n.Files)
	if err != nil {
		return Job{}, err
	}
	id := newID()
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		all, err := shares(ctx, tx, `WHERE NOT ended`)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(s Share) bool { _, ok := s.Theirs.role(n.RoleID); return ok })
		if i < 0 {
			return fmt.Errorf("role: %w", ErrNotFound)
		}
		if all[i].TheirBoard != BoardOn {
			return fmt.Errorf("this colleague does not share the board: %w", ErrNotAllowed)
		}
		checks := []string{}
		for _, x := range checksOf(n.Checks) {
			checks = append(checks, x.Text)
		}
		return c.insertWish(ctx, tx, Wish{ID: id, Here: true, Kind: WishNew, At: c.now(), share: all[i].ID, job: id,
			WishBody: WishBody{RoleID: n.RoleID, Title: &n.Title, Body: &n.Body, Checks: &checks, Urgent: &n.Urgent, Files: &files, Follows: n.Follows}})
	})
	if err != nil {
		c.removeFiles(files)
		return Job{}, err
	}
	return c.Job(ctx, id)
}

// ForgetWish takes back a wish that is not settled, or puts a refused one away.
func (c *Core) ForgetWish(ctx context.Context, id string) error {
	return c.update(ctx, `DELETE FROM job_wish WHERE id = ? AND here`, id)
}

// addWishes hangs the open wishes on their cards. A task that is not at the
// colleague yet gets a card of its own.
func (c *Core) addWishes(ctx context.Context, all []Job, at map[string]int) ([]Job, error) {
	open, err := c.wishes(ctx, c.db, `WHERE here OR status = ?`, WishWaits)
	if err != nil || len(open) == 0 {
		return all, err
	}
	list, err := shares(ctx, c.db, `WHERE NOT ended`)
	if err != nil {
		return nil, err
	}
	for _, w := range open {
		i, ok := at[w.job]
		if !ok {
			s := slices.IndexFunc(list, func(s Share) bool { return s.ID == w.share })
			if s < 0 || w.Kind != WishNew || !w.Here {
				continue
			}
			r, _ := list[s].Theirs.role(w.RoleID)
			p := slices.IndexFunc(list[s].Theirs.Projects, func(p SharedProject) bool {
				return slices.ContainsFunc(p.Roles, func(r Remote) bool { return r.RoleID == w.RoleID })
			})
			if p < 0 {
				continue // that role is gone, and the refusal has nowhere to show
			}
			i, at[w.job] = len(all), len(all)
			all = append(all, Job{ID: w.job, ProjectID: list[s].Theirs.Projects[p].ID, RoleID: w.RoleID, Manual: true, Title: *w.Title, Body: *w.Body, Checks: checksOf(*w.Checks), Files: []File{}, Urgent: *w.Urgent,
				State: JobInbox, Since: w.At, CreatedAt: w.At, PeerID: list[s].PeerID, Owner: peerName(ctx, c.db, list[s].PeerID), Direct: true, Names: map[string]string{w.RoleID: r.Role}})
		}
		if w.Here && w.Files != nil {
			// What the card has already goes by the name it has there.
			for k, f := range *w.Files {
				if at := theirFile(all[i].PeerID, f.ID); slices.ContainsFunc(all[i].Files, func(o File) bool { return o.ID == at }) {
					(*w.Files)[k].ID = at
				}
			}
			if w.Kind == WishNew && all[i].Num == 0 {
				all[i].Files = *w.Files
			}
		}
		all[i].Wishes = append(all[i].Wishes, w)
	}
	return all, nil
}

/* ---------- at the end that has the card ---------- */

// lets says whether what a peer writes may reach the agent of a role before
// the user has seen it: only when no channel between them asks for a yes.
func lets(ctx context.Context, q querier, peerID, roleID string) (bool, error) {
	if roleID == "" {
		return false, nil
	}
	open, err := channels(ctx, q, `WHERE c.status = 'open' AND c.peer_id = ? AND r.id = ? AND r.device_id = ''`, peerID, roleID)
	if err != nil || len(open) == 0 {
		return false, err
	}
	for _, ch := range open {
		if me, ok := ch.side(roleID); !ok || arrival(me, Task) != Approved {
			return false, nil
		}
	}
	return true, nil
}

// receiveWishes takes the wishes of a peer, each by itself: one that cannot be
// met is refused and holds up nothing.
func (c *Core) receiveWishes(ctx context.Context, peerID string, n ShareNews) error {
	all, err := shares(ctx, c.db, `WHERE id = ? AND peer_id = ? AND NOT ended`, n.ID, peerID)
	if err != nil || len(all) == 0 {
		return err
	}
	ids := []string{}
	for _, w := range n.Wishes {
		ids = append(ids, w.ID)
		err := c.inTx(ctx, func(tx *sql.Tx) error { return c.takeWish(ctx, tx, all[0], w) })
		why := refusal(err)
		if err == nil {
			continue
		} else if why == "" {
			return err
		}
		if err := c.inTx(ctx, func(tx *sql.Tx) error {
			return c.insertWish(ctx, tx, Wish{ID: w.ID, Kind: w.Kind, Who: w.Who, At: time.UnixMilli(w.At), WishBody: w.Body, Status: WishRefused, Reason: why, share: n.ID, job: w.Job})
		}); err != nil {
			return err
		}
	}
	// What is not named any more has been heard, or was taken back.
	have, err := list(ctx, c.db, scanString, `SELECT id FROM job_wish WHERE NOT here AND share_id = ? AND id NOT IN (SELECT value FROM json_each(?))`, n.ID, toJSON(ids))
	if err != nil || len(have) == 0 {
		return err
	}
	return c.update(ctx, `DELETE FROM job_wish WHERE NOT here AND id IN (SELECT value FROM json_each(?))`, toJSON(have))
}

func refusal(err error) string {
	switch {
	case errors.Is(err, ErrNotFound):
		return RefusedGone
	case errors.Is(err, ErrWrongStatus):
		return RefusedLate
	case errors.Is(err, ErrInvalid), errors.Is(err, ErrNotAllowed), errors.Is(err, ErrElsewhere):
		return RefusedBad
	}
	return ""
}

func (c *Core) takeWish(ctx context.Context, tx *sql.Tx, s Share, x wireWish) error {
	if !validID(x.ID) {
		return nil // nothing that could be answered
	}
	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM job_wish WHERE id = ?)`, x.ID).Scan(&known); err != nil || known {
		return err
	}
	if s.Board != BoardOn {
		return ErrNotAllowed // the peer has not heard yet that it is hidden
	}
	if _, theirs := s.Theirs.role(x.Who); !theirs && x.Who != s.PeerID {
		// It may be a role they do not share, but have a channel with.
		var talks bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM channel WHERE status = 'open' AND peer_id = ? AND remote_role_id = ?)`, s.PeerID, x.Who).Scan(&talks); err != nil {
			return err
		} else if !talks {
			return ErrNotAllowed
		}
	}
	mine, err := partOf(ctx, tx, s.WorkspaceID, s.ProjectID)
	if err != nil {
		return err
	}
	w := Wish{ID: x.ID, Kind: x.Kind, Who: x.Who, At: time.UnixMilli(x.At), WishBody: x.Body, Status: wishDone, share: s.ID, job: x.Job}
	if w.Kind == WishNew {
		if w.Files != nil {
			files, err := asWeKnow(s.PeerID, nil, *w.Files)
			if err != nil {
				return err
			}
			w.Files = &files
		}
		w.job = w.ID
		if err := c.newFromPeer(ctx, tx, mine, s.PeerID, w); err != nil {
			return err
		}
		return c.insertWish(ctx, tx, w)
	}
	j, err := job(ctx, tx, w.job)
	if err != nil {
		return err
	}
	if _, in := mine.project(j.ProjectID); !in || j.DeviceID != "" {
		return ErrNotFound
	}
	if w.Kind != WishNote && j.AskedBy != s.PeerID {
		return ErrNotAllowed
	}
	if w.Files != nil {
		files, err := asWeKnow(s.PeerID, j.Files, *w.Files)
		if err != nil {
			return err
		}
		w.Files = &files
	}
	if w.Kind == WishDrop {
		w.Text = "" // it would reach the agent
	}
	if w.Kind == WishNote || w.Kind == WishEdit || w.Text != "" || len(w.Failed) > 0 {
		free, err := lets(ctx, tx, s.PeerID, j.RoleID)
		if err != nil {
			return err
		}
		if !free {
			if j.Over() && w.Kind != WishNote {
				return ErrWrongStatus
			}
			w.Status = WishWaits
			return c.insertWish(ctx, tx, w)
		}
	}
	if err := c.grant(ctx, tx, &j, w); err != nil {
		return err
	}
	return c.insertWish(ctx, tx, w)
}

func (c *Core) newFromPeer(ctx context.Context, tx *sql.Tx, mine Part, peerID string, w Wish) error {
	if _, ok := mine.role(w.RoleID); !ok {
		return fmt.Errorf("role: %w", ErrNotFound)
	}
	r, err := role(ctx, tx, w.RoleID)
	if err != nil {
		return err
	}
	j := Job{ID: w.ID, ProjectID: r.ProjectID, RoleID: r.ID, Manual: true, AskedBy: peerID, State: JobInbox}
	if w.Title != nil {
		j.Title = strings.TrimSpace(*w.Title)
	}
	if j.Title == "" || strings.ContainsAny(j.Title, "\r\n") {
		return ErrInvalid
	}
	if w.Body != nil {
		j.Body = strings.TrimSpace(*w.Body)
	}
	if w.Checks != nil {
		j.Checks = checksOf(*w.Checks)
	}
	if w.Urgent != nil {
		j.Urgent = *w.Urgent
	}
	if w.Files != nil {
		j.Files = *w.Files
	}
	if _, err := job(ctx, tx, j.ID); err == nil {
		return ErrInvalid
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	// The one it goes on from may be open again by now. The task counts all the same.
	if err := follow(ctx, tx, &j, w.Follows); err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalid) {
		return err
	}
	return c.insertJob(ctx, tx, &j, peerID)
}

// grant does what a colleague wishes.
func (c *Core) grant(ctx context.Context, tx *sql.Tx, j *Job, w Wish) error {
	switch w.Kind {
	case WishNote:
		return c.note(ctx, tx, j, w.Who, w.Text)
	case WishEdit:
		return c.edit(ctx, tx, j, w.Who, JobEdit{Title: w.Title, Body: w.Body, Checks: w.Checks, Urgent: w.Urgent, files: w.Files})
	case WishDrop:
		return c.move(ctx, tx, j, w.Who, JobDropped, "")
	case WishReview:
		return c.review(ctx, tx, j, w.Who, w.OK, w.Text, w.Failed)
	}
	return ErrInvalid // a newer Kandoo may know more
}

// AnswerWish is the user's yes or no to what a colleague wants.
func (c *Core) AnswerWish(ctx context.Context, id string, ok bool, reason string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		all, err := c.wishes(ctx, tx, `WHERE id = ? AND NOT here`, id)
		w, err := one(all, err, "wish")
		if err != nil {
			return err
		}
		if w.Status != WishWaits {
			return ErrWrongStatus
		}
		w.Status, w.Reason = WishRefused, strings.TrimSpace(reason)
		if ok {
			w.Status, w.Reason = wishDone, ""
			j, err := job(ctx, tx, w.job)
			if err != nil {
				return err
			}
			if err := c.grant(ctx, tx, &j, w); err != nil {
				return err
			}
		}
		return mustAffect(tx.ExecContext(ctx, `UPDATE job_wish SET status = ?, reason = ? WHERE id = ?`, w.Status, w.Reason, id))
	})
}

/* ---------- in the news about a share ---------- */

func (c *Core) addWishNews(ctx context.Context, n *ShareNews) error {
	all, err := c.wishes(ctx, c.db, `WHERE share_id = ?`, n.ID)
	if err != nil {
		return err
	}
	me := c.Identity().ID()
	for _, w := range all {
		switch {
		case !w.Here:
			if n.Heard == nil {
				n.Heard = map[string]wireHeard{}
			}
			n.Heard[w.ID] = wireHeard{Status: w.Status, Reason: w.Reason}
		case w.Status != WishRefused:
			n.Wishes = append(n.Wishes, wireWish{ID: w.ID, Job: w.job, Kind: w.Kind, Who: cmp.Or(w.Who, me), At: w.At.UnixMilli(), Body: w.WishBody})
		}
	}
	return nil
}

func (c *Core) hearWishes(ctx context.Context, tx *sql.Tx, n ShareNews) error {
	for id, h := range n.Heard {
		var err error
		switch h.Status {
		case wishDone:
			if err := c.keepOwn(ctx, tx, id, n.ID); err != nil {
				return err
			}
			// The card of a new task stays until the real one is here, see ReceiveBoard.
			_, err = tx.ExecContext(ctx, `DELETE FROM job_wish WHERE id = ? AND share_id = ? AND here AND (kind <> ? OR ?)`, id, n.ID, WishNew, n.Board != BoardOn)
		case WishWaits, WishRefused:
			_, err = tx.ExecContext(ctx, `UPDATE job_wish SET status = ?, reason = ? WHERE id = ? AND share_id = ? AND here`, h.Status, h.Reason, id, n.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
