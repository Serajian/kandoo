package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	Sent      Status = "sent"      // on its way to a peer
	Waiting   Status = "waiting"   // waits for the receiver's user
	Approved  Status = "approved"  // may go to an agent, none has it yet
	Rejected  Status = "rejected"  // the receiver's user, or the sender's own, said no
	Delivered Status = "delivered" // an agent has it
	Done      Status = "done"      // answered, or the work ended
)

var (
	ErrNotAllowed  = errors.New("not allowed")
	ErrWrongStatus = errors.New("the message is past that step")
	ErrReminderCap = errors.New("no reminder left for this message")
	ErrTooBig      = errors.New("the file is over the cap of this channel")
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
	DecidedOn   string // the device that approved or rejected it
	FromSession string
	ToSession   string
	StoreID     string // the storage space that still holds a copy
	Wiped       bool   // body and files were cleared
	Error       string // why it does not get through
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Reminders   []time.Time
	Files       []File
	Checks      []string  // for a task: what must be true in the end
	Chat        *Handover `json:",omitempty"` // for the kind FromChat
	Job         *Job      `json:"-"`          // for the kinds FromBoard, FromNote and FromCheck, and for a result to check
	InLine      bool      `json:"-"`          // for FromBoard: its turn came, nobody started it
	Card        string    `json:"-"`          // of the sender, when the session that claims this has not read it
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
	Session   string   // the agent session that writes it
	Files     []string // absolute paths
	Checks    []string // for a task, which an agent cannot send without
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
	if n.Kind != Task {
		n.Checks = nil
	} else if len(checksOf(n.Checks)) == 0 && !n.Manual {
		return Message{}, fmt.Errorf("a task needs conditions: what must be true when it is done, so that it can be checked: %w", ErrInvalid)
	}
	ch, err := c.Channel(ctx, n.ChannelID)
	if err != nil {
		return Message{}, err
	}
	if ch.DeviceID != "" {
		return Message{}, ErrElsewhere
	}
	from, ok := ch.side(n.FromRole)
	if !ok {
		return Message{}, fmt.Errorf("role is not on this channel: %w", ErrNotAllowed)
	}
	if ch.Remote.Person && n.Kind == Task {
		return Message{}, fmt.Errorf("a person without a role takes no task, ask them a question: %w", ErrNotAllowed)
	}
	if ch.PeerID == "" && ch.Line() && n.Kind == Task {
		return Message{}, fmt.Errorf("between a user and their own role a task goes on the board: %w", ErrNotAllowed)
	}
	now := c.now()
	m := Message{
		ID: newID(), ChannelID: ch.ID, FromRole: from.RoleID, ToRole: ch.other(from.RoleID), Kind: n.Kind, Urgent: n.Urgent,
		Manual: n.Manual, Title: n.Title, Body: n.Body, ReplyTo: n.ReplyTo, FromSession: n.Session, Checks: n.Checks,
		CreatedAt: now, UpdatedAt: now,
	}
	m.ThreadID = m.ID
	m.Files, err = c.takeFiles(ctx, ch, from.RoleID, n)
	if err != nil {
		return Message{}, err
	}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		// Read again: the channel may have closed while the files were copied.
		if ch, err = channel(ctx, tx, ch.ID); err != nil {
			return err
		}
		if !ch.Open {
			return ErrClosed
		}
		if err := link(ctx, tx, &m); err != nil {
			return err
		}
		m.Status = Held
		// A person who writes a message has approved it by sending it.
		if !from.AskOut || n.Manual {
			if err := c.place(ctx, tx, ch, &m); err != nil {
				return err
			}
		}
		if err := insertMessage(ctx, tx, m); err != nil {
			return err
		}
		return c.heard(ctx, tx, m)
	})
	if err != nil {
		c.removeFiles(m.Files)
		return Message{}, err
	}
	return m, nil
}

