package core

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// The board of a project that people share. Every card belongs to one Kandoo:
// that of the role that does the work, or of whoever made it for nobody yet.
// The others have a copy to look at and send their wishes, see wishes.go.

// farKeeps is how long a task that ended stays on the board of a colleague.
//
// shortcut: a colleague who is away for longer never hears how it ended, keep
// what they have not seen yet if that is ever missed.
const farKeeps = 30 * 24 * time.Hour

// maxCard keeps a card, and what is said about one, within a frame of the link.
const maxCard = 4 << 20

// BoardChoice is whether the tasks of a share are shown to the peer.
type BoardChoice string

const (
	BoardUnasked BoardChoice = ""
	BoardOn      BoardChoice = "on"
	BoardOff     BoardChoice = "off"
	boardOpen    BoardChoice = "open" // BoardUnasked on its way: an old Kandoo says nothing at all
)

// Board is what a device of a peer gets to see of the tasks in a share.
type Board struct {
	ShareID string
	Jobs    map[string]json.RawMessage
}

// wireJob is a card on its way to another person. Everybody in it, also the
// owner, goes by their id. What is not here stays at home: what the agent asks
// its user. Of the files it has the names, see jobfiles.go.
type wireJob struct {
	ID        string            `json:"id"`
	Num       int               `json:"num"`
	ProjectID string            `json:"project"`
	RoleID    string            `json:"role,omitempty"`
	FromRole  string            `json:"from,omitempty"`
	By        string            `json:"by"` // the person who asked, or whose role did
	Manual    bool              `json:"manual,omitempty"`
	MessageID string            `json:"message,omitempty"`
	Title     string            `json:"title"`
	Body      string            `json:"body,omitempty"`
	Checks    []Check           `json:"checks,omitempty"`
	Steps     []Check           `json:"steps,omitempty"`
	Files     []wireFile        `json:"files,omitempty"`
	Urgent    bool              `json:"urgent,omitempty"`
	Rank      int               `json:"rank,omitempty"`
	Waits     []Wait            `json:"waits,omitempty"`
	Follows   *JobRef           `json:"follows,omitempty"`
	Next      []JobRef          `json:"next,omitempty"`
	State     JobState          `json:"state"`
	Reason    string            `json:"reason,omitempty"`
	ForUser   bool              `json:"for_user,omitempty"`
	Asked     bool              `json:"asked,omitempty"`
	Live      bool              `json:"live,omitempty"`
	Rounds    int               `json:"rounds,omitempty"`
	Worked    int64             `json:"worked,omitempty"`
	Since     int64             `json:"since"`
	CreatedAt int64             `json:"created"`
	StartedAt int64             `json:"started,omitempty"`
	DoneAt    int64             `json:"done,omitempty"`
	Log       []wireEntry       `json:"log,omitempty"`
	Names     map[string]string `json:"names,omitempty"`      // of the people and roles in it
	Owner     string            `json:"owner,omitempty"`      // the person who has it, when that is not the sender
	OwnerName string            `json:"owner_name,omitempty"` //
}

type wireEntry struct {
	ID    string   `json:"id"`
	At    int64    `json:"at"`
	Who   string   `json:"who"`
	Kind  string   `json:"kind"`
	State JobState `json:"state"`
	Text  string   `json:"text,omitempty"`
}

// atHome are the lines of a history that others see without their text: what
// the agent and its user say to each other, and names of messages.
var atHome = []string{"question", "answer", "command", "plan", "allow", "deny", "free", "lost", "run"}

// SetBoard decides whether the peer of a share sees the tasks in it.
func (c *Core) SetBoard(ctx context.Context, shareID string, on bool) error {
	choice := BoardOff
	if on {
		choice = BoardOn
	}
	return c.update(ctx, `UPDATE share SET board = ? WHERE id = ? AND NOT ended`, choice, shareID)
}

