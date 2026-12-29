package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Invite offers a share to somebody this Kandoo is connected with already, so it
// needs no link. Its id becomes the id of the share.
type Invite struct {
	ID          string
	PeerID      string
	DeviceID    string // the device of the peer
	Here        bool   // this end invites
	WorkspaceID string
	ProjectID   string // or this one, as in a share
	Part        Part   // the names of what a peer offers, without the roles in it
	Test        bool
	Status      AskStatus
}

// InviteNews is what one end tells the other about invites: always all of it. An
// invite that is not in there any more was taken back, or is a share by now.
type InviteNews struct {
	Open    []wireInvite         `json:"open"`
	Answers map[string]AskStatus `json:"answers,omitempty"`
}

type wireInvite struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace,omitempty"`
	ProjectID   string `json:"project,omitempty"`
	Part        Part   `json:"part"`
	Test        bool   `json:"test,omitempty"`
}

func (w wireInvite) valid() bool {
	p, ok := w.Part.project(w.ProjectID)
	name := w.Part.Name
	if w.ProjectID != "" {
		name = p.Name
	}
	return validID(w.ID) && (w.WorkspaceID == "") != (w.ProjectID == "") && validID(w.WorkspaceID+w.ProjectID) &&
		(ok || w.ProjectID == "") && strings.TrimSpace(name) != ""
}

// name is what the invite of a peer is about.
func (v Invite) name() string {
	if p, ok := v.Part.project(v.ProjectID); ok {
		return p.Name
	}
	return v.Part.Name
}

func (c *Core) Invites(ctx context.Context) ([]Invite, error) { return invites(ctx, c.db, ``) }

func invites(ctx context.Context, q querier, where string, args ...any) ([]Invite, error) {
	return list(ctx, q, func(scan func(...any) error) (Invite, error) {
		var v Invite
		var part string
		if err := scan(&v.ID, &v.PeerID, &v.DeviceID, &v.Here, &v.WorkspaceID, &v.ProjectID, &part, &v.Test, &v.Status); err != nil {
			return v, err
		}
		return v, fromJSON(part, &v.Part)
	}, `SELECT id, peer_id, device_id, here, workspace_id, project_id, part, test, status FROM invite `+where+` ORDER BY id`, args...)
}

func insertInvite(ctx context.Context, q querier, v Invite) error {
	_, err := q.ExecContext(ctx, `INSERT INTO invite (id, peer_id, device_id, here, workspace_id, project_id, part, test, status) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.PeerID, v.DeviceID, v.Here, v.WorkspaceID, v.ProjectID, toJSON(v.Part), v.Test, Asked)
	return err
}

// OfferShare invites peers to a workspace or to one project, all of them or none.
func (c *Core) OfferShare(ctx context.Context, peerIDs []string, workspaceID, projectID string, test bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := partOf(ctx, tx, workspaceID, projectID); err != nil {
			return err
		}
		for _, id := range peerIDs {
			all, err := peers(ctx, tx, `WHERE id = ?`, id)
			p, err := one(all, err, "peer")
			if err != nil {
				return err
			}
			if p.Blocked {
				return ErrBlocked
			}
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM share WHERE NOT ended AND peer_id = ?1 AND workspace_id = ?2 AND project_id = ?3)
				OR EXISTS (SELECT 1 FROM invite WHERE peer_id = ?1 AND workspace_id = ?2 AND project_id = ?3 AND status = ?4)`, id, workspaceID, projectID, Asked).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return fmt.Errorf("%s has this already or is invited: %w", p.Name, ErrConflict)
			}
			able, err := devices(ctx, tx, `WHERE peer_id = ? AND protocol >= ? ORDER BY last_seen DESC LIMIT 1`, id, ProtocolInvites)
			if err != nil {
				return err
			}
			if len(able) == 0 {
				return fmt.Errorf("the Kandoo of %s is too old for an invite without a link: %w", p.Name, ErrNotAllowed)
			}
			if err := insertInvite(ctx, tx, Invite{ID: newID(), PeerID: id, DeviceID: able[0].ID, Here: true, WorkspaceID: workspaceID, ProjectID: projectID, Test: test}); err != nil {
				return err
			}
		}
		return nil
	})
}

// CancelInvite takes back an own invite. A yes that is on its way finds nothing.
func (c *Core) CancelInvite(ctx context.Context, id string) error {
	return c.update(ctx, `DELETE FROM invite WHERE id = ? AND here`, id)
}

