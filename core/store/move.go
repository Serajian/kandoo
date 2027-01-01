package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/minio/minio-go/v7"
)

var errMoving = errors.New("a move between spaces is still running")

// Move takes all that is in one own space to another one: the channels with
// what waits for them, the copies that were kept, and the pictures. Nothing is
// deleted before it lies on this computer or in the new space, and what was
// moved stays moved, so after an error the next try goes on with the rest.
// With remove the old space is forgotten once it is empty.
func (m *Manager) Move(ctx context.Context, from, to string, remove bool) error {
	if from == to {
		return fmt.Errorf("a space cannot move to itself: %w", core.ErrInvalid)
	}
	if !m.moving.TryLock() {
		return errMoving
	}
	defer m.moving.Unlock()
	if err := m.Pull(ctx, from); err != nil { // this also gives up the places of closed channels
		return err
	}
	if err := m.movePictures(ctx, from, to); err != nil {
		return err
	}
	chs, err := m.channels(ctx, from)
	if err != nil {
		return err
	}
	for _, ch := range chs {
		if err := m.Use(ctx, to, ch.ID); err != nil {
			return err
		}
	}
	if !remove {
		return nil
	}
	// Somebody may have added a picture meanwhile. RemoveStore looks after channels.
	if photos, err := m.core.Photos(ctx, from); err != nil || len(photos) > 0 {
		return errors.Join(err, fmt.Errorf("%d new pictures came into the old space", len(photos)))
	}
	return m.core.RemoveStore(ctx, from)
}

func (m *Manager) movePictures(ctx context.Context, from, to string) error {
	photos, err := m.core.Photos(ctx, from)
	if err != nil || len(photos) == 0 {
		return err
	}
	a, old, err := m.album(ctx, from)
	if err != nil {
		return err
	}
	b, bucket, err := m.album(ctx, to)
	if err != nil {
		return err
	}
	for _, at := range photos {
		_, was, _ := strings.Cut(at, "/")
		id := strings.ToLower(rand.Text()) // a new name: both spaces may be the same place
		next := to + "/" + id
		switch err := carryObject(ctx, a, old, key(pictures, was), b, bucket, key(pictures, id)); {
		case lost(err):
			next = "" // the small picture stays
		case err != nil:
			return err
		}
		if err := m.core.MovePhoto(ctx, at, next); err != nil {
			return err
		}
		if err := a.RemoveObject(ctx, old, key(pictures, was), minio.RemoveObjectOptions{}); err != nil {
			m.log.WarnContext(ctx, "delete a picture that was moved", "error", err)
		}
	}
	return nil
}

// shift moves one channel from the space it uses to another one.
func (m *Manager) shift(ctx context.Context, ch core.Channel, to string) (err error) {
	s, p, err := m.open(ctx, ch.StoreID)
	if err != nil {
		return err
	}
	a, err := p.owner(ctx)
	if err != nil {
		return err
	}
	old, err := m.core.Place(ctx, ch.ID)
	if err != nil {
		return err
	}
	_, q, err := m.open(ctx, to)
	if err != nil {
		return err
	}
	b, err := q.owner(ctx)
	if err != nil {
		return err
	}
	place, access, err := q.grant(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			ctx := context.WithoutCancel(ctx)
			err = errors.Join(err, wipe(ctx, b, place), q.revoke(ctx, place))
		}
	}()
	if err := tryPlace(ctx, q, access); err != nil {
		return err
	}
	copied := map[string]bool{}
	carry := func() error {
		kept, err := m.core.Kept(ctx)
		if err != nil {
			return err
		}
		for _, k := range kept {
			if k.StoreID != s.ID || k.ChannelID != ch.ID || copied[k.ID] {
				continue
			}
			switch err := carryObject(ctx, a, old.Bucket, key(old.Prefix, k.ID), b, place.Bucket, key(place.Prefix, k.ID)); {
			case lost(err): // somebody deleted it there by hand
				if err := m.core.Unkeep(ctx, s.ID, k.ID); err != nil {
					return err
				}
			case err != nil:
				return err
			}
			copied[k.ID] = true
		}
		return nil
	}
	// The long part, while messages go on coming in the old way.
	if err := carry(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if now, err := m.core.Place(ctx, ch.ID); err != nil || now != old {
		return errors.Join(err, errors.New("the channel was changed meanwhile"))
	}
	if err := m.drain(ctx, p, a, s, ch); err != nil {
		return err
	}
	if err := carry(); err != nil {
		return err
	}
	if err := m.core.GiveAccess(ctx, ch.ID, to, place, access); err != nil {
		return err
	}
	// The channel has moved. What is left in the old place harms nobody.
	if err := m.abandon(ctx, p, a, s, ch, old, copied); err != nil {
		m.log.WarnContext(ctx, "clean up the old place of a channel", "channel", ch.ID, "error", err)
	}
	return nil
}