// seesBoard says whether a colleague sees the tasks of a project and can say
// something about them.
func seesBoard(ctx context.Context, q querier, peerID, projectID string) (yes bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM share s WHERE NOT s.ended AND s.peer_id = ?1 AND s.board = ?2 AND s.their_board <> ''
		AND (s.project_id = ?3 OR s.workspace_id <> '' AND s.workspace_id = (SELECT workspace_id FROM project WHERE id = ?3)))`,
		peerID, BoardOn, projectID).Scan(&yes)
	return yes, err
}

func projectsOf(p Part) []string {
	ids := []string{}
	for _, x := range p.Projects {
		ids = append(ids, x.ID)
	}
	return ids
}

/* ---------- on the way out ---------- */

// Boards lists what a device of a peer may see now, for every share with it.
func (c *Core) Boards(ctx context.Context, deviceID string) ([]Board, error) {
	all, err := shares(ctx, c.db, `WHERE NOT ended`)
	if err != nil {
		return nil, err
	}
	var out []Board
	var w *cardWriter
	for _, s := range all {
		if s.DeviceID != deviceID {
			continue
		}
		b := Board{ShareID: s.ID, Jobs: map[string]json.RawMessage{}}
		if s.Board == BoardOn {
			if w == nil {
				if w, err = c.newCardWriter(ctx, c.db); err != nil {
					return nil, err
				}
			}
			if err := c.fillBoard(ctx, w, s, all, b.Jobs); errors.Is(err, ErrNotFound) {
				continue // its workspace is being removed
			} else if err != nil {
				return nil, err
			}
		}
		out = append(out, b)
	}
	return out, nil
}

func (c *Core) fillBoard(ctx context.Context, w *cardWriter, s Share, all []Share, to map[string]json.RawMessage) error {
	part, err := partOf(ctx, c.db, s.WorkspaceID, s.ProjectID)
	if err != nil {
		return err
	}
	in := projectsOf(part)
	own, err := jobs(ctx, c.db, `WHERE j.device_id = '' AND j.project_id IN (SELECT value FROM json_each(?)) AND (j.state NOT IN (?, ?) OR j.done_at > ?)`,
		toJSON(in), JobDone, JobDropped, c.now().Add(-farKeeps).UnixMilli())
	if err != nil {
		return err
	}
	for _, j := range own {
		x, err := w.write(ctx, j, s.PeerID, in)
		if err != nil {
			return err
		}
		if card := toJSON(x); len(card) > maxCard {
			for i := range x.Log {
				x.Log[i].Text = ""
			}
		}
		// shortcut: a task whose own text is larger than that is not shown to
		// others at all, cut it once they can tell that it is cut.
		if card := toJSON(x); len(card) <= maxCard {
			to[j.ID] = json.RawMessage(card)
		}
	}
	if !s.Own {
		return nil
	}
	// Two people with whom this user shares the same project do not know each
	// other, so what one shows goes on to the other from here.
	for _, o := range all {
		if !o.Own || o.PeerID == s.PeerID {
			continue
		}
		far, err := list(ctx, c.db, scanString, `SELECT data FROM far_job WHERE share_id = ? AND project_id IN (SELECT value FROM json_each(?))`, o.ID, toJSON(in))
		if err != nil {
			return err
		}
		for _, data := range far {
			var x wireJob
			if err := fromJSON(data, &x); err != nil {
				return err
			}
			if x.Owner != "" || to[x.ID] != nil {
				continue // it came to that one from somebody else
			}
			x.Owner, x.OwnerName = o.PeerID, w.names[o.PeerID]
			for i := range x.Waits {
				if x.Waits[i].Message != "" {
					x.Waits[i].Name = ""
				}
			}
			to[x.ID] = json.RawMessage(toJSON(x))
		}
	}
	return nil
}

// cardWriter turns own jobs into what others see.
type cardWriter struct {
	q     querier
	me    string
	names map[string]string
	open  map[string]bool // sessions
}

func (c *Core) newCardWriter(ctx context.Context, q querier) (*cardWriter, error) {
	w := &cardWriter{q: q, me: c.Identity().ID(), open: map[string]bool{}}
	sessions, err := list(ctx, q, scanString, `SELECT id FROM session`)
	if err != nil {
		return nil, err
	}
	for _, id := range sessions {
		w.open[id] = true
	}
	w.names, err = nameBook(ctx, q)
	if err != nil {
		return nil, err
	}
	me, err := c.Profile(ctx)
	w.names[w.me] = me.Name
	return w, err
}

// nameBook has every role and person this Kandoo knows, by id.
func nameBook(ctx context.Context, q querier) (map[string]string, error) {
	type entry struct{ id, name string }
	all, err := list(ctx, q, func(scan func(...any) error) (entry, error) {
		var e entry
		return e, scan(&e.id, &e.name)
	}, `SELECT remote_role_id, remote_role FROM channel WHERE peer_id IS NOT NULL
		UNION ALL SELECT id, name FROM role UNION ALL SELECT id, name FROM peer`)
	out := map[string]string{}
	for _, e := range all {
		out[e.id] = e.name
	}
	return out, err
}

func (w *cardWriter) write(ctx context.Context, j Job, peerID string, in []string) (wireJob, error) {
	x := wireJob{ID: j.ID, Num: j.Num, ProjectID: j.ProjectID, RoleID: j.RoleID, FromRole: j.FromRole, By: cmp.Or(j.AskedBy, w.me), Manual: j.Manual, MessageID: j.MessageID,
		Title: j.Title, Body: j.Body, Checks: j.Checks, Steps: j.Steps, Files: wireFiles(j.Files), Urgent: j.Urgent, Follows: j.Follows, Next: j.Next, State: j.State, Reason: j.Reason, ForUser: j.ForUser,
		Asked: j.Asked, Live: w.open[j.Session], Rounds: j.Rounds, Worked: j.Worked, Since: j.Since.UnixMilli(), CreatedAt: j.CreatedAt.UnixMilli(), Names: map[string]string{}}
	if j.State == JobReady {
		x.Rank = j.Rank // elsewhere it only says how this user likes the column
	}
	if !j.StartedAt.IsZero() {
		x.StartedAt = j.StartedAt.UnixMilli()
	}
	if !j.DoneAt.IsZero() {
		x.DoneAt = j.DoneAt.UnixMilli()
	}
	for _, wait := range j.Waits {
		known := false
		// The name of a message or of a task elsewhere is not the business of everybody.
		if err := w.q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM message m JOIN channel c ON c.id = m.channel_id WHERE m.id = ?1 AND c.peer_id = ?2)
			OR EXISTS (SELECT 1 FROM job WHERE id = ?3 AND project_id IN (SELECT value FROM json_each(?4)))`,
			wait.Message, peerID, wait.Job, toJSON(in)).Scan(&known); err != nil {
			return x, err
		}
		if !known {
			wait.Name = ""
		}
		x.Waits = append(x.Waits, wait)
	}
	who := []string{j.RoleID, j.FromRole, x.By}
	for _, l := range j.Log {
		e := wireEntry{ID: l.ID, At: l.At.UnixMilli(), Who: cmp.Or(l.Who, w.me), Kind: l.Kind, State: l.State, Text: l.Text}
		if slices.Contains(atHome, l.Kind) || l.Kind == "edit" { // the text before an edit is shown nowhere
			e.Text = ""
		}
		x.Log, who = append(x.Log, e), append(who, e.Who)
	}
	for _, id := range who {
		if name := w.names[id]; name != "" {
			x.Names[id] = name
		}
	}
	return x, nil
}

