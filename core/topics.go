package core

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const topicName = 100 // characters

// ChatTopic is a stretch of a chat with a name. Both people see it. It ends where one
// of them ended it, or where the next one starts, so two never overlap.
type ChatTopic struct {
	ID        string
	Name      string
	ChannelID string // what it is about, "" for nothing in particular
	Open      bool   // what comes next belongs to it
	First     string // its first message, "" as long as there is none
	Last      string
	Count     int
}

type NewChatTopic struct {
	PeerID    string
	Name      string
	ChannelID string
	From      string // the message it starts with, "" for the next one
}

// spot is a place in a chat: right behind a message, or at the start. The time is
// for an end that does not have the message, because it was cleared or never came.
type spot struct {
	ID string `json:"id,omitempty"`
	At int64  `json:"at,omitempty"`
}

func behind(m Chat) spot { return spot{ID: m.ID, At: m.CreatedAt.UnixMilli()} }

// in is how many of the messages lie before the spot.
func (s spot) in(all []Chat) int {
	if i := slices.IndexFunc(all, func(m Chat) bool { return m.ID == s.ID }); i >= 0 {
		return i + 1
	}
	i := slices.IndexFunc(all, func(m Chat) bool { return m.CreatedAt.UnixMilli() > s.At })
	if i < 0 {
		return len(all)
	}
	return i
}

type wireTopic struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	ChannelID string `json:"channel,omitempty"`
	After     spot   `json:"after,omitzero"`
	Until     spot   `json:"until,omitzero"` // set when it ended
	CreatedAt int64  `json:"at,omitempty"`
	Gone      bool   `json:"gone,omitempty"`
}

// topics finds the topics of a chat in its messages, in their order.
func topics(ctx context.Context, q querier, peerID string) ([]ChatTopic, []Chat, error) {
	// A call has another id at the other end, so it is no place for a mark.
	all, err := chats(ctx, q, `WHERE c.peer_id = ? AND c.call = ''`, peerID)
	if err != nil {
		return nil, nil, err
	}
	marks, err := list(ctx, q, func(scan func(...any) error) (w wireTopic, err error) {
		return w, scan(&w.ID, &w.Name, &w.ChannelID, &w.After.ID, &w.After.At, &w.Until.ID, &w.Until.At)
	}, `SELECT id, name, channel_id, after_id, after_at, until_id, until_at FROM topic WHERE peer_id = ? ORDER BY created_at, id`, peerID)
	if err != nil {
		return nil, nil, err
	}
	slices.SortStableFunc(marks, func(a, b wireTopic) int { return cmp.Compare(a.After.in(all), b.After.in(all)) })
	var out []ChatTopic
	for i, w := range marks {
		t := ChatTopic{ID: w.ID, Name: w.Name, ChannelID: w.ChannelID, Open: w.Until.ID == "" && i == len(marks)-1}
		from, to := w.After.in(all), len(all)
		if w.Until.ID != "" {
			to = w.Until.in(all)
		}
		if i+1 < len(marks) {
			to = min(to, marks[i+1].After.in(all))
		}
		if to > from {
			t.First, t.Last, t.Count = all[from].ID, all[to-1].ID, to-from
		} else if !t.Open {
			continue // ended before anybody wrote, or cleared
		}
		out = append(out, t)
	}
	return out, all, nil
}

// Topics lists the topics of the conversation with a peer, the oldest first.
func (c *Core) Topics(ctx context.Context, peerID string) ([]ChatTopic, error) {
	out, _, err := topics(ctx, c.db, peerID)
	return out, err
}

// StartTopic begins a topic. One that is still open ends there.
func (c *Core) StartTopic(ctx context.Context, n NewChatTopic) error {
	w := wireTopic{ID: newID(), Name: strings.TrimSpace(n.Name), ChannelID: n.ChannelID, CreatedAt: c.now().UnixMilli()}
	if w.Name == "" || utf8.RuneCountInString(w.Name) > topicName {
		return fmt.Errorf("name of a topic: %w", ErrInvalid)
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if lines, err := chatLines(ctx, tx, n.PeerID); err != nil {
			return err
		} else if len(lines) == 0 {
			return ErrClosed
		}
		if n.ChannelID != "" {
			all, err := channels(ctx, tx, `WHERE c.id = ? AND c.peer_id = ?`, n.ChannelID, n.PeerID)
			if err != nil {
				return err
			}
			if len(all) == 0 {
				return fmt.Errorf("channel: %w", ErrNotFound)
			}
		}
		all, err := chats(ctx, tx, `WHERE c.peer_id = ? AND c.call = ''`, n.PeerID)
		if err != nil {
			return err
		}
		i := len(all)
		if n.From != "" {
			if i = slices.IndexFunc(all, func(m Chat) bool { return m.ID == n.From }); i < 0 {
				return fmt.Errorf("chat message: %w", ErrNotFound)
			}
		}
		if i > 0 {
			w.After = behind(all[i-1])
		}
		if err := insertTopic(ctx, tx, n.PeerID, w); err != nil {
			return err
		}
		return c.tellTopic(ctx, tx, n.PeerID, w)
	})
}

