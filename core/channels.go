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

var (
	ErrClosed  = errors.New("channel is closed")
	ErrBlocked = errors.New("this person is blocked")
)

// Channel is an approved line between two roles. Nothing travels without one.
type Channel struct {
	ID           string
	PeerID       string // empty when both ends are on this computer
	Remote       Remote // the other end of a channel with a peer
	RemoteDevice string // where that end lives
	StoreID      string // the own space the peer writes to, "" for none
	AccessKind   string // the kind of space the peer offers, "" for none
	AccessNew    string // the kind of a changed space that waits for a yes
	Open         bool
	FileCapMB    int
	CapAskedMB   int  // a file cap one end asked for, 0 when none waits
	CapAskedHere bool // this end asked, the other one has to answer
	Legacy       bool // kept after its projects stopped sharing a workspace
	Test         bool
	Error        string
	CreatedAt    time.Time
	Sides        []Side // the ends on this computer
	DeviceID     string // the device of the user that owns it, "" for this one
}

// Remote is what the other end tells about its role.
type Remote struct {
	RoleID, Role, Project, Card string
	Avatar                      string `json:",omitempty"`
	Nonstop                     bool   `json:",omitempty"` // only in a share whose board is shown
	Person                      bool   `json:",omitempty"` // no role, but the peer themself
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
	Notify       bool
	Person       bool // no role, but the user themself
}

func (ch Channel) side(roleID string) (Side, bool) {
	i := slices.IndexFunc(ch.Sides, func(s Side) bool { return s.RoleID == roleID })
	if i < 0 {
		return Side{}, false
	}
	return ch.Sides[i], true
}

// other returns the role at the far end, seen from roleID.
func (ch Channel) other(roleID string) string {
	if ch.PeerID != "" && roleID != ch.Remote.RoleID {
		return ch.Remote.RoleID
	}
	for _, s := range ch.Sides {
		if s.RoleID != roleID {
			return s.RoleID
		}
	}
	return ""
}

// defaults reads what a new channel of a role starts with: the project's own
// choice, or else that of its workspace.
func defaults(ctx context.Context, q querier, roleID string) (s Side, fileCapMB int, err error) {
	s = Side{RoleID: roleID, AcceptUrgent: true, RemindIn: 3, RemindOut: 3, Notify: true}
	err = q.QueryRowContext(ctx, `SELECT COALESCE(p.ask_in, w.ask_in, 1), COALESCE(p.ask_out, 0), COALESCE(p.file_cap_mb, w.file_cap_mb, 50)
		FROM role r JOIN project p ON p.id = r.project_id LEFT JOIN workspace w ON w.id = p.workspace_id
		WHERE r.id = ? AND NOT r.removed`, roleID).Scan(&s.AskIn, &s.AskOut, &fileCapMB)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("role: %w", ErrNotFound)
	}
	return s, fileCapMB, err
}

// Defaults is what a new channel of this role would start with.
func (c *Core) Defaults(ctx context.Context, roleID string) (Side, int, error) {
	return defaults(ctx, c.db, roleID)
}

func insertSide(ctx context.Context, q querier, channelID string, s Side) error {
	_, err := q.ExecContext(ctx, `INSERT INTO side (channel_id, role_id, ask_in, ask_out, accept_urgent, remind_in, remind_out, auto_kinds, notify)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, channelID, s.RoleID, s.AskIn, s.AskOut, s.AcceptUrgent, s.RemindIn, s.RemindOut, joinKinds(s.AutoKinds), s.Notify)
	return err
}

// OpenInternal joins two roles of this computer that share a project or a
// workspace. The user asks and accepts in one go, so there is no invite.
func (c *Core) OpenInternal(ctx context.Context, roleA, roleB string) (Channel, error) {
	return c.openInternal(ctx, roleA, roleB, false)
}

// OpenOwnInvite joins two of the user's own workspaces by invite. The one that
// is invited must welcome that.
func (c *Core) OpenOwnInvite(ctx context.Context, inviter, invited string) (Channel, error) {
	return c.openInternal(ctx, inviter, invited, true)
}

func (c *Core) openInternal(ctx context.Context, roleA, roleB string, invited bool) (Channel, error) {
	if roleA == roleB {
		return Channel{}, fmt.Errorf("a role cannot have a channel with itself: %w", ErrInvalid)
	}
	id := newID()
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		var projA, projB, wsA, wsB string
		var welcome, exists bool
		err := tx.QueryRowContext(ctx, `SELECT a.project_id, b.project_id, COALESCE(pa.workspace_id, ''), COALESCE(pb.workspace_id, ''),
				COALESCE(wb.invite_other, 0),
				EXISTS (SELECT 1 FROM channel c JOIN side x ON x.channel_id = c.id AND x.role_id = a.id
					JOIN side y ON y.channel_id = c.id AND y.role_id = b.id WHERE c.status = 'open')
			FROM role a JOIN project pa ON pa.id = a.project_id, role b JOIN project pb ON pb.id = b.project_id
				LEFT JOIN workspace wb ON wb.id = pb.workspace_id
			WHERE a.id = ? AND b.id = ? AND a.device_id = '' AND b.device_id = ''`, roleA, roleB).Scan(&projA, &projB, &wsA, &wsB, &welcome, &exists)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("role: %w", ErrNotFound)
		}
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("these roles already share a channel: %w", ErrConflict)
		}
		if projA != projB && (wsA == "" || wsA != wsB) && !(invited && welcome) {
			return fmt.Errorf("these projects share no workspace: %w", ErrNotAllowed)
		}
		if projA != projB && wsA != "" && wsA == wsB {
			// A project of another device stays as that one has it.
			if err := linkProjects(ctx, tx, projA, projB); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		a, capA, err := defaults(ctx, tx, roleA)
		if err != nil {
			return err
		}
		b, capB, err := defaults(ctx, tx, roleB)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel (id, file_cap_mb, created_at) VALUES (?, ?, ?)`,
			id, min(capA, capB), c.now().UnixMilli()); err != nil {
			return err
		}
		if err := errors.Join(insertSide(ctx, tx, id, a), insertSide(ctx, tx, id, b)); err != nil {
			return err
		}
		return c.record(ctx, tx, ChannelTopic, "channel.opened", roleA, id)
	})
	if err != nil {
		return Channel{}, err
	}
	return c.Channel(ctx, id)
}