/* ---------- on the way in ---------- */

var (
	jobStates = []JobState{JobInbox, JobReady, JobDoing, JobWaiting, JobReview, JobDone, JobDropped}
	// entryKinds are those of JobEntry.
	entryKinds = []string{"made", "move", "edit", "ask", "note", "report", "result", "back", "ok", "cancel", "question", "command", "answer", "allow", "deny", "free", "lost", "left"}
)

// parseJob is the one gate for a card of somebody else. The interface and the
// agents take everything that is not a text for what it says it is.
func parseJob(data []byte) (wireJob, error) {
	var x wireJob
	if err := json.Unmarshal(data, &x); err != nil {
		return x, fmt.Errorf("card: %w", errors.Join(ErrInvalid, err))
	}
	x.Log = slices.DeleteFunc(x.Log, func(l wireEntry) bool { return !slices.Contains(entryKinds, l.Kind) }) // a newer Kandoo may know more
	x.Files = slices.DeleteFunc(x.Files, func(f wireFile) bool { return !f.file().sound() })
	x.Files = x.Files[:min(len(x.Files), maxJobFiles)]
	orNone := func(id string) bool { return id == "" || validID(id) }
	person := func(id string) bool { _, err := PublicKey(id); return err == nil }
	ok := validID(x.ID) && strings.TrimSpace(x.Title) != "" && slices.Contains(jobStates, x.State) && person(x.By) && (x.Owner == "" || person(x.Owner)) &&
		orNone(x.RoleID) && orNone(x.FromRole) && orNone(x.MessageID) &&
		(x.Follows == nil || validID(x.Follows.ID)) && !slices.ContainsFunc(x.Next, func(r JobRef) bool { return !validID(r.ID) }) &&
		!slices.ContainsFunc(x.Waits, func(w Wait) bool { return !orNone(w.Job) || !orNone(w.Message) }) &&
		!slices.ContainsFunc(x.Log, func(l wireEntry) bool {
			return !validID(l.ID) || !slices.Contains(jobStates, l.State) || l.Who != ByKandoo && !validID(l.Who) && !person(l.Who)
		})
	if !ok {
		return x, fmt.Errorf("card: %w", ErrInvalid)
	}
	return x, nil
}

