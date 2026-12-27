package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Session is one open Claude Code or Codex window on a role's folder.
type Session struct {
	ID         string
	RoleID     string
	Agent      Agent
	Topic      string // what it works on, for the user to read
	Busy       bool
	LastActive time.Time
}

// TouchSession records that a session exists and whether it works right now.
// An empty topic keeps the one it had.
func (c *Core) TouchSession(ctx context.Context, s Session) error {
	_, err := c.db.ExecContext(ctx, `INSERT INTO session (id, role_id, agent, topic, busy, last_active) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET busy = excluded.busy, last_active = excluded.last_active,
			topic = CASE excluded.topic WHEN '' THEN topic ELSE excluded.topic END`,
		s.ID, s.RoleID, s.Agent, s.Topic, s.Busy, c.now().UnixMilli())
	return err
}

func (c *Core) EndSession(ctx context.Context, id string) error {
	_, err := c.db.ExecContext(ctx, `DELETE FROM session WHERE id = ?`, id)
	return err
}

// Sessions lists the open sessions of a role, the last active one first.
func (c *Core) Sessions(ctx context.Context, roleID string) ([]Session, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT id, role_id, agent, topic, busy, last_active FROM session
		WHERE role_id = ? ORDER BY last_active DESC, id DESC`, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var s Session
		var at int64
		if err := rows.Scan(&s.ID, &s.RoleID, &s.Agent, &s.Topic, &s.Busy, &at); err != nil {
			return nil, err
		}
		s.LastActive = time.UnixMilli(at)
		out = append(out, s)
	}
	return out, rows.Err()
}

// pickSession decides which session a message belongs to: the one that asked,
// when the message answers it, or else the last active one. It returns "" when
// no session is open, and the message stays in the mailbox. No model is asked.
func pickSession(asked string, open []Session) string {
	if asked != "" && slices.ContainsFunc(open, func(s Session) bool { return s.ID == asked }) {
		return asked
	}
	if len(open) == 0 {
		return ""
	}
	return open[0].ID
}

// Claim hands a session its next message and marks it delivered. It returns
// ErrNotFound when nothing is meant for this session now.
func (c *Core) Claim(ctx context.Context, sessionID string) (Message, error) {
	var roleID string
	err := c.db.QueryRowContext(ctx, `SELECT role_id FROM session WHERE id = ?`, sessionID).Scan(&roleID)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, fmt.Errorf("session: %w", ErrNotFound)
	}
	if err != nil {
		return Message{}, err
	}
	open, err := c.Sessions(ctx, roleID)
	if err != nil {
		return Message{}, err
	}
	ready, err := c.messages(ctx, `WHERE m.to_role = ? AND m.status = ?`, roleID, Approved)
	if err != nil {
		return Message{}, err
	}
	// Urgent ones first, then the oldest.
	slices.SortStableFunc(ready, func(a, b Message) int {
		if a.Urgent != b.Urgent {
			if a.Urgent {
				return -1
			}
			return 1
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	for _, m := range ready {
		asked := ""
		if m.ReplyTo != "" {
			parent, err := c.Message(ctx, m.ReplyTo)
			if err != nil {
				return Message{}, err
			}
			if parent.FromRole == roleID {
				asked = parent.FromSession
			} else {
				asked = parent.ToSession // a follow-up goes where the first one went
			}
		}
		if pickSession(asked, open) != sessionID {
			continue
		}
		err := mustAffect(c.db.ExecContext(ctx, `UPDATE message SET status = ?, to_session = ?, updated_at = ? WHERE id = ? AND status = ?`,
			Delivered, sessionID, c.now().UnixMilli(), m.ID, Approved))
		if err != nil {
			return Message{}, err
		}
		m.Status, m.ToSession = Delivered, sessionID
		return m, nil
	}
	return Message{}, ErrNotFound
}