func (c *Core) Channel(ctx context.Context, id string) (Channel, error) {
	return channel(ctx, c.db, id)
}

func channel(ctx context.Context, q querier, id string) (Channel, error) {
	all, err := channels(ctx, q, `WHERE c.id = ?`, id)
	return one(all, err, "channel")
}

// Channels lists closed ones too, because old messages still name them.
func (c *Core) Channels(ctx context.Context) ([]Channel, error) { return channels(ctx, c.db, ``) }

func channels(ctx context.Context, q querier, where string, args ...any) ([]Channel, error) {
	rows, err := list(ctx, q, func(scan func(...any) error) (Channel, error) {
		var ch Channel
		var s Side
		var at int64
		var kinds string
		err := scan(&ch.ID, &ch.PeerID, &ch.Remote.RoleID, &ch.Remote.Role, &ch.Remote.Project, &ch.Remote.Card, &ch.Remote.Avatar, &ch.Remote.Person, &ch.RemoteDevice, &ch.StoreID, &ch.AccessKind, &ch.AccessNew, &ch.Open,
			&ch.FileCapMB, &ch.CapAskedMB, &ch.CapAskedHere, &ch.Legacy, &ch.Test, &ch.Error, &at,
			&s.RoleID, &s.AskIn, &s.AskOut, &s.AcceptUrgent, &s.RemindIn, &s.RemindOut, &kinds, &s.Notify, &s.Person, &ch.DeviceID)
		for k := range strings.FieldsSeq(kinds) {
			s.AutoKinds = append(s.AutoKinds, Kind(k))
		}
		ch.CreatedAt, ch.Sides = time.UnixMilli(at), []Side{s}
		return ch, err
	}, `SELECT c.id, COALESCE(c.peer_id, ''), c.remote_role_id, c.remote_role, c.remote_project, c.remote_card, c.remote_avatar, c.remote_person, c.remote_device, c.store_id, c.access_kind, c.access_new, c.status = 'open',
			c.file_cap_mb, c.cap_asked_mb, c.cap_asked_here, c.legacy, c.test, c.error, c.created_at,
			s.role_id, s.ask_in, s.ask_out, s.accept_urgent, s.remind_in, s.remind_out, s.auto_kinds, s.notify, r.person, r.device_id
		FROM channel c JOIN side s ON s.channel_id = c.id JOIN role r ON r.id = s.role_id `+where+` ORDER BY c.id, s.rowid`, args...)
	var out []Channel
	for _, ch := range rows {
		if n := len(out); n > 0 && out[n-1].ID == ch.ID {
			out[n-1].Sides = append(out[n-1].Sides, ch.Sides...)
			continue
		}
		out = append(out, ch)
	}
	return out, err
}

func joinKinds(kinds []Kind) string {
	s := make([]string, len(kinds))
	for i, k := range kinds {
		s[i] = string(k)
	}
	return strings.Join(s, " ")
}

// SetSide saves what one end decided. The other end is not asked.
func (c *Core) SetSide(ctx context.Context, channelID string, s Side) error {
	if s.RemindIn < 0 || s.RemindOut < 0 {
		return fmt.Errorf("a reminder cap is negative: %w", ErrInvalid)
	}
	for _, k := range s.AutoKinds {
		if !slices.Contains(Kinds, k) {
			return fmt.Errorf("message kind %q: %w", k, ErrInvalid)
		}
	}
	return c.update(ctx, `UPDATE side SET ask_in = ?, ask_out = ?, accept_urgent = ?, remind_in = ?, remind_out = ?, auto_kinds = ?, notify = ?
		WHERE channel_id = ? AND role_id = ?`,
		s.AskIn, s.AskOut, s.AcceptUrgent, s.RemindIn, s.RemindOut, joinKinds(s.AutoKinds), s.Notify, channelID, s.RoleID)
}

