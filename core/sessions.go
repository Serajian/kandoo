package core

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// Session is one open Claude Code or Codex window on a role's folder.
type Session struct {
	ID         string
	RoleID     string
	Agent      Agent
	Home       string // the config folder it runs with, "" for the usual one
	Name       string // what the user called it, "" when they did not
	Topic      string // what it works on, for the user to read
	PID        int    // the agent's process, 0 when unknown
	Busy       bool
	LastActive time.Time
}

// StartSession records a session that opened. One that is known already keeps
// its state.
func (c *Core) StartSession(ctx context.Context, s Session) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO session (id, role_id, agent, home, name, pid, last_active) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`,
			s.ID, s.RoleID, s.Agent, s.Home, s.Name, s.PID, c.now().UnixMilli())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			// Not every sign of life knows the process and the name.
			_, err := tx.ExecContext(ctx, `UPDATE session SET pid = CASE ?1 WHEN 0 THEN pid ELSE ?1 END, name = CASE ?2 WHEN '' THEN name ELSE ?2 END, last_active = ?3 WHERE id = ?4`,
				s.PID, s.Name, c.now().UnixMilli(), s.ID)
			return err
		}
		// After /clear the same window goes on as another session.
		if _, err := tx.ExecContext(ctx, `UPDATE role SET default_session = ?1 WHERE id = ?2 AND default_session <> '' AND default_pid = ?3 AND ?3 > 0
				AND default_session NOT IN (SELECT id FROM session)`, s.ID, s.RoleID, s.PID); err != nil {
			return err
		}
		return c.record(ctx, tx, AgentTopic, "session.started", s.RoleID, string(s.Agent))
	})
}

// SessionBusy notes that the user gave a session work.
func (c *Core) SessionBusy(ctx context.Context, id, topic string) error {
	return c.update(ctx, `UPDATE session SET busy = 1, from_message = 0, last_active = ?, topic = CASE ? WHEN '' THEN topic ELSE ? END WHERE id = ?`,
		c.now().UnixMilli(), topic, topic, id)
}

// SessionIdle notes that a session finished its turn. A message that wants no
// reply is done with that.
func (c *Core) SessionIdle(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		s, fromMessage, err := session(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE session SET busy = 0, from_message = 0, last_active = ? WHERE id = ?`, c.now().UnixMilli(), id); err != nil {
			return err
		}
		ended, err := messages(ctx, tx, `WHERE m.to_session = ? AND m.status = ? AND m.kind NOT IN (?, ?)`, id, Delivered, Question, Task)
		if err != nil {
			return err
		}
		for _, m := range ended {
			ch, err := channel(ctx, tx, m.ChannelID)
			if err != nil {
				return err
			}
			m.Status = Done
			if err := c.saveStatus(ctx, tx, ch, m); err != nil {
				return err
			}
		}
		if !s.Busy {
			return nil
		}
		if !fromMessage {
			return c.record(ctx, tx, AgentTopic, "session.done", s.RoleID, s.Topic)
		}
		// The end of a task and a question about it are told with the task. One that is left open has nothing else to tell of it.
		left, err := workOf(ctx, tx, id, "")
		if err != nil || left == nil {
			return err
		}
		return c.record(ctx, tx, AgentTopic, "session.done", s.RoleID, left.Title)
	})
}

