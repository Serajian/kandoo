package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var ErrClosed = errors.New("channel is closed")

// Channel is an approved line between two roles. Nothing travels without one.
type Channel struct {
	ID        string
	Internal  bool // both ends are on this computer
	Open      bool
	FileCapMB int
	CreatedAt time.Time
	Sides     []Side // the ends on this computer
}

// Side holds what one end decided for itself.
type Side struct {
	RoleID       string
	AskIn        bool // incoming messages wait for the user
	AskOut       bool // what the agent writes waits for the user
	AcceptUrgent bool
	RemindIn     int    // reminders accepted for one message
	RemindOut    int    // reminders the own agent may send for one message
	AutoKinds    []Kind // kinds that reach the agent even when AskIn is on
}

func (ch Channel) side(roleID string) (Side, bool) {
	i := slices.IndexFunc(ch.Sides, func(s Side) bool { return s.RoleID == roleID })
	if i < 0 {
		return Side{}, false
	}
	return ch.Sides[i], true
}

// OpenInternal joins two roles of this computer. The user asks and accepts in
// one go, so there is no invite.
func (c *Core) OpenInternal(ctx context.Context, roleA, roleB string) (Channel, error) {
	if roleA == roleB {
		return Channel{}, fmt.Errorf("a role cannot have a channel with itself: %w", ErrInvalid)
	}
	id := newID()
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		var exists bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM channel c
			JOIN side a ON a.channel_id = c.id AND a.role_id = ?
			JOIN side b ON b.channel_id = c.id AND b.role_id = ?
			WHERE c.status = 'open')`, roleA, roleB).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("these roles already share a channel: %w", ErrConflict)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel (id, internal, created_at) VALUES (?, 1, ?)`,
			id, c.now().UnixMilli()); err != nil {
			return err
		}
		for _, r := range []string{roleA, roleB} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO side (channel_id, role_id) VALUES (?, ?)`, id, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Channel{}, err
	}
	return c.Channel(ctx, id)
}

func (c *Core) Channel(ctx context.Context, id string) (Channel, error) {
	all, err := c.channels(ctx, `WHERE c.id = ?`, id)
	if err != nil {
		return Channel{}, err
	}
	if len(all) == 0 {
		return Channel{}, fmt.Errorf("channel: %w", ErrNotFound)
	}
	return all[0], nil
}

func (c *Core) Channels(ctx context.Context) ([]Channel, error) { return c.channels(ctx, ``) }

func (c *Core) channels(ctx context.Context, where string, args ...any) ([]Channel, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT c.id, c.internal, c.status = 'open', c.file_cap_mb, c.created_at,
			s.role_id, s.ask_in, s.ask_out, s.accept_urgent, s.remind_in, s.remind_out, s.auto_kinds
		FROM channel c JOIN side s ON s.channel_id = c.id `+where+` ORDER BY c.id, s.rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		var ch Channel
		var s Side
		var at int64
		var kinds string
		if err := rows.Scan(&ch.ID, &ch.Internal, &ch.Open, &ch.FileCapMB, &at,
			&s.RoleID, &s.AskIn, &s.AskOut, &s.AcceptUrgent, &s.RemindIn, &s.RemindOut, &kinds); err != nil {
			return nil, err
		}
		for k := range strings.FieldsSeq(kinds) {
			s.AutoKinds = append(s.AutoKinds, Kind(k))
		}
		if n := len(out); n > 0 && out[n-1].ID == ch.ID {
			out[n-1].Sides = append(out[n-1].Sides, s)
			continue
		}
		ch.CreatedAt = time.UnixMilli(at)
		ch.Sides = []Side{s}
		out = append(out, ch)
	}
	return out, rows.Err()
}

// SetSide saves what one end decided. The other end is not asked.
func (c *Core) SetSide(ctx context.Context, channelID string, s Side) error {
	if s.RemindIn < 0 || s.RemindOut < 0 {
		return fmt.Errorf("a reminder cap is negative: %w", ErrInvalid)
	}
	kinds := make([]string, 0, len(s.AutoKinds))
	for _, k := range s.AutoKinds {
		if !slices.Contains(Kinds, k) {
			return fmt.Errorf("message kind %q: %w", k, ErrInvalid)
		}
		kinds = append(kinds, string(k))
	}
	return mustAffect(c.db.ExecContext(ctx, `UPDATE side SET ask_in = ?, ask_out = ?, accept_urgent = ?,
			remind_in = ?, remind_out = ?, auto_kinds = ? WHERE channel_id = ? AND role_id = ?`,
		s.AskIn, s.AskOut, s.AcceptUrgent, s.RemindIn, s.RemindOut, strings.Join(kinds, " "), channelID, s.RoleID))
}

// CloseChannel ends a channel. With drop, what no agent has seen yet is
// deleted; without it those messages are still delivered.
func (c *Core) CloseChannel(ctx context.Context, id string, drop bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if err := mustAffect(tx.ExecContext(ctx, `UPDATE channel SET status = 'closed' WHERE id = ? AND status = 'open'`, id)); err != nil {
			return err
		}
		if !drop {
			return nil
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM message WHERE channel_id = ? AND status IN (?, ?, ?)`,
			id, Held, Waiting, Approved)
		return err
	})
}
