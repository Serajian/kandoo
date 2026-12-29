package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Share is a workspace, or a single project, that this user and a peer both
// have. Each end owns its copy and tells the other what it has in there, so
// nothing of one person is ever changed by the other.
type Share struct {
	ID          string
	PeerID      string
	DeviceID    string // the device of the peer
	WorkspaceID string // the workspace that is shared with all its projects, or
	ProjectID   string // the only project that is. The id is the same at both ends
	Own         bool   // this end shared it, so its names lead
	Test        bool
	Ended       bool
	Board       BoardChoice // whether the peer sees the tasks here
	TheirBoard  BoardChoice // BoardUnasked while they have a Kandoo without a shared board
	Theirs      Part
	Asks        []Ask
}

// Part is what one end has in a share.
type Part struct {
	Name     string          `json:"name,omitempty"` // of the workspace
	Projects []SharedProject `json:"projects"`
}

type SharedProject struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Roles     []Remote `json:"roles"`
	FileCapMB int      `json:"cap,omitempty"`
}

func (p Part) role(id string) (Remote, bool) {
	for _, x := range p.Projects {
		if i := slices.IndexFunc(x.Roles, func(r Remote) bool { return r.RoleID == id }); i >= 0 {
			r := x.Roles[i]
			r.Project = x.Name
			return r, true
		}
	}
	return Remote{}, false
}

func (p Part) project(id string) (SharedProject, bool) {
	i := slices.IndexFunc(p.Projects, func(x SharedProject) bool { return x.ID == id })
	if i < 0 {
		return SharedProject{}, false
	}
	return p.Projects[i], true
}

// Ask is the wish for a channel between two roles of a share. Its id becomes
// the id of the channel.
type Ask struct {
	ID        string
	Here      bool // this end asked
	RoleID    string
	RemoteID  string // the role of the peer
	Guest     Remote // that role, when the peer asked with one they do not share
	FileCapMB int
	Status    AskStatus
}

// Other is the role of the peer that an ask is about, as long as it is there.
func (s Share) Other(a Ask) (Remote, bool) {
	if r, ok := s.Theirs.role(a.RemoteID); ok {
		return r, true
	}
	return a.Guest, a.Guest.RoleID != ""
}

type AskStatus string

const (
	Asked     AskStatus = "asked"
	Cancelled AskStatus = "cancelled"
	Accepted  AskStatus = "accepted"
	Declined  AskStatus = "declined"
)

// ShareNews is what one end tells the other about a share: always all of it, so
// that a lost connection needs no repair.
type ShareNews struct {
	ID      string               `json:"id"`
	Ended   bool                 `json:"ended,omitempty"`
	Part    Part                 `json:"part"`
	Asks    []wireAsk            `json:"asks,omitempty"`
	Lines   []wireLine           `json:"lines,omitempty"`
	Answers map[string]AskStatus `json:"answers,omitempty"`
	Board   BoardChoice          `json:"board,omitempty"`
	Wishes  []wireWish           `json:"wishes,omitempty"`
	Heard   map[string]wireHeard `json:"heard,omitempty"`
}

