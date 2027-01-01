package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Store is an S3 space of the user. Peers leave messages there while this
// computer is off.
type Store struct {
	ID       string
	Kind     string // r2, s3, b2, minio or garage
	Name     string
	Endpoint string
	Admin    string // address of the admin API, for Garage
	Bucket   string
	KeyID    string
	Keep     bool // leave things there after they were picked up
	Error    string
}

// Place is where one channel lives in a space of the user.
type Place struct {
	Bucket string `json:"bucket"`
	Prefix string `json:"prefix,omitempty"`
	KeyID  string `json:"key"` // the key the peer writes with
}

// Access is the write access to a space of a peer.
type Access struct {
	Kind     string `json:"kind"`
	Endpoint string `json:"endpoint"`
	Region   string `json:"region"`
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix,omitempty"`
	KeyID    string `json:"key"`
	Secret   string `json:"secret"`
}

func storeSecret(id string) string          { return "store/" + id }
func accessSecret(channelID string) string  { return "access/" + channelID }
func newAccessSecret(channel string) string { return "access-new/" + channel }

// PutStore adds a space, or changes the one with the same id. An empty secret
// keeps the old one.
func (c *Core) PutStore(ctx context.Context, s Store, secret string) (Store, error) {
	if s.Name = strings.TrimSpace(s.Name); s.Name == "" || s.Kind == "" {
		return s, fmt.Errorf("a space needs a name and a kind: %w", ErrInvalid)
	}
	if s.ID == "" {
		s.ID = newID()
	}
	if secret != "" {
		if err := c.secrets.Set(storeSecret(s.ID), secret); err != nil {
			return s, fmt.Errorf("keep the key of the space: %w", err)
		}
	}
	return s, c.update(ctx, `INSERT INTO store (id, kind, name, endpoint, admin, bucket, key_id, keep) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, name = excluded.name, endpoint = excluded.endpoint, admin = excluded.admin,
			bucket = excluded.bucket, key_id = excluded.key_id, keep = excluded.keep`,
		s.ID, s.Kind, s.Name, s.Endpoint, s.Admin, s.Bucket, s.KeyID, s.Keep)
}

func (c *Core) Stores(ctx context.Context) ([]Store, error) { return stores(ctx, c.db, ``) }

// Store returns a space with its secret.
func (c *Core) Store(ctx context.Context, id string) (Store, string, error) {
	all, err := stores(ctx, c.db, `WHERE id = ?`, id)
	s, err := one(all, err, "space")
	if err != nil {
		return s, "", err
	}
	secret, err := c.secrets.Get(storeSecret(id))
	return s, secret, err
}

func stores(ctx context.Context, q querier, where string, args ...any) ([]Store, error) {
	return list(ctx, q, func(scan func(...any) error) (Store, error) {
		var s Store
		return s, scan(&s.ID, &s.Kind, &s.Name, &s.Endpoint, &s.Admin, &s.Bucket, &s.KeyID, &s.Keep, &s.Error)
	}, `SELECT id, kind, name, endpoint, admin, bucket, key_id, keep, error FROM store `+where+` ORDER BY id`, args...)
}

// SetStoreError notes trouble with a space, "" when it is over.
func (c *Core) SetStoreError(ctx context.Context, id, text string) error {
	res, err := c.db.ExecContext(ctx, `UPDATE store SET error = ?1 WHERE id = ?2 AND error <> ?1`, text, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	c.changed()
	return nil
}

// RemoveStore forgets a space that no channel uses any more.
func (c *Core) RemoveStore(ctx context.Context, id string) error {
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		used, err := channels(ctx, tx, `WHERE c.store_id = ?`, id)
		if err != nil {
			return err
		}
		if len(used) > 0 {
			return fmt.Errorf("%d channels still use this space: %w", len(used), ErrConflict)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE message SET store_id = '' WHERE store_id = ?`, id); err != nil {
			return err
		}
		if err := forgetPhotos(ctx, tx, id); err != nil {
			return err
		}
		return mustAffect(tx.ExecContext(ctx, `DELETE FROM store WHERE id = ?`, id))
	})
	if err != nil {
		return err
	}
	return c.forgetSecret(storeSecret(id))
}

func (c *Core) forgetSecret(name string) error {
	if err := c.secrets.Delete(name); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// Place is where a channel lives in the space it uses.
func (c *Core) Place(ctx context.Context, channelID string) (Place, error) {
	var raw string
	var p Place
	err := c.db.QueryRowContext(ctx, `SELECT store_place FROM channel WHERE id = ? AND store_id <> ''`, channelID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return p, fmt.Errorf("space of the channel: %w", ErrNotFound)
	}
	if err != nil {
		return p, err
	}
	return p, fromJSON(raw, &p)
}

// GiveAccess lets the peer of a channel write to a space of the user. Copies
// that lay in the space it used before count as moved with it.
func (c *Core) GiveAccess(ctx context.Context, channelID, storeID string, p Place, a Access) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		ch, err := channel(ctx, tx, channelID)
		if err != nil {
			return err
		}
		if ch.PeerID == "" || !ch.Open {
			return fmt.Errorf("only an open channel with somebody else can use a space: %w", ErrInvalid)
		}
		if ch.StoreID != "" {
			for _, table := range []string{"kept", "message"} {
				if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET store_id = ? WHERE channel_id = ? AND store_id = ?`, storeID, channelID, ch.StoreID); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel SET store_id = ?, store_place = ? WHERE id = ?`, storeID, toJSON(p), channelID); err != nil {
			return err
		}
		if err := c.record(ctx, tx, ChannelTopic, "store.given", ch.Sides[0].RoleID, channelID); err != nil {
			return err
		}
		// Until it is sent the key lies in the database. It can only add sealed
		// objects to this one place.
		return c.enqueue(ctx, tx, ch, newID(), accessGiven, a, "")
	})
}

// DropPlace makes a channel direct again. The peer is not told when another
// place follows at once: it has to see a change then, not a new beginning.
func (c *Core) DropPlace(ctx context.Context, channelID string, tell bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		ch, err := channel(ctx, tx, channelID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel SET store_id = '', store_place = '' WHERE id = ?`, channelID); err != nil {
			return err
		}
		if err := c.record(ctx, tx, ChannelTopic, "store.taken", ch.Sides[0].RoleID, channelID); err != nil || !ch.Open || !tell {
			return err
		}
		return c.enqueue(ctx, tx, ch, newID(), accessGone, struct{}{}, "")
	})
}

