// Package store carries messages over S3 spaces while a Kandoo is off. All that
// lies there is encrypted for the receiver.
package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/minio/minio-go/v7"
)

const (
	pullEvery   = 2 * time.Minute  // a light check, in case something was missed
	offlineFor  = 20 * time.Second // before messages take the way over a space
	retryUpload = time.Minute
)

// Manager moves the outbox into the spaces of peers and empties the own ones.
type Manager struct {
	core   *core.Core
	online func(deviceID string) bool
	log    *slog.Logger

	// provider can be replaced by a test.
	provider func(core.Store, string) (provider, error)

	mu   sync.Mutex // one pull or change at a time
	seen map[string]time.Time
	last map[string]time.Time

	moving sync.Mutex    // one move between spaces at a time
	settle time.Duration // until a deleted key is refused everywhere

	looked chan struct{} // closed after the first look into the own spaces
}

func NewManager(c *core.Core, online func(string) bool, log *slog.Logger) *Manager {
	return &Manager{core: c, online: online, log: log, provider: providerOf, seen: map[string]time.Time{}, last: map[string]time.Time{}, settle: 2 * time.Second, looked: make(chan struct{})}
}

// Looked is closed once Run has looked into all own spaces.
func (m *Manager) Looked() <-chan struct{} { return m.looked }