type wireAsk struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	Guest     Remote `json:"guest,omitzero"`
	FileCapMB int    `json:"cap"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

// Shares lists the ones that still go on.
func (c *Core) Shares(ctx context.Context) ([]Share, error) {
	return shares(ctx, c.db, `WHERE NOT ended`)
}

func shares(ctx context.Context, q querier, where string, args ...any) ([]Share, error) {
	all, err := list(ctx, q, func(scan func(...any) error) (Share, error) {
		var s Share
		var theirs string
		if err := scan(&s.ID, &s.PeerID, &s.DeviceID, &s.WorkspaceID, &s.ProjectID, &s.Own, &s.Test, &s.Ended, &s.Board, &s.TheirBoard, &theirs); err != nil {
			return s, err
		}
		return s, fromJSON(theirs, &s.Theirs)
	}, `SELECT id, peer_id, device_id, workspace_id, project_id, own, test, ended, board, their_board, theirs FROM share `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i].Asks, err = list(ctx, q, func(scan func(...any) error) (Ask, error) {
			var a Ask
			var guest string
			if err := scan(&a.ID, &a.Here, &a.RoleID, &a.RemoteID, &guest, &a.FileCapMB, &a.Status); err != nil {
				return a, err
			}
			return a, fromJSON(guest, &a.Guest)
		}, `SELECT id, here, role_id, remote_id, guest, file_cap_mb, status FROM ask WHERE share_id = ? ORDER BY id`, all[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

// PartOf is what a peer gets to see of a workspace or of one project: the names
// and the cards, never a folder.
func (c *Core) PartOf(ctx context.Context, workspaceID, projectID string) (Part, error) {
	return partOf(ctx, c.db, workspaceID, projectID)
}

func partOf(ctx context.Context, q querier, workspaceID, projectID string) (Part, error) {
	p := Part{Projects: []SharedProject{}}
	if (workspaceID == "") == (projectID == "") {
		return p, fmt.Errorf("share a workspace or a project: %w", ErrInvalid)
	}
	if workspaceID != "" {
		err := q.QueryRowContext(ctx, `SELECT name FROM workspace WHERE id = ? AND device_id = ''`, workspaceID).Scan(&p.Name)
		if errors.Is(err, sql.ErrNoRows) {
			return p, fmt.Errorf("workspace: %w", ErrNotFound)
		}
		if err != nil {
			return p, err
		}
	}
	projects, err := list(ctx, q, func(scan func(...any) error) (SharedProject, error) {
		x := SharedProject{Roles: []Remote{}}
		return x, scan(&x.ID, &x.Name, &x.FileCapMB)
	}, `SELECT p.id, p.name, COALESCE(p.file_cap_mb, w.file_cap_mb, 50) FROM project p LEFT JOIN workspace w ON w.id = p.workspace_id
		WHERE NOT p.removed AND p.device_id = '' AND (p.id = ?1 OR p.workspace_id = ?2) ORDER BY p.id`, projectID, workspaceID)
	if err != nil {
		return p, err
	}
	if projectID != "" && len(projects) == 0 {
		return p, fmt.Errorf("project: %w", ErrNotFound)
	}
	for _, x := range projects {
		roles, err := list(ctx, q, func(scan func(...any) error) (Remote, error) {
			r := Remote{Project: x.Name}
			return r, scan(&r.RoleID, &r.Role, &r.Card, &r.Avatar, &r.Nonstop)
		}, `SELECT id, name, card, avatar, nonstop FROM role WHERE project_id = ? AND NOT removed AND device_id = '' ORDER BY id`, x.ID)
		if err != nil {
			return p, err
		}
		x.Roles = append(x.Roles, roles...)
		p.Projects = append(p.Projects, x)
	}
	return p, nil
}

// NewShare is a share both people have agreed on.
type NewShare struct {
	ID          string
	Peer        Peer
	Device      Device
	WorkspaceID string
	ProjectID   string
	Own         bool
	Test        bool
	Theirs      Part // what the other end has in there; unknown to the end that shares
}

// OpenShare stores a share with a peer. The end that was invited gets the
// workspace and the projects too. Doing it twice changes nothing.
func (c *Core) OpenShare(ctx context.Context, n NewShare) (Share, error) {
	var s Share
	err := c.inTx(ctx, func(tx *sql.Tx) (err error) {
		s, err = c.openShare(ctx, tx, n)
		return err
	})
	return s, err
}

func (c *Core) openShare(ctx context.Context, tx *sql.Tx, n NewShare) (Share, error) {
	if !validID(n.ID) || (n.WorkspaceID == "") == (n.ProjectID == "") || !validID(n.WorkspaceID+n.ProjectID) || n.Device.ID == "" {
		return Share{}, fmt.Errorf("the share is incomplete: %w", ErrInvalid)
	}
	if _, ok := n.Theirs.project(n.ProjectID); n.ProjectID != "" && !n.Own && !ok {
		return Share{}, fmt.Errorf("the shared project is missing: %w", ErrInvalid)
	}
	if err := c.savePeer(ctx, tx, n.Peer, n.Device); err != nil {
		return Share{}, err
	}
	if !n.Own && n.WorkspaceID != "" {
		if err := takeWorkspace(ctx, tx, n.WorkspaceID, n.Theirs.Name); err != nil {
			return Share{}, err
		}
	}
	// A new invite for the same thing takes the place of the old one.
	if _, err := tx.ExecContext(ctx, `DELETE FROM share WHERE peer_id = ? AND workspace_id = ? AND project_id = ? AND id <> ?`,
		n.Peer.ID, n.WorkspaceID, n.ProjectID, n.ID); err != nil {
		return Share{}, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO share (id, peer_id, device_id, workspace_id, project_id, own, test, board, theirs) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`, n.ID, n.Peer.ID, n.Device.ID, n.WorkspaceID, n.ProjectID, n.Own, n.Test, BoardOn, toJSON(Part{}))
	if err != nil {
		return Share{}, err
	}
	added, err := res.RowsAffected()
	if err != nil {
		return Share{}, err
	}
	all, err := shares(ctx, tx, `WHERE id = ? AND peer_id = ?`, n.ID, n.Peer.ID)
	s, err := one(all, err, "share")
	if err != nil || added == 0 {
		return s, err
	}
	if !n.Own {
		if err := takePart(ctx, tx, s, n.Theirs, true); err != nil {
			return s, err
		}
		s.Theirs = n.Theirs
	}
	name, err := s.name(ctx, tx)
	if err != nil {
		return s, err
	}
	return s, c.record(ctx, tx, ChannelTopic, "share.opened", "", name, n.Peer.Name)
}

