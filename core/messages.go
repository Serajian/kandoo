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

type Kind string

const (
	Question Kind = "question"
	Answer   Kind = "answer"
	Task     Kind = "task"
	Result   Kind = "result"
	Progress Kind = "status"
	Notice   Kind = "notice"
	Cancel   Kind = "cancel"
)

var Kinds = []Kind{Question, Answer, Task, Result, Progress, Notice, Cancel}

type Status string

const (
	Held      Status = "held"      // waits for the sender's own user
	Waiting   Status = "waiting"   // waits for the receiver's user
	Approved  Status = "approved"  // may go to an agent, none has it yet
	Rejected  Status = "rejected"  // the receiver's user, or the sender's own, said no
	Delivered Status = "delivered" // an agent has it
	Done      Status = "done"      // answered, or the result came back
)

var (
	ErrNotAllowed  = errors.New("not allowed")
	ErrWrongStatus = errors.New("the message is past that step")
	ErrReminderCap = errors.New("no reminder left for this message")
)

type Message struct {
	ID          string
	ChannelID   string
	FromRole    string
	ToRole      string
	Kind        Kind
	Urgent      bool
	Manual      bool // written by a person, not an agent
	Title       string
	Body        string
	ReplyTo     string
	ThreadID    string // the first message of the thread
	Status      Status
	Reason      string // why it was rejected
	FromSession string
	ToSession   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Reminders   []time.Time
}

type NewMessage struct {
	ChannelID string
	FromRole  string
	Kind      Kind
	Urgent    bool
	Manual    bool
	Title     string
	Body      string
	ReplyTo   string
	Session   string // the agent session that writes it
}

// Send puts a message on a channel. The caller learns from Status whether it
// waits for somebody.
func (c *Core) Send(ctx context.Context, n NewMessage) (Message, error) {
	n.Title = strings.TrimSpace(n.Title)
	if n.Title == "" || strings.ContainsAny(n.Title, "\r\n") {
		return Message{}, fmt.Errorf("a message needs a title of one line: %w", ErrInvalid)
	}
	if !slices.Contains(Kinds, n.Kind) {
		return Message{}, fmt.Errorf("message kind %q: %w", n.Kind, ErrInvalid)
	}
	ch, err := c.Channel(ctx, n.ChannelID)
	if err != nil {
		return Message{}, err
	}
	if !ch.Open {
		return Message{}, ErrClosed
	}
	from, ok := ch.side(n.FromRole)
	if !ok {
		return Message{}, fmt.Errorf("role is not on this channel: %w", ErrNotAllowed)
	}
	var to Side
	for _, s := range ch.Sides {
		if s.RoleID != from.RoleID {
			to = s
		}
	}
	now := c.now()
	m := Message{
		ID: newID(), ChannelID: ch.ID, FromRole: from.RoleID, ToRole: to.RoleID, Kind: n.Kind, Urgent: n.Urgent,
		Manual: n.Manual, Title: n.Title, Body: n.Body, ReplyTo: n.ReplyTo, FromSession: n.Session,
		CreatedAt: now, UpdatedAt: now,
	}
	m.ThreadID = m.ID
	if err := c.link(ctx, &m); err != nil {
		return Message{}, err
	}
	// A person who writes a message has approved it by sending it.
	if from.AskOut && !n.Manual {
		m.Status = Held
	} else {
		m.Status = arrival(to, m.Kind)
	}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO message (id, channel_id, from_role, to_role, kind, urgent, manual,
				title, body, reply_to, thread_id, status, from_session, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.ChannelID, m.FromRole, m.ToRole, m.Kind, m.Urgent, m.Manual, m.Title, m.Body, m.ReplyTo,
			m.ThreadID, m.Status, m.FromSession, now.UnixMilli(), now.UnixMilli())
		if err != nil {
			return err
		}
		return c.settle(ctx, tx, m)
	})
	return m, err
}

// link checks what the message answers and puts it in that thread.
func (c *Core) link(ctx context.Context, m *Message) error {
	needs := map[Kind]Kind{Answer: Question, Result: Task}[m.Kind]
	if m.ReplyTo == "" {
		if needs != "" || m.Kind == Cancel {
			return fmt.Errorf("a %s must name the message it is about: %w", m.Kind, ErrInvalid)
		}
		return nil
	}
	parent, err := c.Message(ctx, m.ReplyTo)
	if err != nil {
		return err
	}
	if parent.ChannelID != m.ChannelID {
		return fmt.Errorf("the message it replies to is on another channel: %w", ErrNotAllowed)
	}
	if needs != "" && (parent.Kind != needs || parent.ToRole != m.FromRole) {
		return fmt.Errorf("a %s goes to a %s this role received: %w", m.Kind, needs, ErrInvalid)
	}
	if m.Kind == Cancel && parent.FromRole != m.FromRole {
		return fmt.Errorf("only the sender can cancel a message: %w", ErrNotAllowed)
	}
	m.ThreadID = parent.ThreadID
	return nil
}

func arrival(to Side, k Kind) Status {
	if to.AskIn && !slices.Contains(to.AutoKinds, k) {
		return Waiting
	}
	return Approved
}