// EndTopic ends a topic behind one of its messages, or behind the last one when
// at is "". A topic without a message goes away.
func (c *Core) EndTopic(ctx context.Context, id, at string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		peerID, t, in, err := topic(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(in) == 0 {
			return c.dropTopic(ctx, tx, peerID, id)
		}
		if at == "" {
			at = t.Last
		}
		i := slices.IndexFunc(in, func(m Chat) bool { return m.ID == at })
		if i < 0 {
			return fmt.Errorf("message of the topic: %w", ErrNotFound)
		}
		w := wireTopic{ID: id, Until: behind(in[i])}
		if err := endTopic(ctx, tx, peerID, w); err != nil {
			return err
		}
		return c.tellTopic(ctx, tx, peerID, w)
	})
}

// DropTopic takes a topic away at both ends. Its messages stay.
func (c *Core) DropTopic(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		peerID, _, _, err := topic(ctx, tx, id)
		if err != nil {
			return err
		}
		return c.dropTopic(ctx, tx, peerID, id)
	})
}

func (c *Core) dropTopic(ctx context.Context, tx *sql.Tx, peerID, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM topic WHERE id = ?`, id); err != nil {
		return err
	}
	return c.tellTopic(ctx, tx, peerID, wireTopic{ID: id, Gone: true})
}

// topic finds one topic with its messages.
func topic(ctx context.Context, q querier, id string) (peerID string, t ChatTopic, in []Chat, err error) {
	peers, err := list(ctx, q, scanString, `SELECT peer_id FROM topic WHERE id = ?`, id)
	if peerID, err = one(peers, err, "topic"); err != nil {
		return "", t, nil, err
	}
	ts, all, err := topics(ctx, q, peerID)
	if err != nil {
		return "", t, nil, err
	}
	i := slices.IndexFunc(ts, func(t ChatTopic) bool { return t.ID == id })
	if i < 0 {
		return peerID, t, nil, nil
	}
	t = ts[i]
	if from := slices.IndexFunc(all, func(m Chat) bool { return m.ID == t.First }); from >= 0 {
		in = all[from : from+t.Count]
	}
	return peerID, t, in, nil
}

func insertTopic(ctx context.Context, tx *sql.Tx, peerID string, w wireTopic) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO topic (id, peer_id, name, channel_id, after_id, after_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`, w.ID, peerID, w.Name, w.ChannelID, w.After.ID, w.After.At, w.CreatedAt)
	return err
}

// endTopic lets the earlier end win, so that both people see the same one also
// when they end a topic at the same time.
func endTopic(ctx context.Context, tx *sql.Tx, peerID string, w wireTopic) error {
	_, err := tx.ExecContext(ctx, `UPDATE topic SET until_id = ?1, until_at = ?2 WHERE id = ?3 AND peer_id = ?4
		AND (until_id = '' OR (until_at, until_id) > (?2, ?1))`, w.Until.ID, w.Until.At, w.ID, peerID)
	return err
}

func (c *Core) tellTopic(ctx context.Context, tx *sql.Tx, peerID string, w wireTopic) error {
	lines, err := chatLines(ctx, tx, peerID)
	if err != nil {
		return err
	}
	for _, ch := range lines {
		if err := c.enqueueChat(ctx, tx, ch, chatTopic, w, "", ""); err != nil {
			return err
		}
	}
	return nil
}

func (c *Core) receiveTopic(ctx context.Context, tx *sql.Tx, ch Channel, w wireTopic) error {
	for _, id := range []string{w.ID, cmp.Or(w.After.ID, w.ID), cmp.Or(w.Until.ID, w.ID)} {
		if !validID(id) {
			return fmt.Errorf("topic id: %w", ErrInvalid)
		}
	}
	var blocked bool
	if err := tx.QueryRowContext(ctx, `SELECT blocked FROM peer WHERE id = ?`, ch.PeerID).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return fmt.Errorf("topic: %w", ErrNotAllowed)
	}
	switch {
	case w.Gone:
		_, err := tx.ExecContext(ctx, `DELETE FROM topic WHERE id = ? AND peer_id = ?`, w.ID, ch.PeerID)
		return err
	case w.Until.ID != "":
		return endTopic(ctx, tx, ch.PeerID, w)
	}
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" || utf8.RuneCountInString(w.Name) > topicName {
		return fmt.Errorf("name of a topic: %w", ErrInvalid)
	}
	all, err := channels(ctx, tx, `WHERE c.id = ? AND c.peer_id = ?`, w.ChannelID, ch.PeerID)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		w.ChannelID = ""
	}
	return insertTopic(ctx, tx, ch.PeerID, w)
}

// clearTopics forgets the topics that have lost all their messages.
func clearTopics(ctx context.Context, tx *sql.Tx) error {
	peers, err := list(ctx, tx, scanString, `SELECT DISTINCT peer_id FROM topic`)
	if err != nil {
		return err
	}
	for _, id := range peers {
		ts, _, err := topics(ctx, tx, id)
		if err != nil {
			return err
		}
		keep := []string{}
		for _, t := range ts {
			if t.Count > 0 {
				keep = append(keep, t.ID)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM topic WHERE peer_id = ? AND id NOT IN (SELECT value FROM json_each(?))`, id, toJSON(keep)); err != nil {
			return err
		}
	}
	return nil
}

// HandOverTopic gives the messages of a topic to the agent of a role.
func (c *Core) HandOverTopic(ctx context.Context, roleID, note, topicID string) error {
	return c.handOver(ctx, roleID, Handover{Note: note}, func(q querier, h *Handover) ([]Chat, error) {
		_, t, in, err := topic(ctx, q, topicID)
		h.Topic = t.Name
		return in, err
	})
}