func (s Share) name(ctx context.Context, q querier) (string, error) {
	all, err := list(ctx, q, scanString, `SELECT name FROM workspace WHERE id = ?1 UNION ALL SELECT name FROM project WHERE id = ?2`, s.WorkspaceID, s.ProjectID)
	return strings.Join(all, ""), err
}

func takeWorkspace(ctx context.Context, q querier, id, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("the shared workspace has no name: %w", ErrInvalid)
	}
	owner, err := list(ctx, q, scanString, `SELECT device_id FROM workspace WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if len(owner) > 0 {
		if owner[0] != "" {
			return ErrElsewhere
		}
		return nil
	}
	_, err = q.ExecContext(ctx, `INSERT INTO workspace (id, name) VALUES (?, ?)`, id, strings.TrimSpace(name))
	return err
}

// takePart adds the projects of the peer that are new here. A project that is
// known already stays as the user has it: they may have taken it out of the
// workspace, and then it is none of the peer's business. Only when the user
// accepts an invite do removed and loose ones come back.
func takePart(ctx context.Context, q querier, s Share, now Part, accepted bool) error {
	type known struct {
		workspace, device string
		removed           bool
	}
	for _, p := range now.Projects {
		for i := range p.Roles {
			p.Roles[i].tidy()
		}
		name := strings.TrimSpace(p.Name)
		if s.ProjectID != "" && p.ID != s.ProjectID {
			continue
		}
		if !validID(p.ID) || name == "" {
			return fmt.Errorf("shared project: %w", ErrInvalid)
		}
		all, err := list(ctx, q, func(scan func(...any) error) (known, error) {
			var k known
			return k, scan(&k.workspace, &k.device, &k.removed)
		}, `SELECT COALESCE(workspace_id, ''), device_id, removed FROM project WHERE id = ?`, p.ID)
		if err != nil {
			return err
		}
		if len(all) == 0 {
			if _, err := q.ExecContext(ctx, `INSERT INTO project (id, workspace_id, name) VALUES (?, NULLIF(?, ''), ?)`, p.ID, s.WorkspaceID, name); err != nil {
				return err
			}
			continue
		}
		k := all[0]
		if k.device != "" {
			continue
		}
		if accepted && (k.removed || k.workspace == "") {
			if _, err := q.ExecContext(ctx, `UPDATE project SET removed = 0, workspace_id = NULLIF(?, '') WHERE id = ?`, s.WorkspaceID, p.ID); err != nil {
				return err
			}
			continue
		}
		// A new name at the end that shared it is a new name here.
		if old, ok := s.Theirs.project(p.ID); ok && !s.Own && old.Name != p.Name && (s.ProjectID != "" || k.workspace == s.WorkspaceID) {
			if _, err := q.ExecContext(ctx, `UPDATE project SET name = ? WHERE id = ?`, name, p.ID); err != nil {
				return err
			}
		}
	}
	if name := strings.TrimSpace(now.Name); name != "" && s.WorkspaceID != "" && !s.Own && s.Theirs.Name != "" && s.Theirs.Name != now.Name {
		if _, err := q.ExecContext(ctx, `UPDATE workspace SET name = ? WHERE id = ?`, name, s.WorkspaceID); err != nil {
			return err
		}
	}
	_, err := q.ExecContext(ctx, `UPDATE share SET theirs = ? WHERE id = ?`, toJSON(now), s.ID)
	return err
}

// EndShare stops telling the peer about a workspace or project. Both keep what
// they have, and the channels stay open.
func (c *Core) EndShare(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error { return mustAffect(c.endShares(ctx, tx, `id = ?`, id)) })
}

func (c *Core) endShares(ctx context.Context, tx *sql.Tx, which string, args ...any) (sql.Result, error) {
	if err := dropAsks(ctx, tx, `share_id IN (SELECT id FROM share WHERE `+which+`)`, args...); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invite WHERE here AND `+which, args...); err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE share SET ended = 1 WHERE NOT ended AND `+which, args...)
	if err != nil {
		return nil, err
	}
	return res, errors.Join(c.dropFar(ctx, tx), c.dropLines(ctx, tx))
}

// dropAsks settles the open wishes for channels that cannot come any more.
func dropAsks(ctx context.Context, q querier, which string, args ...any) error {
	_, err := q.ExecContext(ctx, `UPDATE ask SET status = CASE WHEN here THEN '`+string(Cancelled)+`' ELSE '`+string(Declined)+`' END
		WHERE status = '`+string(Asked)+`' AND `+which, args...)
	return err
}

// AskChannel asks the peer for a channel between an own role and one that they
// share. The own role may be in any project: the peer gets to see its name and
// card, and nothing else of that project but the name.
func (c *Core) AskChannel(ctx context.Context, roleID, remoteID string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		s, err := shareWith(ctx, tx, roleID, remoteID)
		if err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ask WHERE role_id = ?1 AND remote_id = ?2 AND status = ?3)
			OR EXISTS (SELECT 1 FROM channel c JOIN side s ON s.channel_id = c.id WHERE c.status = 'open' AND s.role_id = ?1 AND c.remote_role_id = ?2)`,
			roleID, remoteID, Asked).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("these roles already have a channel or wait for one: %w", ErrConflict)
		}
		_, mb, err := defaults(ctx, tx, roleID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO ask (id, share_id, here, role_id, remote_id, file_cap_mb, status) VALUES (?, ?, 1, ?, ?, ?, ?)`,
			newID(), s.ID, roleID, remoteID, mb, Asked)
		return err
	})
}

// shareWith finds the share in which the role of the peer sits, at best one that
// has the own role too.
func shareWith(ctx context.Context, q querier, roleID, remoteID string) (Share, error) {
	all, err := shares(ctx, q, `WHERE NOT ended`)
	if err != nil {
		return Share{}, err
	}
	var found Share
	for _, s := range all {
		if _, ok := s.Theirs.role(remoteID); !ok {
			continue
		}
		found = s
		mine, err := partOf(ctx, q, s.WorkspaceID, s.ProjectID)
		if err != nil {
			return Share{}, err
		}
		if _, ok := mine.role(roleID); ok {
			return s, nil
		}
	}
	if found.ID == "" {
		return found, fmt.Errorf("nobody shares this role: %w", ErrNotAllowed)
	}
	var own bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE id = ? AND NOT removed AND device_id = '')`, roleID).Scan(&own); err != nil {
		return found, err
	}
	if !own {
		return found, fmt.Errorf("role: %w", ErrNotFound)
	}
	return found, nil
}

