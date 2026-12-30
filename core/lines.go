package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// A line lets a person write to a role that a peer shares without a role of
// their own. It is a channel with the person at one end, so messages, answers
// and files go the usual way. Nobody is asked before it opens; each message
// waits for the owner of the role instead. It lives as long as the share.
//
// A line to a role of the user's own stays on this computer. Nothing waits for
// a yes on it: both ends are the same user.

// Line says whether one end is a person and not a role.
func (ch Channel) Line() bool {
	return ch.Remote.Person || slices.ContainsFunc(ch.Sides, func(s Side) bool { return s.Person })
}

type wireLine struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	FileCapMB int    `json:"cap"`
}

// WriteTo sends a message of the user themself to a role that a peer shares.
func (c *Core) WriteTo(ctx context.Context, remoteID string, n NewMessage) (Message, error) {
	err := c.inTx(ctx, func(tx *sql.Tx) (err error) {
		n.ChannelID, n.FromRole, err = c.line(ctx, tx, remoteID)
		return err
	})
	if err != nil {
		return Message{}, err
	}
	n.Manual, n.Session = true, ""
	return c.Send(ctx, n)
}

// WriteToOwn sends a message of the user themself to one of their own roles.
func (c *Core) WriteToOwn(ctx context.Context, roleID string, n NewMessage) (Message, error) {
	err := c.inTx(ctx, func(tx *sql.Tx) (err error) {
		n.ChannelID, n.FromRole, err = c.ownLine(ctx, tx, roleID)
		return err
	})
	if err != nil {
		return Message{}, err
	}
	n.Manual, n.Session = true, ""
	return c.Send(ctx, n)
}