func insertMessage(ctx context.Context, q querier, m Message) error {
	_, err := q.ExecContext(ctx, `INSERT INTO message (id, channel_id, from_role, to_role, kind, urgent, manual,
			title, body, reply_to, thread_id, status, from_session, store_id, created_at, updated_at, checks)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ChannelID, m.FromRole, m.ToRole, m.Kind, m.Urgent, m.Manual, m.Title, m.Body, m.ReplyTo,
		m.ThreadID, m.Status, m.FromSession, m.StoreID, m.CreatedAt.UnixMilli(), m.UpdatedAt.UnixMilli(), toJSON(append([]string{}, m.Checks...)))
	if err != nil {
		return err
	}
	for _, f := range m.Files {
		if _, err := q.ExecContext(ctx, `INSERT INTO attachment (id, channel_id, message_id, name, size, sha256, here) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET message_id = excluded.message_id WHERE channel_id = excluded.channel_id`,
			f.ID, m.ChannelID, m.ID, f.Name, f.Size, f.SHA256, f.Here); err != nil {
			return err
		}
	}
	return nil
}

// link checks what the message answers and puts it in that thread.
func link(ctx context.Context, q querier, m *Message) error {
	needs := map[Kind]Kind{Answer: Question, Result: Task}[m.Kind]
	if m.ReplyTo == "" {
		if needs != "" || m.Kind == Cancel {
			return fmt.Errorf("a %s must name the message it is about: %w", m.Kind, ErrInvalid)
		}
		return nil
	}
	parent, err := message(ctx, q, m.ReplyTo)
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

// place moves a message on after its sender's side is done with it: out to the
// peer, or to the other role on this computer.
func (c *Core) place(ctx context.Context, tx *sql.Tx, ch Channel, m *Message) error {
	if ch.PeerID != "" {
		m.Status = Sent
		w := wireMessage{Kind: m.Kind, Urgent: m.Urgent, Manual: m.Manual, Title: m.Title, Body: m.Body + conditions(m.Checks), Checks: m.Checks,
			ReplyTo: m.ReplyTo, ThreadID: m.ThreadID, CreatedAt: m.CreatedAt.UnixMilli()}
		for _, f := range m.Files { // ahead of the message, so it arrives complete
			if err := c.enqueue(ctx, tx, ch, f.ID, fileSent, f.wire(), f.ID); err != nil {
				return err
			}
			w.Files = append(w.Files, f.wire())
		}
		if err := c.enqueue(ctx, tx, ch, m.ID, messageSent, w, ""); err != nil {
			return err
		}
	} else {
		to, _ := ch.side(m.ToRole)
		m.Status = arrival(to, m.Kind)
		if to.Person {
			m.Status = arrivalAtPerson(m.Kind)
		}
		switch m.Kind {
		case Task:
			m.Status = Approved // it lies on the board until the user starts it
			if err := c.openJob(ctx, tx, *m); err != nil {
				return err
			}
		case Result:
			_, ok, err := jobOf(ctx, tx, m.ReplyTo)
			if err != nil {
				return err
			}
			if ok {
				m.Status = Approved // the check of the card is the only question
			}
		}
	}
	return c.settle(ctx, tx, m)
}

// conditions writes them for a Kandoo that knows them only as text.
func conditions(checks []string) string {
	var b strings.Builder
	for i, x := range checksOf(checks) {
		if i == 0 {
			b.WriteString("\n\nDone when:")
		}
		b.WriteString("\n- " + x.Text)
	}
	return b.String()
}

func arrival(to Side, k Kind) Status {
	if to.AskIn && !slices.Contains(to.AutoKinds, k) {
		return Waiting
	}
	return Approved
}

// arrivalAtPerson is arrival where no agent takes the message.
func arrivalAtPerson(k Kind) Status {
	if k == Question {
		return Delivered // until they answer
	}
	return Done
}

// settle closes the question or task a message answers, and the job of a task.
func (c *Core) settle(ctx context.Context, tx *sql.Tx, m *Message) error {
	if m.Kind == Cancel || m.Kind == Result {
		begun, err := c.jobAnswered(ctx, tx, *m)
		if err != nil {
			return err
		}
		if m.Kind == Cancel && !begun && m.Status == Approved {
			m.Status = Done // no agent has heard of the task
		}
	}
	if m.Kind != Answer && m.Kind != Result {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE message SET status = ?, updated_at = ? WHERE id = ?`, Done, c.now().UnixMilli(), m.ReplyTo)
	return err
}

// Approve lets a message pass the user it waits for: the sender's own first,
// the receiver's after that. A task goes to the agent at once.
func (c *Core) Approve(ctx context.Context, id string) (Message, error) {
	return c.approve(ctx, id, true)
}

// ApproveLater is Approve for a task that stays on the board until it is started.
func (c *Core) ApproveLater(ctx context.Context, id string) (Message, error) {
	return c.approve(ctx, id, false)
}

func (c *Core) approve(ctx context.Context, id string, start bool) (Message, error) {
	return c.decide(ctx, id, c.deciding(ctx), func(tx *sql.Tx, ch Channel, m *Message) error {
		switch m.Status {
		case Held:
			if !ch.Open {
				return ErrClosed
			}
			return c.place(ctx, tx, ch, m)
		case Waiting:
			m.Status = Approved
			return c.jobFollows(ctx, tx, *m, start)
		}
		return ErrWrongStatus
	})
}

// Reject stops a message. The reason is optional and reaches the sender.
func (c *Core) Reject(ctx context.Context, id, reason string) (Message, error) {
	return c.decide(ctx, id, c.deciding(ctx), func(tx *sql.Tx, _ Channel, m *Message) error {
		if m.Status != Held && m.Status != Waiting {
			return ErrWrongStatus
		}
		m.Status, m.Reason = Rejected, strings.TrimSpace(reason)
		return c.jobFollows(ctx, tx, *m, false)
	})
}