// drain takes the rest out of the place of a channel and closes it for the
// peer. Their key goes before the last look: they never send again what they
// could write.
//
// shortcut: an upload in one piece (up to 16 MB) that began before that and
// takes longer than settle is missed, wait for it when a service can tell.
func (m *Manager) drain(ctx context.Context, p provider, c *minio.Client, s core.Store, ch core.Channel) error {
	if err := m.pull(ctx, c, s, ch); err != nil {
		return err
	}
	place, err := m.core.Place(ctx, ch.ID)
	if err != nil {
		return err
	}
	if err := p.shut(ctx, place); err != nil {
		return err
	}
	select { // some services need a moment until all their servers know it
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(m.settle):
	}
	return m.pull(ctx, c, s, ch)
}

// abandon deletes the old place of a channel that has moved. What is not among
// the copied came in at the last moment and is read first.
func (m *Manager) abandon(ctx context.Context, p provider, c *minio.Client, s core.Store, ch core.Channel, place core.Place, copied map[string]bool) error {
	s.Keep = false // it leaves this space now
	for o := range c.ListObjects(ctx, place.Bucket, minio.ListObjectsOptions{Prefix: key(place.Prefix, ""), Recursive: true}) {
		if o.Err != nil {
			return o.Err
		}
		if !copied[strings.TrimPrefix(o.Key, key(place.Prefix, ""))] {
			if _, err := m.pick(ctx, c, s, ch, place.Bucket, o.Key); err != nil {
				return err
			}
		}
		if err := c.RemoveObject(ctx, place.Bucket, o.Key, minio.RemoveObjectOptions{}); err != nil {
			return err
		}
	}
	return p.revoke(ctx, place)
}

// wipe deletes all objects of a place.
func wipe(ctx context.Context, c *minio.Client, place core.Place) error {
	for o := range c.ListObjects(ctx, place.Bucket, minio.ListObjectsOptions{Prefix: key(place.Prefix, ""), Recursive: true}) {
		if o.Err != nil {
			return o.Err
		}
		if err := c.RemoveObject(ctx, place.Bucket, o.Key, minio.RemoveObjectOptions{}); err != nil {
			return err
		}
	}
	return nil
}

// carryObject copies an object from one server to another, sealed as it is.
func carryObject(ctx context.Context, from *minio.Client, bucket, name string, to *minio.Client, toBucket, toName string) error {
	obj, err := from.GetObject(ctx, bucket, name, minio.GetObjectOptions{})
	if err != nil {
		return err
	}
	defer obj.Close()
	info, err := obj.Stat()
	if err != nil {
		return err
	}
	// With the size known, an object that breaks off half way is an error.
	_, err = to.PutObject(ctx, toBucket, toName, obj, info.Size, minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return err
}

// lost says that an object is not there any more.
func lost(err error) bool { return minio.ToErrorResponse(err).Code == minio.NoSuchKey }