func (c *Core) EndSession(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		s, _, err := session(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE role SET default_pid = ? WHERE default_session = ?`, s.PID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM session WHERE id = ?`, id); err != nil {
			return err
		}
		if err := c.leaveJobs(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM card_read WHERE session <> '' AND session NOT IN (SELECT id FROM session)`); err != nil {
			return err
		}
		return c.record(ctx, tx, AgentTopic, "session.ended", s.RoleID, string(s.Agent))
	})
}

const sessionColumns = `id, role_id, agent, home, name, topic, pid, busy, last_active, from_message`

type sessionRow struct {
	Session
	fromMessage bool
}

func scanSession(scan func(...any) error) (sessionRow, error) {
	var s sessionRow
	var at int64
	err := scan(&s.ID, &s.RoleID, &s.Agent, &s.Home, &s.Name, &s.Topic, &s.PID, &s.Busy, &at, &s.fromMessage)
	s.LastActive = time.UnixMilli(at)
	return s, err
}

func session(ctx context.Context, q querier, id string) (s Session, fromMessage bool, err error) {
	all, err := list(ctx, q, scanSession, `SELECT `+sessionColumns+` FROM session WHERE id = ?`, id)
	row, err := one(all, err, "session")
	return row.Session, row.fromMessage, err
}

func (c *Core) Session(ctx context.Context, id string) (Session, error) {
	s, _, err := session(ctx, c.db, id)
	return s, err
}

// Sessions lists the open sessions of all devices, the last active one first.
func (c *Core) Sessions(ctx context.Context) ([]Session, error) { return sessions(ctx, c.db, ``) }

// RoleSessions is Sessions for one role.
func (c *Core) RoleSessions(ctx context.Context, roleID string) ([]Session, error) {
	return sessions(ctx, c.db, `WHERE role_id = ?`, roleID)
}

func sessions(ctx context.Context, q querier, where string, args ...any) ([]Session, error) {
	rows, err := list(ctx, q, scanSession, `SELECT `+sessionColumns+` FROM session `+where+` ORDER BY last_active DESC, id DESC`, args...)
	out := make([]Session, len(rows))
	for i, r := range rows {
		out[i] = r.Session
	}
	return out, err
}

// pickSession decides which session a message belongs to: the one that asked,
// when the message answers it, or else the one the user chose for the role, or
// else the last active one. It returns "" when no session is open, and the
// message stays in the mailbox. No model is asked.
func pickSession(asked, chosen string, open []Session) string {
	for _, id := range []string{asked, chosen} {
		if id != "" && slices.ContainsFunc(open, func(s Session) bool { return s.ID == id }) {
			return id
		}
	}
	if len(open) == 0 {
		return ""
	}
	return open[0].ID
}

// Claim hands a session its next message and marks it delivered. Kinds narrow
// it down. It returns ErrNotFound when nothing is meant for this session now.
func (c *Core) Claim(ctx context.Context, sessionID string, kinds ...Kind) (Message, error) {
	s, err := c.Session(ctx, sessionID)
	if err != nil {
		return Message{}, err
	}
	return c.claim(ctx, s.RoleID, sessionID, kinds)
}

// ClaimAlone hands over the next message of a role that has no known session,
// for an agent whose hooks do not run.
func (c *Core) ClaimAlone(ctx context.Context, roleID string) (Message, error) {
	return c.claim(ctx, roleID, "", nil)
}

func (c *Core) claim(ctx context.Context, roleID, sessionID string, kinds []Kind) (Message, error) {
	var got Message
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		open, err := sessions(ctx, tx, `WHERE role_id = ?`, roleID)
		if err != nil {
			return err
		}
		ready, err := c.ready(ctx, tx, roleID)
		if err != nil {
			return err
		}
		r, err := role(ctx, tx, roleID)
		if err != nil {
			return err
		}
		for _, m := range ready {
			if len(kinds) > 0 && !slices.Contains(kinds, m.Kind) {
				continue
			}
			if m.Job != nil {
				if mine, err := boardFor(ctx, tx, m, sessionID, r.DefaultSession, open); err != nil {
					return err
				} else if !mine {
					continue
				}
			} else if asked, err := askedBy(ctx, tx, m, roleID); err != nil {
				return err
			} else if pickSession(asked, r.DefaultSession, open) != sessionID {
				continue
			}
			m.Status, m.ToSession = Delivered, sessionID
			switch m.Kind {
			case FromBoard, FromNote:
				err = c.claimBoard(ctx, tx, &m, sessionID)
			case FromCheck:
				err = claimCheck(ctx, tx, *m.Job, sessionID)
			case FromChat:
				_, err = tx.ExecContext(ctx, `UPDATE handover SET taken = 1, session = ? WHERE id = ?`, sessionID, m.ID)
			case FromCard:
				_, err = tx.ExecContext(ctx, `UPDATE card_news SET session = ? WHERE id = ?`, sessionID, m.ID)
			default:
				var ch Channel
				if ch, err = channel(ctx, tx, m.ChannelID); err != nil {
					return err
				}
				if m.Kind == Question || m.Kind == Task { // they want a reply, and that needs the card
					card, unread, err := readCard(ctx, tx, ch, roleID, sessionID)
					if err != nil {
						return err
					}
					if unread {
						m.Card = card
					}
				}
				err = c.saveStatus(ctx, tx, ch, m)
			}
			if err != nil {
				return err
			}
			if m.Kind == Result {
				if j, ok, err := c.anyJobOf(ctx, tx, m.ReplyTo); err != nil {
					return err
				} else if ok && j.State == JobReview && !j.ForUser {
					m.Job = &j
				}
			}
			got = m
			// A note into a turn that runs does not make it one of a message, and a chat is handed over by the user.
			_, err = tx.ExecContext(ctx, `UPDATE session SET busy = 1, from_message = CASE busy WHEN 1 THEN from_message ELSE ?1 END, topic = CASE busy + ?1 WHEN 0 THEN '' ELSE topic END WHERE id = ?2`, m.Kind != FromChat, sessionID)
			return err
		}
		return fmt.Errorf("message for this session: %w", ErrNotFound)
	})
	return got, err
}

// ready lists what may go to an agent of the role now: urgent first, then the
// oldest, then the next job in line and changed cards, without what the user
// holds back. Jobs the user started keep the order of the board among themselves.
func (c *Core) ready(ctx context.Context, q querier, roleID string) ([]Message, error) {
	all, err := messages(ctx, q, `WHERE m.to_role = ? AND m.status = ? AND NOT m.wiped AND m.id NOT IN (SELECT message_id FROM job)`, roleID, Approved)
	if err != nil {
		return nil, err
	}
	fromChat, err := handovers(ctx, q, roleID)
	if err != nil {
		return nil, err
	}
	cards, err := news(ctx, q, roleID)
	if err != nil {
		return nil, err
	}
	r, err := role(ctx, q, roleID)
	if err != nil {
		return nil, err
	}
	board, err := c.boardWork(ctx, q, r)
	if all = slices.Concat(all, fromChat, cards, board); err != nil || len(all) == 0 {
		return nil, err
	}
	held, err := c.snoozes(ctx, q)
	if err != nil {
		return nil, err
	}
	me, err := list(ctx, q, scanString, `SELECT id FROM role WHERE project_id = ? AND person AND device_id = ''`, r.ProjectID)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(m Message) bool {
		if m.Job != nil && !m.InLine && m.Kind != FromCheck || slices.Contains(me, m.FromRole) { // the user has just asked for it
			return false
		}
		return !held[SnoozeAll].IsZero() || !held[SnoozeProject(r.ProjectID)].IsZero() || !held[SnoozeChannel(m.ChannelID)].IsZero()
	})
	slices.SortFunc(all, func(a, b Message) int {
		if x, y := a.Kind == FromCard, b.Kind == FromCard; x != y { // a question may bring that card with it
			if x {
				return 1
			}
			return -1
		}
		if a.InLine != b.InLine { // others wait for an answer, the line does not
			if a.InLine {
				return 1
			}
			return -1
		}
		if x, y := a.Job != nil && a.Job.goesOn(), b.Job != nil && b.Job.goesOn(); x != y { // first the answer it waited for
			if x {
				return 1
			}
			return -1
		}
		if a.Urgent != b.Urgent {
			if a.Urgent {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	started := func(m Message) bool { return m.Kind == FromBoard && !m.InLine && !m.Job.goesOn() }
	board = slices.DeleteFunc(board, func(m Message) bool { return !started(m) })
	for i, m := range all {
		if started(m) {
			all[i], board = board[0], board[1:]
		}
	}
	return all, nil
}

// Ready counts what waits for a session of a role. A changed card and a result
// that nobody checks are no reason to open one, and a note is for a session that is open.
func (c *Core) Ready(ctx context.Context, roleID string) (int, error) {
	all, err := c.ready(ctx, c.db, roleID)
	all = slices.DeleteFunc(all, func(m Message) bool { return m.Kind == FromCard || m.Kind == FromNote || m.Kind == FromCheck })
	return len(all), err
}

// askedBy finds the session that has been in this thread: the one that sent
// what is answered, or the one that got the message before.
func askedBy(ctx context.Context, q querier, m Message, roleID string) (string, error) {
	if m.ReplyTo == "" {
		return "", nil
	}
	all, err := messages(ctx, q, `WHERE m.id = ?`, m.ReplyTo)
	if err != nil || len(all) == 0 {
		return "", err
	}
	if all[0].FromRole == roleID {
		return all[0].FromSession, nil
	}
	return all[0].ToSession, nil
}

// Unclaim puts a message back that could not be handed over after all.
func (c *Core) Unclaim(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		for _, other := range []func(context.Context, *sql.Tx, string) (bool, error){unclaimChat, unclaimNews, unclaimCheck, c.unclaimBoard} {
			if done, err := other(ctx, tx, id); err != nil || done {
				return err
			}
		}
		m, err := message(ctx, tx, id)
		if err != nil {
			return err
		}
		if m.Status != Delivered {
			return ErrWrongStatus
		}
		ch, err := channel(ctx, tx, m.ChannelID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE session SET busy = 0, from_message = 0 WHERE id = ?`, m.ToSession); err != nil {
			return err
		}
		// The card went with the message, so it did not arrive either.
		if _, err := tx.ExecContext(ctx, `DELETE FROM card_read WHERE channel_id = ? AND role_id = ? AND session = ?`, m.ChannelID, m.ToRole, m.ToSession); err != nil {
			return err
		}
		m.Status, m.ToSession = Approved, ""
		return c.saveStatus(ctx, tx, ch, m)
	})
}