// Reopen takes back a decision, as long as no agent has the message.
func (c *Core) Reopen(ctx context.Context, id string) (Message, error) {
	return c.decide(ctx, id, "", func(tx *sql.Tx, ch Channel, m *Message) error {
		if _, mine := ch.side(m.ToRole); !mine || (m.Status != Approved && m.Status != Rejected) {
			return ErrWrongStatus
		}
		m.Status, m.Reason = Waiting, ""
		return c.jobFollows(ctx, tx, *m, false)
	})
}

func (c *Core) decide(ctx context.Context, id, device string, change func(*sql.Tx, Channel, *Message) error) (Message, error) {
	var m Message
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if m, err = message(ctx, tx, id); err != nil {
			return err
		}
		ch, err := channel(ctx, tx, m.ChannelID)
		if err != nil {
			return err
		}
		if ch.DeviceID != "" {
			return ErrElsewhere
		}
		if err := change(tx, ch, &m); err != nil {
			return err
		}
		m.DecidedOn = device
		return c.saveStatus(ctx, tx, ch, m)
	})
	return m, err
}

// saveStatus stores the status of a message and tells the peer who sent it.
func (c *Core) saveStatus(ctx context.Context, tx *sql.Tx, ch Channel, m Message) error {
	if err := mustAffect(tx.ExecContext(ctx, `UPDATE message SET status = ?, reason = ?, decided_on = ?, to_session = ?, updated_at = ? WHERE id = ?`,
		m.Status, m.Reason, m.DecidedOn, m.ToSession, c.now().UnixMilli(), m.ID)); err != nil {
		return err
	}
	if err := c.heard(ctx, tx, m); err != nil {
		return err
	}
	if ch.PeerID != "" && m.FromRole == ch.Remote.RoleID {
		return c.enqueue(ctx, tx, ch, newID(), statusChanged, wireStatus{MessageID: m.ID, Status: m.Status, Reason: m.Reason, Device: m.DecidedOn}, "")
	}
	return nil
}