// ownLine finds the open line to a role of this computer, or makes one.
func (c *Core) ownLine(ctx context.Context, tx *sql.Tx, roleID string) (id, me string, err error) {
	r, err := role(ctx, tx, roleID)
	if err != nil {
		return "", "", err
	}
	if r.DeviceID != "" {
		return "", "", ErrElsewhere
	}
	side, capMB, err := defaults(ctx, tx, roleID) // not found when it was removed
	if err != nil {
		return "", "", err
	}
	if me, err = person(ctx, tx, r.ProjectID); err != nil {
		return "", "", err
	}
	open, err := list(ctx, tx, scanString, `SELECT c.id FROM channel c JOIN side a ON a.channel_id = c.id JOIN side b ON b.channel_id = c.id
		WHERE c.status = 'open' AND a.role_id = ? AND b.role_id = ?`, me, roleID)
	if err != nil || len(open) > 0 {
		return append(open, "")[0], me, err
	}
	id = newID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO channel (id, file_cap_mb, created_at) VALUES (?, ?, ?)`, id, capMB, c.now().UnixMilli()); err != nil {
		return "", "", err
	}
	side.AskIn, side.AskOut = false, false
	own := side
	own.RoleID = me
	return id, me, errors.Join(insertSide(ctx, tx, id, own), insertSide(ctx, tx, id, side))
}

// line finds the open line to a role of a peer, or makes one.
func (c *Core) line(ctx context.Context, tx *sql.Tx, remoteID string) (id, me string, err error) {
	live, err := shares(ctx, tx, `WHERE NOT ended`)
	if err != nil {
		return "", "", err
	}
	for _, s := range live {
		for _, p := range s.Theirs.Projects {
			i := slices.IndexFunc(p.Roles, func(r Remote) bool { return r.RoleID == remoteID })
			if i < 0 {
				continue
			}
			open, err := channels(ctx, tx, `WHERE c.status = 'open' AND c.peer_id = ? AND c.remote_role_id = ? AND r.person AND r.device_id = ''`, s.PeerID, remoteID)
			if err != nil {
				return "", "", err
			}
			if len(open) > 0 {
				return open[0].ID, open[0].Sides[0].RoleID, nil
			}
			if me, err = person(ctx, tx, p.ID); err != nil {
				return "", "", err
			}
			id = newID()
			return id, me, c.openLine(ctx, tx, s, id, p.Roles[i], Side{RoleID: me}, cmp.Or(p.FileCapMB, 50))
		}
	}
	return "", "", fmt.Errorf("nobody shares this role: %w", ErrNotAllowed)
}

// person is the user in a project, as a role that is on no list: it counts as
// removed.
func person(ctx context.Context, tx *sql.Tx, projectID string) (string, error) {
	all, err := list(ctx, tx, scanString, `SELECT id FROM role WHERE project_id = ? AND person AND device_id = ''`, projectID)
	if err != nil || len(all) > 0 {
		return append(all, "")[0], err
	}
	id := newID()
	_, err = tx.ExecContext(ctx, `INSERT INTO role (id, project_id, name, folder, claude, codex, default_agent, removed, person) VALUES (?, ?, '', '', 0, 0, '', 1, 1)`, id, projectID)
	return id, err
}

func (c *Core) openLine(ctx context.Context, tx *sql.Tx, s Share, id string, remote Remote, side Side, capMB int) error {
	all, err := peers(ctx, tx, `WHERE id = ?`, s.PeerID)
	p, err := one(all, err, "peer")
	if err != nil {
		return err
	}
	side.AcceptUrgent, side.RemindIn, side.RemindOut, side.Notify = true, 3, 3, true
	return c.openExternal(ctx, tx, NewExternal{ID: id, Peer: p, Device: Device{ID: s.DeviceID}, Remote: remote, Side: side, FileCapMB: capMB, Test: s.Test})
}

// lineNews are the own lines to roles in a share.
func lineNews(ctx context.Context, q querier, s Share) ([]wireLine, error) {
	all, err := channels(ctx, q, `WHERE c.status = 'open' AND c.peer_id = ? AND r.person AND r.device_id = ''`, s.PeerID)
	if err != nil {
		return nil, err
	}
	var out []wireLine
	for _, ch := range all {
		if _, ok := s.Theirs.role(ch.Remote.RoleID); ok {
			out = append(out, wireLine{ID: ch.ID, From: ch.Sides[0].RoleID, To: ch.Remote.RoleID, FileCapMB: ch.FileCapMB})
		}
	}
	return out, nil
}

// receiveLine opens the end of a line at the role it leads to.
func (c *Core) receiveLine(ctx context.Context, tx *sql.Tx, s Share, mine Part, w wireLine) error {
	if !validID(w.ID) || !validID(w.From) || w.FileCapMB <= 0 {
		return fmt.Errorf("line: %w", ErrInvalid)
	}
	known, err := channels(ctx, tx, `WHERE c.id = ?`, w.ID)
	if err != nil {
		return err
	}
	if len(known) > 0 {
		if known[0].PeerID != s.PeerID {
			return fmt.Errorf("the id of the line is taken: %w", ErrInvalid)
		}
		return nil
	}
	if _, ok := mine.role(w.To); !ok {
		return nil // the role went away in the meantime
	}
	_, mb, err := defaults(ctx, tx, w.To)
	if err != nil {
		return err
	}
	// Nobody said yes to this person writing here, so every message is asked about.
	return c.openLine(ctx, tx, s, w.ID, Remote{RoleID: w.From, Person: true}, Side{RoleID: w.To, AskIn: true}, min(mb, w.FileCapMB))
}

// dropLines closes the lines of projects that are not shared any more. A line
// to a role of the user's own needs no share.
func (c *Core) dropLines(ctx context.Context, tx *sql.Tx) error {
	lost, err := list(ctx, tx, scanString, `SELECT c.id FROM channel c JOIN side s ON s.channel_id = c.id JOIN role r ON r.id = s.role_id JOIN project p ON p.id = r.project_id
		WHERE c.status = 'open' AND r.device_id = '' AND (r.person OR c.remote_person) AND (p.removed OR c.peer_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM share x
			WHERE NOT x.ended AND x.peer_id = c.peer_id AND (x.project_id = p.id OR x.workspace_id = p.workspace_id)))`)
	if err != nil {
		return err
	}
	for _, id := range lost {
		if err := c.closeChannel(ctx, tx, id, false); err != nil {
			return err
		}
	}
	return nil
}