// AskFileCap changes the file cap. With a peer it takes effect once they agree.
func (c *Core) AskFileCap(ctx context.Context, channelID string, mb int) error {
	if mb <= 0 {
		return fmt.Errorf("file cap: %w", ErrInvalid)
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		ch, err := channel(ctx, tx, channelID)
		if err != nil {
			return err
		}
		if ch.PeerID == "" {
			_, err := tx.ExecContext(ctx, `UPDATE channel SET file_cap_mb = ? WHERE id = ?`, mb, channelID)
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel SET cap_asked_mb = ?, cap_asked_here = 1 WHERE id = ?`, mb, channelID); err != nil {
			return err
		}
		return c.enqueue(ctx, tx, ch, newID(), capAsk, wireCap{MB: mb}, "")
	})
}

// AnswerFileCap answers what the other end asked for.
func (c *Core) AnswerFileCap(ctx context.Context, channelID string, accept bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		ch, err := channel(ctx, tx, channelID)
		if err != nil {
			return err
		}
		if ch.CapAskedMB == 0 || ch.CapAskedHere {
			return ErrWrongStatus
		}
		if accept {
			ch.FileCapMB = ch.CapAskedMB
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel SET file_cap_mb = ?, cap_asked_mb = 0 WHERE id = ?`, ch.FileCapMB, channelID); err != nil {
			return err
		}
		return c.enqueue(ctx, tx, ch, newID(), capSet, wireCap{MB: ch.FileCapMB}, "")
	})
}

// CloseChannel ends a channel. With drop, what no agent has seen yet is
// deleted; without it those messages are still delivered.
func (c *Core) CloseChannel(ctx context.Context, id string, drop bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error { return c.closeChannel(ctx, tx, id, drop) })
}

func (c *Core) closeChannel(ctx context.Context, tx *sql.Tx, id string, drop bool) error {
	ch, err := channel(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := mustAffect(tx.ExecContext(ctx, `UPDATE channel SET status = 'closed' WHERE id = ? AND status = 'open'`, id)); err != nil {
		return err
	}
	if drop {
		if err := c.dropPending(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := c.waitsOver(ctx, tx, ""); err != nil {
		return err
	}
	if !ch.Line() {
		if err := c.record(ctx, tx, ChannelTopic, "channel.closed", ch.Sides[0].RoleID, id); err != nil {
			return err
		}
	}
	if ch.PeerID == "" {
		return nil
	}
	return c.enqueue(ctx, tx, ch, newID(), closed, wireClose{Drop: drop}, "")
}

func (c *Core) dropPending(ctx context.Context, tx *sql.Tx, channelID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM outbox WHERE channel_id = ? AND kind NOT IN (SELECT value FROM json_each(?))`, channelID, toJSON(chatKinds)); err != nil {
		return err
	}
	if err := c.dropJobs(ctx, tx, channelID, Held, Sent, Waiting, Approved); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM message WHERE channel_id = ? AND status IN (?, ?, ?, ?)`,
		channelID, Held, Sent, Waiting, Approved)
	return err
}

// Snooze scopes: everything, one project or one channel.
const SnoozeAll = "all"

func SnoozeProject(id string) string { return "project:" + id }
func SnoozeChannel(id string) string { return "channel:" + id }

// Snooze holds messages back from agents and the user until a moment. The zero
// time ends it.
func (c *Core) Snooze(ctx context.Context, scope string, until time.Time) error {
	if until.IsZero() {
		_, err := c.db.ExecContext(ctx, `DELETE FROM snooze WHERE scope = ?`, scope)
		c.changed()
		return err
	}
	return c.update(ctx, `INSERT INTO snooze (scope, until) VALUES (?, ?) ON CONFLICT (scope) DO UPDATE SET until = excluded.until`,
		scope, until.UnixMilli())
}

// Snoozes lists the scopes that are held right now.
func (c *Core) Snoozes(ctx context.Context) (map[string]time.Time, error) {
	return c.snoozes(ctx, c.db)
}

func (c *Core) snoozes(ctx context.Context, q querier) (map[string]time.Time, error) {
	type hold struct {
		scope string
		until int64
	}
	all, err := list(ctx, q, func(scan func(...any) error) (hold, error) {
		var h hold
		return h, scan(&h.scope, &h.until)
	}, `SELECT scope, until FROM snooze WHERE until > ?`, c.now().UnixMilli())
	out := map[string]time.Time{}
	for _, h := range all {
		out[h.scope] = time.UnixMilli(h.until)
	}
	return out, err
}