// CancelAsk takes back an own wish that nobody has answered.
func (c *Core) CancelAsk(ctx context.Context, id string) error {
	return c.update(ctx, `UPDATE ask SET status = ? WHERE id = ? AND here AND status = ?`, Cancelled, id, Asked)
}

// AcceptAsk opens the channel a peer has asked for.
func (c *Core) AcceptAsk(ctx context.Context, id string, side Side) (Channel, error) {
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		s, a, err := openAsk(ctx, tx, id)
		if err != nil {
			return err
		}
		side.RoleID = a.RoleID
		return c.openAsked(ctx, tx, s, a, side)
	})
	if err != nil {
		return Channel{}, err
	}
	return c.Channel(ctx, id)
}

func (c *Core) DeclineAsk(ctx context.Context, id string) error {
	return c.update(ctx, `UPDATE ask SET status = ? WHERE id = ? AND NOT here AND status = ?`, Declined, id, Asked)
}

// openAsk finds the wish of a peer that waits for an answer.
func openAsk(ctx context.Context, q querier, id string) (Share, Ask, error) {
	all, err := shares(ctx, q, `WHERE NOT ended AND id = (SELECT share_id FROM ask WHERE id = ?)`, id)
	s, err := one(all, err, "request")
	if err != nil {
		return s, Ask{}, err
	}
	a := s.Asks[slices.IndexFunc(s.Asks, func(a Ask) bool { return a.ID == id })]
	if a.Here || a.Status != Asked {
		return s, a, ErrWrongStatus
	}
	return s, a, nil
}