// receiveAccess stores the access a peer offers. The first one and a new key
// on the same server are taken at once, another server needs the user's yes.
func (c *Core) receiveAccess(ctx context.Context, tx *sql.Tx, ch Channel, a Access) error {
	if a.Kind == "" || !strings.HasPrefix(a.Endpoint, "http") || a.Bucket == "" || a.KeyID == "" || a.Secret == "" {
		return fmt.Errorf("access to a space: %w", ErrInvalid)
	}
	old, err := c.readAccess(accessSecret(ch.ID))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if ch.AccessKind == "" || old.Endpoint == a.Endpoint {
		return c.useAccess(ctx, tx, ch, a)
	}
	if err := c.secrets.Set(newAccessSecret(ch.ID), toJSON(a)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE channel SET access_new = ? WHERE id = ?`, a.Kind, ch.ID); err != nil {
		return err
	}
	return c.record(ctx, tx, ChannelTopic, "access.asked", ch.Sides[0].RoleID, ch.ID)
}

func (c *Core) useAccess(ctx context.Context, tx *sql.Tx, ch Channel, a Access) error {
	if err := c.secrets.Set(accessSecret(ch.ID), toJSON(a)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE channel SET access_kind = ?, access_new = '' WHERE id = ?`, a.Kind, ch.ID); err != nil {
		return err
	}
	return c.record(ctx, tx, ChannelTopic, "access.used", ch.Sides[0].RoleID, ch.ID)
}

func (c *Core) dropAccess(ctx context.Context, tx *sql.Tx, ch Channel) error {
	if err := errors.Join(c.forgetSecret(accessSecret(ch.ID)), c.forgetSecret(newAccessSecret(ch.ID))); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE channel SET access_kind = '', access_new = '' WHERE id = ?`, ch.ID); err != nil {
		return err
	}
	return c.record(ctx, tx, ChannelTopic, "access.gone", ch.Sides[0].RoleID, ch.ID)
}

// AnswerAccess takes or refuses the changed space of a peer. Without a yes the
// messages go straight to the peer.
func (c *Core) AnswerAccess(ctx context.Context, channelID string, accept bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		ch, err := channel(ctx, tx, channelID)
		if err != nil {
			return err
		}
		if ch.AccessNew == "" {
			return ErrWrongStatus
		}
		if !accept {
			return c.dropAccess(ctx, tx, ch)
		}
		a, err := c.readAccess(newAccessSecret(channelID))
		if err != nil {
			return err
		}
		if err := c.forgetSecret(newAccessSecret(channelID)); err != nil {
			return err
		}
		return c.useAccess(ctx, tx, ch, a)
	})
}

// Access returns how to write to the space of a peer. There is none while a
// change waits for the user.
func (c *Core) Access(ctx context.Context, channelID string) (Access, error) {
	ch, err := c.Channel(ctx, channelID)
	if err != nil {
		return Access{}, err
	}
	if ch.AccessKind == "" || ch.AccessNew != "" {
		return Access{}, fmt.Errorf("space of the peer: %w", ErrNotFound)
	}
	return c.readAccess(accessSecret(channelID))
}

func (c *Core) readAccess(name string) (a Access, err error) {
	raw, err := c.secrets.Get(name)
	if err != nil {
		return a, err
	}
	return a, json.Unmarshal([]byte(raw), &a)
}

// Kept is an object that stays in a space after it was picked up. A message
// and each file of it is one object with the same id.
type Kept struct {
	StoreID, ID, ChannelID string
	Size                   int64
}

func (c *Core) Keep(ctx context.Context, k Kept) error {
	_, err := c.db.ExecContext(ctx, `INSERT INTO kept (store_id, id, channel_id, size) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, k.StoreID, k.ID, k.ChannelID, k.Size)
	return err
}

func (c *Core) Kept(ctx context.Context) ([]Kept, error) {
	return list(ctx, c.db, func(scan func(...any) error) (Kept, error) {
		var k Kept
		return k, scan(&k.StoreID, &k.ID, &k.ChannelID, &k.Size)
	}, `SELECT store_id, id, channel_id, size FROM kept`)
}

// Unkeep forgets an object that was deleted from its space.
func (c *Core) Unkeep(ctx context.Context, storeID, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM kept WHERE store_id = ? AND id = ?`, storeID, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE message SET store_id = '' WHERE id = ?`, id)
		return err
	})
}