// AnswerInvite says yes or no to the invite of a peer. The share opens here once
// their Kandoo has heard the yes and tells what is in it.
func (c *Core) AnswerInvite(ctx context.Context, id string, yes bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		answer := Declined
		if yes {
			answer = Accepted
			var elsewhere bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invite v JOIN workspace w ON w.id = v.workspace_id WHERE v.id = ? AND w.device_id <> '')`, id).Scan(&elsewhere); err != nil {
				return err
			}
			if elsewhere {
				return ErrElsewhere
			}
		}
		return mustAffect(tx.ExecContext(ctx, `UPDATE invite SET status = ? WHERE id = ? AND NOT here AND status = ?`, answer, id, Asked))
	})
}

// InviteNews is all that a device of a peer has to know about invites.
func (c *Core) InviteNews(ctx context.Context, deviceID string) (InviteNews, error) {
	n := InviteNews{Open: []wireInvite{}, Answers: map[string]AskStatus{}}
	all, err := invites(ctx, c.db, `WHERE device_id = ?`, deviceID)
	if err != nil {
		return n, err
	}
	for _, v := range all {
		if !v.Here {
			if v.Status != Asked {
				n.Answers[v.ID] = v.Status
			}
			continue
		}
		part, err := partOf(ctx, c.db, v.WorkspaceID, v.ProjectID)
		if errors.Is(err, ErrNotFound) {
			continue // removed this very moment
		}
		if err != nil {
			return n, err
		}
		for i := range part.Projects {
			part.Projects[i].Roles = []Remote{} // for those who said yes
		}
		n.Open = append(n.Open, wireInvite{ID: v.ID, WorkspaceID: v.WorkspaceID, ProjectID: v.ProjectID, Part: part, Test: v.Test})
	}
	return n, nil
}

// ReceiveInvites takes the news of a device of a peer about invites.
func (c *Core) ReceiveInvites(ctx context.Context, peerID, deviceID string, n InviteNews) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		all, err := peers(ctx, tx, `WHERE id = ?`, peerID)
		p, err := one(all, err, "peer")
		if err != nil {
			return err
		}
		if p.Blocked {
			return nil
		}
		open := []string{}
		for _, w := range n.Open {
			if err := c.receiveInvite(ctx, tx, p, deviceID, w); err != nil {
				return err
			}
			open = append(open, w.ID)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM invite WHERE NOT here AND peer_id = ? AND device_id = ? AND id NOT IN (SELECT value FROM json_each(?))`, peerID, deviceID, toJSON(open)); err != nil {
			return err
		}
		mine, err := invites(ctx, tx, `WHERE here AND peer_id = ? AND device_id = ?`, peerID, deviceID)
		if err != nil {
			return err
		}
		for _, v := range mine {
			if err := c.receiveInviteAnswer(ctx, tx, p, v, n.Answers[v.ID]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *Core) receiveInvite(ctx context.Context, tx *sql.Tx, p Peer, deviceID string, w wireInvite) error {
	if !w.valid() {
		return fmt.Errorf("invite: %w", ErrInvalid)
	}
	v := Invite{ID: w.ID, PeerID: p.ID, DeviceID: deviceID, WorkspaceID: w.WorkspaceID, ProjectID: w.ProjectID, Part: w.Part, Test: w.Test}
	known, err := invites(ctx, tx, `WHERE id = ?`, w.ID)
	if err != nil {
		return err
	}
	if len(known) > 0 {
		had := known[0]
		if had.Here || had.PeerID != p.ID || had.DeviceID != deviceID || had.WorkspaceID != w.WorkspaceID || had.ProjectID != w.ProjectID {
			return fmt.Errorf("the id of the invite is taken: %w", ErrInvalid)
		}
		_, err := tx.ExecContext(ctx, `UPDATE invite SET part = ? WHERE id = ?`, toJSON(w.Part), w.ID)
		return err
	}
	open, err := shares(ctx, tx, `WHERE id = ?`, w.ID)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		if open[0].PeerID != p.ID {
			return fmt.Errorf("the id of the invite is taken: %w", ErrInvalid)
		}
		return nil // the share was faster than this list
	}
	if err := insertInvite(ctx, tx, v); err != nil {
		return err
	}
	return c.record(ctx, tx, ChannelTopic, "share.invited", "", v.name(), p.Name)
}

func (c *Core) receiveInviteAnswer(ctx context.Context, tx *sql.Tx, p Peer, v Invite, answer AskStatus) error {
	if answer != Accepted && answer != Declined {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invite WHERE id = ?`, v.ID); err != nil {
		return err
	}
	name, err := Share{WorkspaceID: v.WorkspaceID, ProjectID: v.ProjectID}.name(ctx, tx)
	if err != nil {
		return err
	}
	if answer == Declined {
		return c.record(ctx, tx, ChannelTopic, "share.declined", "", name, p.Name)
	}
	_, err = c.openShare(ctx, tx, NewShare{ID: v.ID, Peer: p, Device: Device{ID: v.DeviceID}, WorkspaceID: v.WorkspaceID, ProjectID: v.ProjectID, Own: true, Test: v.Test})
	return err
}

// openInvited opens the share that the user said yes to, now that the peer tells
// what is in it. Without such a yes it opens nothing.
func (c *Core) openInvited(ctx context.Context, tx *sql.Tx, peerID string, n ShareNews) ([]Share, error) {
	if n.Ended {
		return nil, nil
	}
	all, err := invites(ctx, tx, `WHERE id = ? AND NOT here AND peer_id = ? AND status = ?`, n.ID, peerID, Accepted)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	v := all[0]
	from, err := peers(ctx, tx, `WHERE id = ?`, peerID)
	p, err := one(from, err, "peer")
	if err != nil {
		return nil, err
	}
	s, err := c.openShare(ctx, tx, NewShare{ID: v.ID, Peer: p, Device: Device{ID: v.DeviceID}, WorkspaceID: v.WorkspaceID, ProjectID: v.ProjectID, Test: v.Test, Theirs: n.Part})
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM invite WHERE id = ?`, v.ID)
	return []Share{s}, err
}