// settle closes the question or task a message answers, once it is on its way.
func (c *Core) settle(ctx context.Context, tx *sql.Tx, m Message) error {
	if m.Status == Held || (m.Kind != Answer && m.Kind != Result) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE message SET status = ?, updated_at = ? WHERE id = ?`,
		Done, c.now().UnixMilli(), m.ReplyTo)
	return err
}

// Approve lets a message pass the user it waits for: the sender's own first,
// the receiver's after that.
func (c *Core) Approve(ctx context.Context, id string) (Message, error) {
	m, err := c.Message(ctx, id)
	if err != nil {
		return Message{}, err
	}
	next := Approved
	if m.Status == Held {
		ch, err := c.Channel(ctx, m.ChannelID)
		if err != nil {
			return Message{}, err
		}
		to, _ := ch.side(m.ToRole)
		next = arrival(to, m.Kind)
	} else if m.Status != Waiting {
		return Message{}, ErrWrongStatus
	}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		if err := c.move(ctx, tx, id, m.Status, next, ""); err != nil {
			return err
		}
		m.Status = next
		return c.settle(ctx, tx, m)
	})
	return m, err
}

// Reject stops a message. The reason is optional and reaches the sender.
func (c *Core) Reject(ctx context.Context, id, reason string) (Message, error) {
	m, err := c.Message(ctx, id)
	if err != nil {
		return Message{}, err
	}
	if m.Status != Held && m.Status != Waiting {
		return Message{}, ErrWrongStatus
	}
	reason = strings.TrimSpace(reason)
	err = c.inTx(ctx, func(tx *sql.Tx) error { return c.move(ctx, tx, id, m.Status, Rejected, reason) })
	m.Status, m.Reason = Rejected, reason
	return m, err
}

// move changes a status only from the one the caller saw, so two clicks cannot
// both win.
func (c *Core) move(ctx context.Context, tx *sql.Tx, id string, from, to Status, reason string) error {
	err := mustAffect(tx.ExecContext(ctx, `UPDATE message SET status = ?, reason = ?, updated_at = ? WHERE id = ? AND status = ?`,
		to, reason, c.now().UnixMilli(), id, from))
	if errors.Is(err, ErrNotFound) {
		return ErrWrongStatus
	}
	return err
}

// Remind asks the receiver's user again. A person may always remind; the caps
// hold for agents on the way out and for everybody on the way in.
func (c *Core) Remind(ctx context.Context, id, byRole string, manual bool) error {
	m, err := c.Message(ctx, id)
	if err != nil {
		return err
	}
	if m.FromRole != byRole {
		return fmt.Errorf("only the sender can remind: %w", ErrNotAllowed)
	}
	if m.Status != Waiting {
		return ErrWrongStatus
	}
	ch, err := c.Channel(ctx, m.ChannelID)
	if err != nil {
		return err
	}
	from, _ := ch.side(m.FromRole)
	to, _ := ch.side(m.ToRole)
	n := len(m.Reminders)
	if n >= to.RemindIn || (!manual && n >= from.RemindOut) {
		return ErrReminderCap
	}
	_, err = c.db.ExecContext(ctx, `INSERT INTO reminder (message_id, at) VALUES (?, ?)`, id, c.now().UnixMilli())
	return err
}

func (c *Core) Message(ctx context.Context, id string) (Message, error) {
	all, err := c.messages(ctx, `WHERE m.id = ?`, id)
	if err != nil {
		return Message{}, err
	}
	if len(all) == 0 {
		return Message{}, fmt.Errorf("message: %w", ErrNotFound)
	}
	return all[0], nil
}

// Messages lists everything, urgent first and then the newest.
func (c *Core) Messages(ctx context.Context) ([]Message, error) { return c.messages(ctx, ``) }

// Thread lists one conversation from its first message on.
func (c *Core) Thread(ctx context.Context, threadID string) ([]Message, error) {
	all, err := c.messages(ctx, `WHERE m.thread_id = ?`, threadID)
	slices.SortFunc(all, func(a, b Message) int { return strings.Compare(a.ID, b.ID) })
	return all, err
}

func (c *Core) messages(ctx context.Context, where string, args ...any) ([]Message, error) {
	// urgent counts only where the receiver takes it seriously.
	rows, err := c.db.QueryContext(ctx, `SELECT m.id, m.channel_id, m.from_role, m.to_role, m.kind,
			m.urgent AND COALESCE(s.accept_urgent, 1) AS urgent, m.manual, m.title, m.body, m.reply_to, m.thread_id,
			m.status, m.reason, m.from_session, m.to_session, m.created_at, m.updated_at,
			COALESCE((SELECT group_concat(at, ' ') FROM reminder r WHERE r.message_id = m.id), '')
		FROM message m LEFT JOIN side s ON s.channel_id = m.channel_id AND s.role_id = m.to_role `+where+`
		ORDER BY urgent DESC, m.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		var created, updated int64
		var reminders string
		if err := rows.Scan(&m.ID, &m.ChannelID, &m.FromRole, &m.ToRole, &m.Kind, &m.Urgent, &m.Manual, &m.Title,
			&m.Body, &m.ReplyTo, &m.ThreadID, &m.Status, &m.Reason, &m.FromSession, &m.ToSession, &created, &updated,
			&reminders); err != nil {
			return nil, err
		}
		m.CreatedAt, m.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
		for f := range strings.FieldsSeq(reminders) {
			var ms int64
			if _, err := fmt.Sscan(f, &ms); err != nil {
				return nil, fmt.Errorf("reminder time: %w", err)
			}
			m.Reminders = append(m.Reminders, time.UnixMilli(ms))
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
