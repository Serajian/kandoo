package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// FromCard is the kind of the word that the card at the other end of a channel
// changed. Kandoo writes it; it is not in Kinds, because nobody can send it.
const FromCard Kind = "card"

// far is the role at the other end of a channel with its card. ok is false when
// roleID is not on the channel.
func far(ctx context.Context, q querier, ch Channel, roleID string) (id, card string, ok bool, err error) {
	for _, s := range ch.Sides {
		if s.RoleID == roleID {
			ok = true
		} else {
			id = s.RoleID
		}
	}
	if !ok {
		return "", "", false, nil
	}
	if ch.PeerID != "" {
		return ch.Remote.RoleID, ch.Remote.Card, true, nil
	}
	r, err := role(ctx, q, id)
	return id, r.Card, true, err
}

// ReadCard gives a session the card at the other end of a channel. unread says
// that the session had not read it before in this form. A role without a card
// leaves nothing to read.
func (c *Core) ReadCard(ctx context.Context, channelID, roleID, session string) (card string, unread bool, err error) {
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		ch, err := channel(ctx, tx, channelID)
		if err != nil {
			return err
		}
		card, unread, err = readCard(ctx, tx, ch, roleID, session)
		return err
	})
	return card, unread, err
}

// shortcut: agents without hooks have no session, so all of them together read a
// card once. Give them sessions when such an agent writes without having read.
func readCard(ctx context.Context, tx *sql.Tx, ch Channel, roleID, session string) (card string, unread bool, err error) {
	_, card, ok, err := far(ctx, tx, ch, roleID)
	if err != nil || !ok || !ch.Open {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_news WHERE channel_id = ? AND role_id = ?`, ch.ID, roleID); err != nil || card == "" {
		return card, false, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO card_read (role_id, session, channel_id, card) VALUES (?, ?, ?, ?)
		ON CONFLICT (role_id, session, channel_id) DO UPDATE SET card = excluded.card WHERE card <> excluded.card`, roleID, session, ch.ID, card)
	if err != nil {
		return "", false, err
	}
	n, err := res.RowsAffected()
	return card, n > 0, err
}

// ForgetCards is for a session that lost what it had read.
func (c *Core) ForgetCards(ctx context.Context, session string) error {
	_, err := c.db.ExecContext(ctx, `DELETE FROM card_read WHERE session = ?`, session)
	return err
}

// tellRoles leaves word for the roles of this computer that have a channel with
// roleID. Those of a peer learn it from their own Kandoo.
func (c *Core) tellRoles(ctx context.Context, tx *sql.Tx, roleID string) error {
	all, err := channels(ctx, tx, `WHERE c.status = 'open' AND c.peer_id IS NULL AND c.id IN (SELECT channel_id FROM side WHERE role_id = ?)`, roleID)
	if err != nil {
		return err
	}
	for _, ch := range all {
		for _, s := range ch.Sides {
			if s.RoleID == roleID {
				continue
			}
			if err := c.cardNews(ctx, tx, ch.ID, s.RoleID); err != nil {
				return err
			}
		}
	}
	return nil
}

// cardNews keeps one word for each channel, however often the card changes.
func (c *Core) cardNews(ctx context.Context, tx *sql.Tx, channelID, roleID string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO card_news (id, channel_id, role_id, created_at) SELECT ?, ?, id, ? FROM role WHERE id = ? AND device_id = '' AND NOT removed
		ON CONFLICT (channel_id, role_id) DO UPDATE SET id = excluded.id, session = NULL, created_at = excluded.created_at`,
		newID(), channelID, c.now().UnixMilli(), roleID)
	return err
}

// news lists the changed cards that no session of the role was told about, in
// the form of messages.
func news(ctx context.Context, q querier, roleID string) ([]Message, error) {
	all, err := list(ctx, q, func(scan func(...any) error) (Message, error) {
		m := Message{ToRole: roleID, Kind: FromCard, Status: Approved}
		var at int64
		err := scan(&m.ID, &m.ChannelID, &at)
		m.CreatedAt = time.UnixMilli(at)
		return m, err
	}, `SELECT n.id, n.channel_id, n.created_at FROM card_news n JOIN channel c ON c.id = n.channel_id
		WHERE n.role_id = ? AND n.session IS NULL AND c.status = 'open'`, roleID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		ch, err := channel(ctx, q, all[i].ChannelID)
		if err != nil {
			return nil, err
		}
		if all[i].FromRole, _, _, err = far(ctx, q, ch, roleID); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// unclaimNews puts the word about a card back, and says whether id is one.
func unclaimNews(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE session SET busy = 0, from_message = 0 WHERE id = (SELECT session FROM card_news WHERE id = ?)`, id); err != nil {
		return false, err
	}
	err := mustAffect(tx.ExecContext(ctx, `UPDATE card_news SET session = NULL WHERE id = ? AND session IS NOT NULL`, id))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("put back: %w", err)
	}
	return true, nil
}