// ReceiveBoard takes cards of a peer. all names every card there is, so that
// the others go away; it is nil while more are on their way.
func (c *Core) ReceiveBoard(ctx context.Context, peerID, shareID string, cards []json.RawMessage, all []string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		found, err := shares(ctx, tx, `WHERE id = ? AND peer_id = ? AND NOT ended`, shareID, peerID)
		if err != nil || len(found) == 0 {
			return err
		}
		mine, err := partOf(ctx, tx, found[0].WorkspaceID, found[0].ProjectID)
		if err != nil {
			return err
		}
		var over []string
		for _, data := range cards {
			x, err := parseJob(data)
			if err != nil {
				return err
			}
			if _, ok := mine.project(x.ProjectID); !ok {
				continue // the user took that project out
			}
			// One that was over before it was ever here is no news, unless it was asked for from here.
			if _, err := tx.ExecContext(ctx, `INSERT INTO far_job (share_id, id, project_id, message_id, data, seen)
				VALUES (?1, ?2, ?3, ?4, ?5, ?6 AND NOT EXISTS (SELECT 1 FROM job_wish WHERE here AND job_id = ?2))
				ON CONFLICT (share_id, id) DO UPDATE SET project_id = excluded.project_id, message_id = excluded.message_id, data = excluded.data, seen = seen AND ?6`,
				shareID, x.ID, x.ProjectID, x.MessageID, toJSON(x), x.State == JobDropped); err != nil {
				return err
			}
			if x.State == JobDone || x.State == JobDropped {
				over = append(over, x.ID)
			}
		}
		if all != nil {
			gone, err := list(ctx, tx, scanString, `DELETE FROM far_job WHERE share_id = ? AND id NOT IN (SELECT value FROM json_each(?)) RETURNING id`, shareID, toJSON(all))
			if err != nil {
				return err
			}
			over = append(over, gone...)
		}
		// The card may be here before the yes is, see hearWishes.
		came, err := c.wishes(ctx, tx, `WHERE here AND share_id = ?1 AND kind = ?2 AND job_id IN (SELECT id FROM far_job WHERE share_id = ?1)`, shareID, WishNew)
		if err != nil {
			return err
		}
		for _, w := range came {
			if err := c.keepOwn(ctx, tx, w.ID, shareID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM job_wish WHERE id = ? AND here`, w.ID); err != nil {
				return err
			}
		}
		for _, id := range over {
			if err := c.waitsOver(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

/* ---------- reading ---------- */

// farJobs lists the cards of others that this Kandoo has a copy of.
func (c *Core) farJobs(ctx context.Context, q querier, where string, args ...any) ([]Job, error) {
	type row struct {
		job   Job
		share string
	}
	me := c.Identity().ID()
	rows, err := list(ctx, q, func(scan func(...any) error) (row, error) {
		var r row
		var data, peer, name string
		var seen bool
		if err := scan(&r.share, &data, &seen, &peer, &name); err != nil {
			return r, err
		}
		var x wireJob
		if err := fromJSON(data, &x); err != nil {
			return r, fmt.Errorf("read a card of %s: %w", r.share, err)
		}
		r.job = x.job(me)
		for _, f := range x.Files {
			f.ID = theirFile(peer, f.ID)
			r.job.Files = append(r.job.Files, f.file())
		}
		r.job.PeerID, r.job.Owner, r.job.Direct = cmp.Or(x.Owner, peer), cmp.Or(x.OwnerName, name), x.Owner == ""
		if !seen && r.job.Direct && r.job.Manual && r.job.AskedBy == "" {
			r.job.Ended = r.job.ended()
		}
		return r, nil
	}, `SELECT f.share_id, f.data, f.seen, s.peer_id, p.name FROM far_job f JOIN share s ON s.id = f.share_id JOIN peer p ON p.id = s.peer_id `+where, args...)
	if err != nil {
		return nil, err
	}
	// The same card can come straight and through somebody else.
	slices.SortStableFunc(rows, func(a, b row) int {
		if a.job.Direct != b.job.Direct {
			return map[bool]int{true: -1, false: 1}[a.job.Direct]
		}
		return 0
	})
	var out []Job
	seen := map[string]bool{}
	for _, r := range rows {
		if !seen[r.job.ID] && r.job.PeerID != me {
			seen[r.job.ID] = true
			out = append(out, r.job)
		}
	}
	return out, nil
}

// How a task ended that somebody else dropped.
const (
	EndRefused = "refused" // it was never allowed
	EndDropped = "dropped"
	EndClosed  = "closed" // it went with its channel
)

func (j Job) ended() string {
	n := len(j.Log)
	switch {
	case j.State != JobDropped || n == 0 || j.Log[n-1].Who == "":
		return ""
	case j.Log[n-1].Who == ByKandoo:
		return EndClosed
	case n > 1 && j.Log[n-2].State == JobInbox:
		return EndRefused
	}
	return EndDropped
}

// SeeJob puts a card away that a colleague dropped.
func (c *Core) SeeJob(ctx context.Context, id string) error {
	return c.update(ctx, `UPDATE far_job SET seen = 1 WHERE id = ? AND data ->> 'state' = ?`, id, JobDropped)
}

// job is the card as the one who looks at it sees it: "" stands for them.
func (x wireJob) job(me string) Job {
	person := func(id string) string {
		if id == me {
			return ""
		}
		return id
	}
	at := func(ms int64) time.Time {
		if ms <= 0 {
			return time.Time{}
		}
		return time.UnixMilli(ms)
	}
	j := Job{ID: x.ID, Num: x.Num, ProjectID: x.ProjectID, RoleID: x.RoleID, FromRole: x.FromRole, AskedBy: person(x.By), Manual: x.Manual, MessageID: x.MessageID,
		Title: x.Title, Body: x.Body, Checks: x.Checks, Steps: x.Steps, Files: []File{}, Urgent: x.Urgent, Rank: x.Rank, Waits: x.Waits, Follows: x.Follows, Next: x.Next, State: x.State, Reason: x.Reason, ForUser: x.ForUser,
		Asked: x.Asked, Live: x.Live, Rounds: x.Rounds, Worked: x.Worked, Since: at(x.Since), CreatedAt: at(x.CreatedAt), StartedAt: at(x.StartedAt), DoneAt: at(x.DoneAt), Names: x.Names}
	for _, l := range x.Log {
		j.Log = append(j.Log, JobEntry{ID: l.ID, At: at(l.At), Who: person(l.Who), Kind: l.Kind, State: l.State, Text: l.Text})
	}
	return j
}

func (c *Core) farJob(ctx context.Context, q querier, id string) (Job, error) {
	all, err := c.farJobs(ctx, q, `WHERE f.id = ?`, id)
	return one(all, err, "task")
}

// anyJob is a job of this Kandoo or the copy of one elsewhere.
func (c *Core) anyJob(ctx context.Context, q querier, id string) (Job, error) {
	j, err := job(ctx, q, id)
	if errors.Is(err, ErrNotFound) {
		return c.farJob(ctx, q, id)
	}
	return j, err
}

// anyJobOf is jobOf, also for a message to somebody else.
func (c *Core) anyJobOf(ctx context.Context, q querier, messageID string) (Job, bool, error) {
	j, ok, err := jobOf(ctx, q, messageID)
	if err != nil || ok || messageID == "" {
		return j, ok, err
	}
	all, err := c.farJobs(ctx, q, `WHERE f.message_id = ?`, messageID)
	if err != nil || len(all) == 0 {
		return Job{}, false, err
	}
	return all[0], true, nil
}

// Jobs lists every job in the order in which they should be done: as the user
// put them, then urgent ones, what another job held up, what came back from the
// check, then by age. The cards of colleagues are among them.
func (c *Core) Jobs(ctx context.Context) ([]Job, error) {
	own, err := jobs(ctx, c.db, ``)
	if err != nil {
		return nil, err
	}
	far, err := c.farJobs(ctx, c.db, ``)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	for i, j := range own {
		at[j.ID] = i
	}
	out := own
	for _, j := range far {
		if _, taken := at[j.ID]; !taken {
			at[j.ID] = len(out)
			out = append(out, j)
		}
	}
	if out, err = c.addWishes(ctx, out, at); err != nil {
		return nil, err
	}
	c.lookAll(out)
	if len(out) > len(own) {
		slices.SortStableFunc(out, inOrder)
	}
	return out, nil
}

// inOrder is the order of jobs, as the database has it.
func inOrder(a, b Job) int {
	first := func(a, b bool) int {
		switch {
		case a == b:
			return 0
		case a:
			return -1
		}
		return 1
	}
	return cmp.Or(first(a.Rank != 0, b.Rank != 0), cmp.Compare(a.Rank, b.Rank), first(a.Urgent, b.Urgent), first(len(a.Waits) > 0, len(b.Waits) > 0),
		first(a.Rounds > 0, b.Rounds > 0), cmp.Compare(a.ID, b.ID))
}

// Job is one of them.
func (c *Core) Job(ctx context.Context, id string) (Job, error) {
	if j, ok := c.looseJob(id); ok {
		return j, nil
	}
	j, err := c.anyJob(ctx, c.db, id)
	var all []Job
	at := map[string]int{}
	if err == nil {
		all, at = []Job{j}, map[string]int{id: 0}
	} else if !errors.Is(err, ErrNotFound) {
		return j, err
	}
	all, werr := c.addWishes(ctx, all, at)
	if werr != nil {
		return Job{}, werr
	}
	c.lookAll(all)
	if i, ok := at[id]; ok {
		return all[i], nil
	}
	return Job{}, err
}

// dropFarOutside forgets what others have in projects that this user took out of
// a share, and what is still to be asked of their roles there.
func (c *Core) dropFarOutside(ctx context.Context, tx *sql.Tx) error {
	all, err := shares(ctx, tx, `WHERE NOT ended`)
	if err != nil {
		return err
	}
	for _, s := range all {
		mine, err := partOf(ctx, tx, s.WorkspaceID, s.ProjectID)
		if err != nil {
			return err
		}
		roles := []string{}
		for _, p := range s.Theirs.Projects {
			if _, ok := mine.project(p.ID); !ok {
				for _, r := range p.Roles {
					roles = append(roles, r.RoleID)
				}
			}
		}
		in := toJSON(projectsOf(mine))
		if _, err := tx.ExecContext(ctx, `DELETE FROM job_wish WHERE here AND share_id = ?1 AND (kind = ?2 AND body ->> 'RoleID' IN (SELECT value FROM json_each(?3))
				OR job_id IN (SELECT id FROM far_job WHERE share_id = ?1 AND project_id NOT IN (SELECT value FROM json_each(?4))))`,
			s.ID, WishNew, toJSON(roles), in); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM far_job WHERE share_id = ? AND project_id NOT IN (SELECT value FROM json_each(?))`, s.ID, in); err != nil {
			return err
		}
	}
	return errors.Join(c.dropLines(ctx, tx), c.waitsOver(ctx, tx, ""))
}

// dropFar forgets what came with shares that ended.
func (c *Core) dropFar(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"far_job", "job_wish"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE share_id IN (SELECT id FROM share WHERE ended)`); err != nil {
			return err
		}
	}
	return c.waitsOver(ctx, tx, "")
}

// Diff lists the cards that are not as they were told before, all cards, and what
// is told once those are sent.
func (b Board) Diff(told map[string]string) (changed []string, all []string, now map[string]string) {
	now, all = make(map[string]string, len(b.Jobs)), []string{}
	for _, id := range slices.Sorted(maps.Keys(b.Jobs)) {
		all, now[id] = append(all, id), hashRow(b.Jobs[id])
		if told[id] != now[id] {
			changed = append(changed, id)
		}
	}
	return changed, all, now
}