func (c *Core) openAsked(ctx context.Context, tx *sql.Tx, s Share, a Ask, side Side) error {
	remote, ok := s.Other(a)
	if !ok {
		return fmt.Errorf("role of the peer: %w", ErrNotFound)
	}
	all, err := peers(ctx, tx, `WHERE id = ?`, s.PeerID)
	p, err := one(all, err, "peer")
	if err != nil {
		return err
	}
	if err := c.openExternal(ctx, tx, NewExternal{ID: a.ID, Peer: p, Device: Device{ID: s.DeviceID}, Remote: remote, Side: side, FileCapMB: a.FileCapMB, Test: s.Test}); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE ask SET status = ? WHERE id = ?`, Accepted, a.ID)
	return err
}

// ShareNews is all that a device of a peer has to know about the shares with
// it, the ended ones too: it may have been off at the time.
func (c *Core) ShareNews(ctx context.Context, deviceID string) ([]ShareNews, error) {
	all, err := shares(ctx, c.db, `WHERE device_id = ?`, deviceID)
	if err != nil {
		return nil, err
	}
	var out []ShareNews
	for _, s := range all {
		n := ShareNews{ID: s.ID, Ended: s.Ended, Part: Part{Projects: []SharedProject{}}, Answers: map[string]AskStatus{}}
		if !s.Ended {
			if n.Part, err = partOf(ctx, c.db, s.WorkspaceID, s.ProjectID); errors.Is(err, ErrNotFound) {
				continue // removed this very moment, and the next look says so
			}
			if err != nil {
				return nil, err
			}
			n.Board = cmp.Or(s.Board, boardOpen)
			for _, p := range n.Part.Projects {
				for i := range p.Roles {
					p.Roles[i].Nonstop = p.Roles[i].Nonstop && s.Board == BoardOn
				}
			}
			if err := c.addWishNews(ctx, &n); err != nil {
				return nil, err
			}
			if n.Lines, err = lineNews(ctx, c.db, s); err != nil {
				return nil, err
			}
		}
		for _, a := range s.Asks {
			if a.Here {
				w := wireAsk{ID: a.ID, From: a.RoleID, To: a.RemoteID, FileCapMB: a.FileCapMB, Cancelled: a.Status == Cancelled}
				if _, shared := n.Part.role(a.RoleID); !shared && a.Status == Asked {
					if w.Guest, err = remoteOf(ctx, c.db, a.RoleID); errors.Is(err, ErrNotFound) {
						continue // removed this very moment, and the next look says so
					} else if err != nil {
						return nil, err
					}
				}
				n.Asks = append(n.Asks, w)
			} else if a.Status == Accepted || a.Status == Declined {
				n.Answers[a.ID] = a.Status
			}
		}
		out = append(out, n)
	}
	return out, nil
}

// ReceiveShares takes the news of a peer about the shares with them.
func (c *Core) ReceiveShares(ctx context.Context, peerID string, news []ShareNews) error {
	if err := c.inTx(ctx, func(tx *sql.Tx) error {
		for _, n := range news {
			all, err := shares(ctx, tx, `WHERE id = ? AND peer_id = ?`, n.ID, peerID)
			if err != nil {
				return err
			}
			if len(all) == 0 {
				if all, err = c.openInvited(ctx, tx, peerID, n); err != nil {
					return fmt.Errorf("share %s: %w", n.ID, err)
				}
			}
			if len(all) == 0 {
				continue
			}
			if err := c.receiveShare(ctx, tx, all[0], n); err != nil {
				return fmt.Errorf("share %s: %w", n.ID, err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, n := range news {
		if err := c.receiveWishes(ctx, peerID, n); err != nil {
			return fmt.Errorf("share %s: %w", n.ID, err)
		}
	}
	return nil
}

func (c *Core) receiveShare(ctx context.Context, tx *sql.Tx, s Share, n ShareNews) error {
	if !s.Ended && !n.Ended {
		if err := takePart(ctx, tx, s, n.Part, false); err != nil {
			return err
		}
		s.Theirs = n.Part
		if _, err := tx.ExecContext(ctx, `UPDATE share SET their_board = ? WHERE id = ?`, n.Board, s.ID); err != nil {
			return err
		}
		if err := c.hearWishes(ctx, tx, n); err != nil {
			return err
		}
	}
	for _, a := range s.Asks {
		if a.Here && (a.Status == Asked || a.Status == Cancelled) {
			if err := c.receiveAnswer(ctx, tx, s, a, n.Answers[a.ID]); err != nil {
				return err
			}
		}
	}
	if s.Ended {
		return nil
	}
	if n.Ended {
		if _, err := c.endShares(ctx, tx, `id = ?`, s.ID); err != nil {
			return err
		}
		name, err := s.name(ctx, tx)
		if err != nil {
			return err
		}
		return c.record(ctx, tx, ChannelTopic, "share.ended", "", name, peerName(ctx, tx, s.PeerID))
	}
	mine, err := partOf(ctx, tx, s.WorkspaceID, s.ProjectID)
	if err != nil {
		return err
	}
	for _, a := range n.Asks {
		if err := c.receiveAsk(ctx, tx, s, mine, a); err != nil {
			return err
		}
	}
	for _, w := range n.Lines {
		if err := c.receiveLine(ctx, tx, s, mine, w); err != nil {
			return err
		}
	}
	return nil
}

func (c *Core) receiveAnswer(ctx context.Context, tx *sql.Tx, s Share, a Ask, answer AskStatus) error {
	remote, there := s.Theirs.role(a.RemoteID)
	switch {
	case answer == Accepted && there:
		side, _, err := defaults(ctx, tx, a.RoleID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		side.RoleID = a.RoleID
		if err := c.openAsked(ctx, tx, s, a, side); err != nil {
			return err
		}
		if a.Status == Cancelled {
			// The yes and the change of mind crossed, and the other end has a channel now.
			return c.closeChannel(ctx, tx, a.ID, true)
		}
	case answer == Accepted || answer == Declined && a.Status == Asked:
		if _, err := tx.ExecContext(ctx, `UPDATE ask SET status = ? WHERE id = ?`, Declined, a.ID); err != nil {
			return err
		}
		return c.record(ctx, tx, ChannelTopic, "channel.declined", a.RoleID, peerName(ctx, tx, s.PeerID), remote.Role)
	}
	return nil
}

func (c *Core) receiveAsk(ctx context.Context, tx *sql.Tx, s Share, mine Part, a wireAsk) error {
	if a.Guest.RoleID != a.From || strings.TrimSpace(a.Guest.Role) == "" {
		a.Guest = Remote{}
	}
	a.Guest.tidy()
	if i := slices.IndexFunc(s.Asks, func(x Ask) bool { return x.ID == a.ID }); i >= 0 {
		switch had := s.Asks[i]; {
		case had.Here || had.Status != Asked:
			return nil
		case a.Cancelled:
			_, err := tx.ExecContext(ctx, `UPDATE ask SET status = ? WHERE id = ?`, Cancelled, a.ID)
			return err
		case had.RemoteID == a.From && had.Guest != a.Guest: // its card is a new one, or it is shared by now
			_, err := tx.ExecContext(ctx, `UPDATE ask SET guest = ? WHERE id = ?`, toJSON(a.Guest), a.ID)
			return err
		}
		return nil
	}
	from, theirs := s.Other(Ask{RemoteID: a.From, Guest: a.Guest})
	if _, ok := mine.role(a.To); a.Cancelled || !ok || !theirs {
		return nil // the role went away while the wish was on its way
	}
	if !validID(a.ID) || !validID(a.From) || a.FileCapMB <= 0 {
		return fmt.Errorf("request for a channel: %w", ErrInvalid)
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM channel WHERE id = ?1) OR EXISTS (SELECT 1 FROM ask WHERE id = ?1)`, a.ID).Scan(&used); err != nil {
		return err
	}
	if used {
		return fmt.Errorf("the id of the request is taken: %w", ErrInvalid)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ask (id, share_id, here, role_id, remote_id, guest, file_cap_mb, status) VALUES (?, ?, 0, ?, ?, ?, ?, ?)`,
		a.ID, s.ID, a.To, a.From, toJSON(a.Guest), a.FileCapMB, Asked); err != nil {
		return err
	}
	return c.record(ctx, tx, ChannelTopic, "channel.asked", a.To, peerName(ctx, tx, s.PeerID), from.Role)
}

// peerName is for an event, which is worth telling without a name too.
func peerName(ctx context.Context, q querier, id string) string {
	all, err := peers(ctx, q, `WHERE id = ?`, id)
	p, err := one(all, err, "peer")
	if err != nil {
		return "?"
	}
	return p.Name
}