// Remind asks the receiver's user again. A person may always remind; the caps
// hold for agents on the way out and for everybody on the way in.
func (c *Core) Remind(ctx context.Context, id, byRole string, manual bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		m, err := message(ctx, tx, id)
		if err != nil {
			return err
		}
		if m.FromRole != byRole {
			return fmt.Errorf("only the sender can remind: %w", ErrNotAllowed)
		}
		if m.Status != Waiting && m.Status != Sent {
			return ErrWrongStatus
		}
		ch, err := channel(ctx, tx, m.ChannelID)
		if err != nil {
			return err
		}
		from, _ := ch.side(m.FromRole)
		n := len(m.Reminders)
		if !manual && n >= from.RemindOut {
			return ErrReminderCap
		}
		if to, here := ch.side(m.ToRole); here && n >= to.RemindIn {
			return ErrReminderCap
		}
		rid := newID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO reminder (id, message_id, at) VALUES (?, ?, ?)`, rid, id, c.now().UnixMilli()); err != nil {
			return err
		}
		if ch.PeerID == "" {
			return nil
		}
		return c.enqueue(ctx, tx, ch, rid, reminded, wireRemind{MessageID: id}, "")
	})
}

func (c *Core) Message(ctx context.Context, id string) (Message, error) {
	return message(ctx, c.db, id)
}

func message(ctx context.Context, q querier, id string) (Message, error) {
	all, err := messages(ctx, q, `WHERE m.id = ?`, id)
	return one(all, err, "message")
}

// Messages lists everything, urgent first and then the newest.
func (c *Core) Messages(ctx context.Context) ([]Message, error) { return messages(ctx, c.db, ``) }

// Thread lists one conversation from its first message on.
func (c *Core) Thread(ctx context.Context, threadID string) ([]Message, error) {
	all, err := messages(ctx, c.db, `WHERE m.thread_id = ?`, threadID)
	slices.SortFunc(all, func(a, b Message) int { return cmp.Compare(a.ID, b.ID) })
	return all, err
}

func messages(ctx context.Context, q querier, where string, args ...any) ([]Message, error) {
	// urgent counts only where the receiver takes it seriously. A few failed
	// tries are normal, a peer may just be asleep between two of them.
	return list(ctx, q, func(scan func(...any) error) (Message, error) {
		var m Message
		var created, updated int64
		var reminders, files, checks string
		var ms []int64
		if err := scan(&m.ID, &m.ChannelID, &m.FromRole, &m.ToRole, &m.Kind, &m.Urgent, &m.Manual, &m.Title,
			&m.Body, &m.ReplyTo, &m.ThreadID, &m.Status, &m.Reason, &m.DecidedOn, &m.FromSession, &m.ToSession,
			&m.StoreID, &m.Wiped, &created, &updated, &m.Error, &reminders, &files, &checks); err != nil {
			return m, err
		}
		if err := errors.Join(fromJSON(reminders, &ms), fromJSON(files, &m.Files), fromJSON(checks, &m.Checks)); err != nil {
			return m, fmt.Errorf("read message %s: %w", m.ID, err)
		}
		for _, x := range ms {
			m.Reminders = append(m.Reminders, time.UnixMilli(x))
		}
		m.CreatedAt, m.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
		return m, nil
	}, `SELECT m.id, m.channel_id, m.from_role, m.to_role, m.kind,
			m.urgent AND COALESCE(s.accept_urgent, 1) AS urgent, m.manual, m.title, m.body, m.reply_to, m.thread_id,
			m.status, m.reason, m.decided_on, m.from_session, m.to_session, m.store_id, m.wiped, m.created_at, m.updated_at,
			COALESCE((SELECT error FROM outbox o WHERE o.id = m.id AND o.tries >= 3), ''),
			(SELECT json_group_array(at) FROM reminder r WHERE r.message_id = m.id),
			(SELECT json_group_array(json_object('ID', a.id, 'Name', a.name, 'Size', a.size, 'SHA256', a.sha256,
				'Here', json(iif(a.here, 'true', 'false')))) FROM attachment a WHERE a.message_id = m.id), m.checks
		FROM message m LEFT JOIN side s ON s.channel_id = m.channel_id AND s.role_id = m.to_role `+where+`
		ORDER BY urgent DESC, m.id DESC`, args...)
}

// Wipe clears the text and the files of messages, and once a whole thread is
// cleared also its titles. The bare rows stay: without them a message that the
// other side sends once more would come back. A message that has not left yet
// or waits for the user of this computer stays; n counts the cleared ones.
func (c *Core) Wipe(ctx context.Context, ids []string) (n int, err error) {
	var gone []File
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		n, gone, err = c.wipe(ctx, tx, ids)
		return err
	})
	if err != nil {
		return 0, err
	}
	c.removeFiles(gone)
	return n, nil
}

func (c *Core) wipe(ctx context.Context, tx *sql.Tx, ids []string) (n int, gone []File, err error) {
	for _, id := range ids {
		m, err := message(ctx, tx, id)
		if err != nil {
			return 0, nil, err
		}
		stays := m.Wiped || m.Status == Sent || m.Status == Held
		if m.Status == Waiting {
			ch, err := channel(ctx, tx, m.ChannelID)
			if err != nil {
				return 0, nil, err
			}
			_, here := ch.side(m.ToRole) // a peer who decides has a copy
			stays = stays || here
		}
		if stays {
			continue
		}
		n++
		gone = append(gone, m.Files...)
		if _, err := tx.ExecContext(ctx, `UPDATE message SET body = '', wiped = 1 WHERE id = ?`, id); err != nil {
			return 0, nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE attachment SET here = 0 WHERE message_id = ?`, id); err != nil {
			return 0, nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE message SET title = '' WHERE wiped AND thread_id NOT IN (SELECT thread_id FROM message WHERE NOT wiped)`); err != nil {
		return 0, nil, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE attachment SET name = '' WHERE message_id IN (SELECT id FROM message WHERE wiped AND title = '')`)
	return n, gone, err
}

// closedKeeps is how long a closed thread stays. An agent can answer within a
// minute, and the user would never see that somebody wrote.
const closedKeeps = 7 * 24 * time.Hour

// WipeClosedThreads clears every thread in which nothing is open any more and
// nothing happened for a week. It does nothing unless the user switched that on.
// What came for the user themself stays: nothing says that they have read it.
func (c *Core) WipeClosedThreads(ctx context.Context) error {
	if on, err := c.Setting(ctx, SettingAutoDelete); err != nil || on != "1" {
		return err
	}
	ids, err := list(ctx, c.db, scanString, `SELECT id FROM message WHERE NOT wiped AND to_role NOT IN (SELECT id FROM role WHERE device_id <> '')
		AND from_role NOT IN (SELECT id FROM role WHERE device_id <> '')
		AND channel_id NOT IN (SELECT channel_id FROM side WHERE role_id IN (SELECT id FROM role WHERE person)) AND thread_id NOT IN
		(SELECT thread_id FROM message WHERE status NOT IN (?, ?) OR updated_at > ?)`, Done, Rejected, c.now().Add(-closedKeeps).UnixMilli())
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = c.Wipe(ctx, ids)
	return err
}

func (c *Core) removeFiles(files []File) {
	for _, f := range files {
		os.Remove(c.filePath(f.ID)) // a file that is gone already is fine
		os.RemoveAll(filepath.Join(c.dir, "named", f.ID))
	}
}