// Run works until ctx ends. The first thing it does is to look into the own
// spaces.
func (m *Manager) Run(ctx context.Context) {
	started := time.Now()
	var pulled time.Time
	first := sync.OnceFunc(func() { close(m.looked) })
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		back := m.lookAround(ctx, started)
		if back || time.Since(pulled) > pullEvery {
			m.PullAll(ctx)
			pulled = time.Now()
			first()
		}
		if err := m.Push(ctx); err != nil && ctx.Err() == nil {
			m.log.WarnContext(ctx, "send over a space", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// lookAround notes who is online and says whether somebody has just come back:
// they may have left something while the two could not see each other.
func (m *Manager) lookAround(ctx context.Context, started time.Time) (back bool) {
	all, err := m.core.Devices(ctx)
	if err != nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range all {
		if m.online(d.ID) {
			back = back || time.Since(m.seen[d.ID]) > offlineFor
			m.seen[d.ID] = time.Now()
		} else if m.seen[d.ID].IsZero() {
			m.seen[d.ID] = started
		}
	}
	return back
}

func (m *Manager) away(deviceID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.online(deviceID) && time.Since(m.seen[deviceID]) > offlineFor
}

// Push uploads what waits for devices that are off and whose owner has a space.
func (m *Manager) Push(ctx context.Context) error {
	all, err := m.core.Devices(ctx)
	if err != nil {
		return err
	}
	for _, d := range all {
		if d.PeerID == "" || !m.away(d.ID) || time.Since(m.last[d.ID]) < retryUpload {
			continue
		}
		if err := m.push(ctx, d); err != nil {
			m.last[d.ID] = time.Now()
			return errors.Join(err, m.core.SendFailed(ctx, d.ID, err.Error()))
		}
	}
	return nil
}

func (m *Manager) push(ctx context.Context, d core.Device) error {
	out, err := m.core.Outbox(ctx, d.ID)
	if err != nil || len(out) == 0 {
		return err
	}
	peer, err := m.core.Peer(ctx, d.PeerID)
	if err != nil {
		return err
	}
	clients := map[string]*minio.Client{}
	for _, o := range out {
		a, err := m.core.Access(ctx, o.ChannelID)
		if errors.Is(err, core.ErrNotFound) {
			continue // straight to the peer, later
		}
		if err != nil {
			return err
		}
		if clients[a.KeyID] == nil {
			if clients[a.KeyID], err = client(a.Endpoint, a.Region, a.KeyID, a.Secret); err != nil {
				return err
			}
		}
		if err := m.upload(ctx, clients[a.KeyID], a, peer, o); err != nil {
			return errors.Join(err, m.core.SetChannelError(ctx, o.ChannelID, "store.peer"))
		}
		if err := errors.Join(m.core.Arrived(ctx, o.ID), m.core.SetChannelError(ctx, o.ChannelID, "")); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) upload(ctx context.Context, c *minio.Client, a core.Access, to core.Peer, o core.Outgoing) error {
	// The size has to be known before the upload starts.
	tmp, err := os.CreateTemp("", "kandoo-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := seal(tmp, m.core.Identity(), to, o); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return m.core.Refused(ctx, o.ID, "the file was deleted before it could be sent")
		}
		return err
	}
	size, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = c.PutObject(ctx, a.Bucket, key(a.Prefix, o.ID), tmp, size, minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return err
}

func key(prefix, id string) string {
	if prefix == "" {
		return id
	}
	return prefix + "/" + id
}

// PullAll empties all own spaces and gives up the places of closed channels.
func (m *Manager) PullAll(ctx context.Context) {
	stores, err := m.core.Stores(ctx)
	if err != nil {
		m.log.WarnContext(ctx, "read spaces", "error", err)
		return
	}
	for _, s := range stores {
		text := ""
		if err := m.Pull(ctx, s.ID); err != nil {
			if ctx.Err() != nil {
				return
			}
			m.log.WarnContext(ctx, "look into a space", "space", s.Kind, "error", err)
			text = err.Error()
		}
		if err := m.core.SetStoreError(ctx, s.ID, text); err != nil {
			m.log.WarnContext(ctx, "note the state of a space", "error", err)
		}
	}
}

// Pull takes everything out of one own space.
func (m *Manager) Pull(ctx context.Context, storeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, p, err := m.open(ctx, storeID)
	if err != nil {
		return err
	}
	chs, err := m.channels(ctx, storeID)
	if err != nil || len(chs) == 0 {
		return err
	}
	c, err := p.owner(ctx)
	if err != nil {
		return err
	}
	for _, ch := range chs {
		if err := m.pull(ctx, c, s, ch); err != nil {
			return err
		}
		if !ch.Open {
			if err := m.leave(ctx, p, c, ch, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Manager) open(ctx context.Context, storeID string) (core.Store, provider, error) {
	s, secret, err := m.core.Store(ctx, storeID)
	if err != nil {
		return s, nil, err
	}
	p, err := m.provider(s, secret)
	return s, p, err
}

func (m *Manager) channels(ctx context.Context, storeID string) ([]core.Channel, error) {
	all, err := m.core.Channels(ctx)
	return slices.DeleteFunc(all, func(ch core.Channel) bool { return ch.StoreID != storeID }), err
}

func (m *Manager) pull(ctx context.Context, c *minio.Client, s core.Store, ch core.Channel) error {
	place, err := m.core.Place(ctx, ch.ID)
	if err != nil {
		return err
	}
	kept, err := m.core.Kept(ctx)
	if err != nil {
		return err
	}
	for o := range c.ListObjects(ctx, place.Bucket, minio.ListObjectsOptions{Prefix: key(place.Prefix, ""), Recursive: true}) {
		if o.Err != nil {
			return o.Err
		}
		id := strings.TrimPrefix(o.Key, key(place.Prefix, ""))
		if slices.ContainsFunc(kept, func(k core.Kept) bool { return k.StoreID == s.ID && k.ID == id }) {
			continue
		}
		chat, err := m.pick(ctx, c, s, ch, place.Bucket, o.Key)
		if err != nil {
			return err
		}
		if s.Keep && !chat { // clearing a chat clears all there is of it
			err = m.core.Keep(ctx, core.Kept{StoreID: s.ID, ID: id, ChannelID: ch.ID, Size: o.Size})
		} else {
			err = c.RemoveObject(ctx, place.Bucket, o.Key, minio.RemoveObjectOptions{})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// pick reads one object. Garbage, or what the core will never take, counts as
// read: it would block the rest for ever. chat says that it was part of one.
func (m *Manager) pick(ctx context.Context, c *minio.Client, s core.Store, ch core.Channel, bucket, name string) (chat bool, err error) {
	obj, err := c.GetObject(ctx, bucket, name, minio.GetObjectOptions{})
	if err != nil {
		return false, err
	}
	defer obj.Close()
	// On disk first, so that a broken connection cannot look like garbage.
	tmp, err := os.CreateTemp("", "kandoo-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := io.Copy(tmp, obj); err != nil {
		return false, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	e, file, err := unseal(tmp, m.core.Identity(), ch.PeerID)
	if err == nil && e.ChannelID != ch.ID {
		err = errSeal
	}
	if err == nil {
		from := ""
		if s.Keep {
			from = s.ID
		}
		err = m.core.Receive(ctx, ch.PeerID, e, file, from)
	}
	if err == nil {
		return e.IsChat(), nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	for _, final := range []error{errSeal, core.ErrInvalid, core.ErrNotAllowed, core.ErrTooBig, core.ErrNotFound} {
		if errors.Is(err, final) {
			m.log.WarnContext(ctx, "dropped an object of a space", "channel", ch.ID, "error", err)
			return e.IsChat(), nil
		}
	}
	return false, err
}

// leave gives up the place of a channel.
func (m *Manager) leave(ctx context.Context, p provider, c *minio.Client, ch core.Channel, tell bool) error {
	place, err := m.core.Place(ctx, ch.ID)
	if err != nil {
		return err
	}
	for o := range c.ListObjects(ctx, place.Bucket, minio.ListObjectsOptions{Prefix: key(place.Prefix, ""), Recursive: true}) {
		if o.Err != nil {
			break // the bucket is gone already
		}
		if err := c.RemoveObject(ctx, place.Bucket, o.Key, minio.RemoveObjectOptions{}); err != nil {
			return err
		}
		if err := m.core.Unkeep(ctx, ch.StoreID, strings.TrimPrefix(o.Key, key(place.Prefix, ""))); err != nil {
			return err
		}
	}
	if err := p.revoke(ctx, place); err != nil {
		return err
	}
	return m.core.DropPlace(ctx, ch.ID, tell)
}

// Use lets channels receive over a space. A channel that used another one moves
// with all it has there. One that needs a new key first gets emptied and loses
// its old key.
func (m *Manager) Use(ctx context.Context, storeID string, channelIDs ...string) error {
	_, p, err := m.open(ctx, storeID)
	if err != nil {
		return err
	}
	for _, id := range channelIDs {
		ch, err := m.core.Channel(ctx, id)
		if err != nil {
			return err
		}
		if ch.StoreID != "" && ch.StoreID != storeID {
			if err := m.shift(ctx, ch, storeID); err != nil {
				return err
			}
			continue
		}
		if err := m.stop(ctx, id, false); err != nil {
			return err
		}
		place, access, err := p.grant(ctx)
		if err != nil {
			return err
		}
		if err := m.core.GiveAccess(ctx, id, storeID, place, access); err != nil {
			return errors.Join(err, p.revoke(ctx, place))
		}
	}
	return nil
}

// Stop makes a channel direct again, after its place was emptied.
func (m *Manager) Stop(ctx context.Context, channelID string) error {
	return m.stop(ctx, channelID, true)
}

func (m *Manager) stop(ctx context.Context, channelID string, tell bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, err := m.core.Channel(ctx, channelID)
	if err != nil || ch.StoreID == "" {
		return err
	}
	s, p, err := m.open(ctx, ch.StoreID)
	if err != nil {
		return err
	}
	c, err := p.owner(ctx)
	if err != nil {
		return err
	}
	if err := m.drain(ctx, p, c, s, ch); err != nil {
		return err
	}
	return m.leave(ctx, p, c, ch, tell)
}

// Remove empties a space and forgets it.
func (m *Manager) Remove(ctx context.Context, storeID string) error {
	if !m.moving.TryLock() { // it may be the one that everything goes to
		return errMoving
	}
	defer m.moving.Unlock()
	chs, err := m.channels(ctx, storeID)
	if err != nil {
		return err
	}
	for _, ch := range chs {
		if err := m.Stop(ctx, ch.ID); err != nil {
			return err
		}
	}
	photos, err := m.core.Photos(ctx, storeID)
	if err != nil {
		return err
	}
	for _, at := range photos {
		if err := m.DropPicture(ctx, at); err != nil {
			// The small ones stay, and a space that is gone must not hold the user up.
			m.log.WarnContext(ctx, "delete a picture", "error", err)
			break
		}
	}
	return m.core.RemoveStore(ctx, storeID)
}

// Rotate gives every channel of all spaces a new key.
func (m *Manager) Rotate(ctx context.Context) error {
	stores, err := m.core.Stores(ctx)
	if err != nil {
		return err
	}
	for _, s := range stores {
		chs, err := m.channels(ctx, s.ID)
		if err != nil {
			return err
		}
		for _, ch := range chs {
			if err := m.Use(ctx, s.ID, ch.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Erase deletes an object that was kept in a space.
func (m *Manager) Erase(ctx context.Context, k core.Kept) error {
	_, p, err := m.open(ctx, k.StoreID)
	if err != nil {
		return err
	}
	c, err := p.owner(ctx)
	if err != nil {
		return err
	}
	place, err := m.core.Place(ctx, k.ChannelID)
	if err != nil {
		return err
	}
	if err := c.RemoveObject(ctx, place.Bucket, key(place.Prefix, k.ID), minio.RemoveObjectOptions{}); err != nil {
		return err
	}
	return m.core.Unkeep(ctx, k.StoreID, k.ID)
}

// Check goes the whole way once: make a key, write with it, read it as the
// owner, and clean up.
func (m *Manager) Check(ctx context.Context, s core.Store, secret string) error {
	p, err := m.provider(s, secret)
	if err != nil {
		return err
	}
	place, a, err := p.grant(ctx)
	if err != nil {
		return err
	}
	err = tryPlace(ctx, p, a)
	return errors.Join(err, p.revoke(context.WithoutCancel(ctx), place))
}

func tryPlace(ctx context.Context, p provider, a core.Access) error {
	peer, err := client(a.Endpoint, a.Region, a.KeyID, a.Secret)
	if err != nil {
		return err
	}
	own, err := p.owner(ctx)
	if err != nil {
		return err
	}
	want, name := []byte("kandoo"), key(a.Prefix, "check")
	// A new key needs some seconds until all servers of a service know it.
	for try := 0; ; try++ {
		if _, err = peer.PutObject(ctx, a.Bucket, name, bytes.NewReader(want), int64(len(want)), minio.PutObjectOptions{}); err == nil {
			break
		}
		if try == 10 || ctx.Err() != nil {
			return fmt.Errorf("write with the new key: %w", err)
		}
		time.Sleep(2 * time.Second)
	}
	obj, err := own.GetObject(ctx, a.Bucket, name, minio.GetObjectOptions{})
	if err != nil {
		return err
	}
	defer obj.Close()
	got, err := io.ReadAll(obj)
	if err != nil {
		return fmt.Errorf("read as the owner: %w", err)
	}
	if !bytes.Equal(got, want) {
		return errors.New("the space returned something else than was written")
	}
	return own.RemoveObject(ctx, a.Bucket, name, minio.RemoveObjectOptions{})
}
