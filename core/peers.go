package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

// Peer is another person with a Kandoo of their own.
type Peer struct {
	ID       string // their public signing key
	BoxKey   string // what is encrypted for them
	Name     string
	Email    string
	Avatar   string
	Node     string // where their Kandoo listens; empty when only they can dial
	Version  string
	Blocked  bool
	LastSeen time.Time
}

// Profile is what others see of this user.
type Profile struct {
	ID, BoxKey, Name, Email, Avatar string
}

func (c *Core) Profile(ctx context.Context) (Profile, error) {
	id := c.Identity()
	s, err := c.Settings(ctx)
	return Profile{ID: id.ID(), BoxKey: id.BoxKey(), Name: s["profile_name"], Email: s["profile_email"], Avatar: s["profile_avatar"]}, err
}

// SetProfile saves the name and the picture and tells every peer.
func (c *Core) SetProfile(ctx context.Context, name, email, avatar string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("the profile needs a name: %w", ErrInvalid)
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		for k, v := range map[string]string{"profile_name": name, "profile_email": email, "profile_avatar": avatar} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
				return err
			}
		}
		return c.tellPeers(ctx, tx, profileChanged, wireProfile{Name: name, Email: email, Avatar: avatar})
	})
}

// tellPeers queues something for everyone with an open channel.
func (c *Core) tellPeers(ctx context.Context, tx *sql.Tx, kind envelopeKind, body any) error {
	all, err := channels(ctx, tx, `WHERE c.status = 'open' AND c.peer_id IS NOT NULL`)
	if err != nil {
		return err
	}
	told := map[string]bool{}
	for _, ch := range all {
		if told[ch.PeerID] {
			continue
		}
		told[ch.PeerID] = true
		if err := c.enqueue(ctx, tx, ch, newID(), kind, body, ""); err != nil {
			return err
		}
	}
	return nil
}

// tellCard sends the card of a role down each of its channels.
func (c *Core) tellCard(ctx context.Context, tx *sql.Tx, roleID string) error {
	card, err := remoteOf(ctx, tx, roleID)
	if err != nil {
		return err
	}
	all, err := channels(ctx, tx, `WHERE c.status = 'open' AND c.peer_id IS NOT NULL AND s.role_id = ?`, roleID)
	if err != nil {
		return err
	}
	for _, ch := range all {
		if err := c.enqueue(ctx, tx, ch, newID(), cardChanged, card, ""); err != nil {
			return err
		}
	}
	return nil
}

func remoteOf(ctx context.Context, q querier, roleID string) (Remote, error) {
	r := Remote{RoleID: roleID}
	err := q.QueryRowContext(ctx, `SELECT r.name, p.name, r.card FROM role r JOIN project p ON p.id = r.project_id WHERE r.id = ? AND NOT r.removed`,
		roleID).Scan(&r.Role, &r.Project, &r.Card)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("role: %w", ErrNotFound)
	}
	return r, err
}

// Introduce is how a role of this computer is shown to a peer.
func (c *Core) Introduce(ctx context.Context, roleID string) (Remote, error) {
	return remoteOf(ctx, c.db, roleID)
}

func (c *Core) Peers(ctx context.Context) ([]Peer, error) { return peers(ctx, c.db, ``) }

func (c *Core) Peer(ctx context.Context, id string) (Peer, error) {
	all, err := peers(ctx, c.db, `WHERE id = ?`, id)
	return one(all, err, "peer")
}

func peers(ctx context.Context, q querier, where string, args ...any) ([]Peer, error) {
	return list(ctx, q, func(scan func(...any) error) (Peer, error) {
		var p Peer
		var seen int64
		err := scan(&p.ID, &p.BoxKey, &p.Name, &p.Email, &p.Avatar, &p.Node, &p.Version, &p.Blocked, &seen)
		if seen > 0 {
			p.LastSeen = time.UnixMilli(seen)
		}
		return p, err
	}, `SELECT id, box_key, name, email, avatar, node, version, blocked, last_seen FROM peer `+where, args...)
}

// Block keeps a person from opening any new channel, and closes theirs.
func (c *Core) Block(ctx context.Context, peerID string, blocked bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if err := mustAffect(tx.ExecContext(ctx, `UPDATE peer SET blocked = ? WHERE id = ?`, blocked, peerID)); err != nil {
			return err
		}
		if !blocked {
			return nil
		}
		open, err := channels(ctx, tx, `WHERE c.status = 'open' AND c.peer_id = ?`, peerID)
		if err != nil {
			return err
		}
		for _, ch := range open {
			if err := c.closeChannel(ctx, tx, ch.ID, true); err != nil {
				return err
			}
		}
		return nil
	})
}

// SawPeer notes that a peer is connected and with which version.
func (c *Core) SawPeer(ctx context.Context, id, version string) error {
	return c.update(ctx, `UPDATE peer SET last_seen = ?, version = ? WHERE id = ?`, c.now().UnixMilli(), version, id)
}

// NewExternal is a channel both people have agreed on.
type NewExternal struct {
	ID        string
	Peer      Peer
	Remote    Remote
	Side      Side
	FileCapMB int
	Test      bool
}

// OpenExternal stores a channel with a peer. Doing it twice changes nothing, so
// a handshake that broke off can be repeated.
func (c *Core) OpenExternal(ctx context.Context, n NewExternal) (Channel, error) {
	if _, err := PublicKey(n.Peer.ID); err != nil {
		return Channel{}, err
	}
	if n.Peer.ID == c.Identity().ID() {
		return Channel{}, fmt.Errorf("this invite is your own: %w", ErrInvalid)
	}
	if n.ID == "" || n.Remote.RoleID == "" || n.FileCapMB <= 0 {
		return Channel{}, fmt.Errorf("the channel is incomplete: %w", ErrInvalid)
	}
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		known, err := peers(ctx, tx, `WHERE id = ?`, n.Peer.ID)
		if err != nil {
			return err
		}
		if len(known) > 0 && known[0].Blocked {
			return ErrBlocked
		}
		// An address that is known is kept when the new channel brings none.
		if _, err := tx.ExecContext(ctx, `INSERT INTO peer (id, box_key, name, email, avatar, node, version) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET box_key = excluded.box_key, name = excluded.name, email = excluded.email, avatar = excluded.avatar,
				node = CASE excluded.node WHEN '' THEN node ELSE excluded.node END, version = excluded.version`,
			n.Peer.ID, n.Peer.BoxKey, n.Peer.Name, n.Peer.Email, n.Peer.Avatar, n.Peer.Node, n.Peer.Version); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO channel (id, peer_id, remote_role_id, remote_role, remote_project, remote_card, file_cap_mb, test, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`,
			n.ID, n.Peer.ID, n.Remote.RoleID, n.Remote.Role, n.Remote.Project, n.Remote.Card, n.FileCapMB, n.Test, c.now().UnixMilli())
		if err != nil {
			return err
		}
		if added, err := res.RowsAffected(); err != nil || added == 0 {
			return err
		}
		if err := insertSide(ctx, tx, n.ID, n.Side); err != nil {
			return err
		}
		return c.record(ctx, tx, ChannelTopic, "channel.opened", n.Side.RoleID, n.ID)
	})
	if err != nil {
		return Channel{}, err
	}
	return c.Channel(ctx, n.ID)
}

// SetChannelError notes trouble with a channel, "" when it is over.
func (c *Core) SetChannelError(ctx context.Context, id, text string) error {
	return c.update(ctx, `UPDATE channel SET error = ? WHERE id = ?`, text, id)
}

// Envelope is one thing on its way between two Kandoos. Receiving the same one
// twice does no harm.
type Envelope struct {
	ID        string          `json:"id"`
	ChannelID string          `json:"channel"`
	Kind      envelopeKind    `json:"kind"`
	Body      json.RawMessage `json:"body"`
}

type envelopeKind string

const (
	messageSent    envelopeKind = "message"
	fileSent       envelopeKind = "file"
	statusChanged  envelopeKind = "status"
	reminded       envelopeKind = "remind"
	cardChanged    envelopeKind = "card"
	profileChanged envelopeKind = "profile"
	capAsk         envelopeKind = "cap.ask"
	capSet         envelopeKind = "cap.set"
	closed         envelopeKind = "close"
)

// IsFile says that the bytes of a file follow the envelope.
func (e Envelope) IsFile() bool { return e.Kind == fileSent }

type wireMessage struct {
	Kind      Kind       `json:"kind"`
	Urgent    bool       `json:"urgent,omitempty"`
	Manual    bool       `json:"manual,omitempty"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ReplyTo   string     `json:"reply_to,omitempty"`
	ThreadID  string     `json:"thread"`
	CreatedAt int64      `json:"at"`
	Files     []wireFile `json:"files,omitempty"`
}

type wireFile struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func (f File) wire() wireFile {
	return wireFile{ID: f.ID, Name: f.Name, Size: f.Size, SHA256: f.SHA256}
}

type wireStatus struct {
	MessageID string `json:"message"`
	Status    Status `json:"status"`
	Reason    string `json:"reason,omitempty"`
	Device    string `json:"device,omitempty"`
}

type wireRemind struct {
	MessageID string `json:"message"`
}
type wireCap struct {
	MB int `json:"mb"`
}
type wireClose struct {
	Drop bool `json:"drop"`
}
type wireProfile struct {
	Name   string `json:"name"`
	Email  string `json:"email,omitempty"`
	Avatar string `json:"avatar,omitempty"`
}

func (c *Core) enqueue(ctx context.Context, tx *sql.Tx, ch Channel, id string, kind envelopeKind, body any, attachmentID string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO outbox (id, peer_id, channel_id, kind, body, attachment_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, ch.PeerID, ch.ID, kind, toJSON(body), attachmentID, c.now().UnixMilli())
	return err
}

// Outgoing is an envelope that waits for its peer.
type Outgoing struct {
	Envelope
	FilePath string // the bytes that go with a file envelope
	Tries    int
}

// Outbox lists what waits for a peer, in the order it has to go.
func (c *Core) Outbox(ctx context.Context, peerID string) ([]Outgoing, error) {
	return list(ctx, c.db, func(scan func(...any) error) (Outgoing, error) {
		var o Outgoing
		var body, file string
		err := scan(&o.ID, &o.ChannelID, &o.Kind, &body, &file, &o.Tries)
		o.Body = json.RawMessage(body)
		if file != "" {
			o.FilePath = c.filePath(file)
		}
		return o, err
	}, `SELECT id, channel_id, kind, body, attachment_id, tries FROM outbox WHERE peer_id = ? ORDER BY rowid`, peerID)
}

// Arrived drops an envelope the peer has confirmed.
func (c *Core) Arrived(ctx context.Context, envelopeID string) error {
	_, err := c.db.ExecContext(ctx, `DELETE FROM outbox WHERE id = ?`, envelopeID)
	c.changed()
	return err
}

// SendFailed counts a failed try for everything that waits for a peer.
func (c *Core) SendFailed(ctx context.Context, peerID, reason string) error {
	_, err := c.db.ExecContext(ctx, `UPDATE outbox SET tries = tries + 1, error = ? WHERE peer_id = ?`, reason, peerID)
	c.changed()
	return err
}

// Refused drops an envelope the peer will never take, and shows why on the
// message it was about.
func (c *Core) Refused(ctx context.Context, envelopeID, reason string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM outbox WHERE id = ?`, envelopeID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE message SET status = ?, reason = ?, updated_at = ? WHERE id = ? AND status = ?`,
			Rejected, reason, c.now().UnixMilli(), envelopeID, Sent)
		return err
	})
}

// Receive takes an envelope from a peer. file is read only for a file
// envelope; storeID names the space the envelope was picked up from.
func (c *Core) Receive(ctx context.Context, peerID string, e Envelope, file io.Reader, storeID string) error {
	ch, err := c.Channel(ctx, e.ChannelID)
	if err != nil {
		return err
	}
	if ch.PeerID != peerID {
		return fmt.Errorf("channel of somebody else: %w", ErrNotAllowed)
	}
	if e.Kind == fileSent {
		return c.receiveFile(ctx, ch, e, file)
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		switch e.Kind {
		case messageSent:
			return receiveAs(e, func(w wireMessage) error { return c.receiveMessage(ctx, tx, ch, e.ID, w, storeID) })
		case statusChanged:
			return receiveAs(e, func(w wireStatus) error { return c.receiveStatus(ctx, tx, ch, e.ID, w) })
		case reminded:
			return receiveAs(e, func(w wireRemind) error {
				// Past the cap a reminder is ignored, as the settings promise.
				_, err := tx.ExecContext(ctx, `INSERT INTO reminder (id, message_id, at) SELECT ?1, id, ?2 FROM message m
					WHERE id = ?3 AND channel_id = ?4 AND from_role = ?5
						AND (SELECT count(*) FROM reminder r WHERE r.message_id = m.id) < ?6
					ON CONFLICT (id) DO NOTHING`, e.ID, c.now().UnixMilli(), w.MessageID, ch.ID, ch.Remote.RoleID, ch.Sides[0].RemindIn)
				return err
			})
		case cardChanged:
			return receiveAs(e, func(w Remote) error {
				if _, err := tx.ExecContext(ctx, `UPDATE channel SET remote_role = ?, remote_project = ?, remote_card = ? WHERE id = ?`,
					w.Role, w.Project, w.Card, ch.ID); err != nil {
					return err
				}
				return c.record(ctx, tx, ChannelTopic, "card.updated.peer", ch.Sides[0].RoleID, ch.ID)
			})
		case profileChanged:
			return receiveAs(e, func(w wireProfile) error {
				_, err := tx.ExecContext(ctx, `UPDATE peer SET name = ?, email = ?, avatar = ? WHERE id = ?`, w.Name, w.Email, w.Avatar, peerID)
				return err
			})
		case capAsk:
			return receiveAs(e, func(w wireCap) error {
				_, err := tx.ExecContext(ctx, `UPDATE channel SET cap_asked_mb = ?, cap_asked_here = 0 WHERE id = ?`, max(w.MB, 0), ch.ID)
				return err
			})
		case capSet:
			return receiveAs(e, func(w wireCap) error {
				// Only an answer to our own question may change the cap.
				if ch.CapAskedMB == 0 || !ch.CapAskedHere || (w.MB != ch.CapAskedMB && w.MB != ch.FileCapMB) {
					return nil
				}
				_, err := tx.ExecContext(ctx, `UPDATE channel SET file_cap_mb = ?, cap_asked_mb = 0 WHERE id = ?`, w.MB, ch.ID)
				return err
			})
		case closed:
			return receiveAs(e, func(w wireClose) error { return c.receiveClose(ctx, tx, ch, w) })
		}
		// A newer Kandoo may know more kinds; dropping one must not block the rest.
		return c.record(ctx, tx, ChannelTopic, "envelope.unknown", ch.Sides[0].RoleID, string(e.Kind))
	})
}

func receiveAs[T any](e Envelope, use func(T) error) error {
	var w T
	if err := json.Unmarshal(e.Body, &w); err != nil {
		return fmt.Errorf("%s envelope: %w", e.Kind, errors.Join(ErrInvalid, err))
	}
	return use(w)
}

func (c *Core) receiveFile(ctx context.Context, ch Channel, e Envelope, file io.Reader) error {
	return receiveAs(e, func(w wireFile) error {
		if w.ID != e.ID || !validID(w.ID) {
			return fmt.Errorf("file id: %w", ErrInvalid)
		}
		// Checked before the write: the copy lies under an id the peer chose.
		var known bool
		if err := c.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attachment WHERE id = ? AND (here OR channel_id <> ?))`, w.ID, ch.ID).Scan(&known); err != nil {
			return err
		}
		if known || !ch.Open {
			return nil
		}
		f, err := c.keepFile(File{ID: w.ID, Name: filepath.Base(w.Name), Size: w.Size, SHA256: w.SHA256}, file, ch.FileCapMB)
		if err != nil {
			return err
		}
		return c.update(ctx, `INSERT INTO attachment (id, channel_id, name, size, sha256, here) VALUES (?, ?, ?, ?, ?, 1)
			ON CONFLICT (id) DO UPDATE SET here = 1`, f.ID, ch.ID, f.Name, f.Size, f.SHA256)
	})
}

func (c *Core) receiveMessage(ctx context.Context, tx *sql.Tx, ch Channel, id string, w wireMessage, storeID string) error {
	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM message WHERE id = ?)`, id).Scan(&known); err != nil || known || !ch.Open {
		return err
	}
	if !validID(id) || strings.TrimSpace(w.Title) == "" || w.ThreadID == "" {
		return fmt.Errorf("message envelope: %w", ErrInvalid)
	}
	me := ch.Sides[0]
	m := Message{ID: id, ChannelID: ch.ID, FromRole: ch.Remote.RoleID, ToRole: me.RoleID, Kind: w.Kind, Urgent: w.Urgent, Manual: w.Manual,
		Title: w.Title, Body: w.Body, ReplyTo: w.ReplyTo, ThreadID: w.ThreadID, StoreID: storeID,
		CreatedAt: time.UnixMilli(w.CreatedAt), UpdatedAt: c.now(), Status: arrival(me, w.Kind)}
	for _, f := range w.Files {
		m.Files = append(m.Files, File{ID: f.ID, Name: filepath.Base(f.Name), Size: f.Size, SHA256: f.SHA256})
	}
	if err := insertMessage(ctx, tx, m); err != nil {
		return err
	}
	if m.Kind == Answer || m.Kind == Result {
		// Only what this side asked on this very channel can be answered here.
		if _, err := tx.ExecContext(ctx, `UPDATE message SET status = ?, updated_at = ? WHERE id = ? AND channel_id = ? AND from_role = ?`,
			Done, c.now().UnixMilli(), m.ReplyTo, ch.ID, me.RoleID); err != nil {
			return err
		}
	}
	return c.saveStatus(ctx, tx, ch, m)
}

func (c *Core) receiveStatus(ctx context.Context, tx *sql.Tx, ch Channel, rev string, w wireStatus) error {
	switch w.Status {
	case Waiting, Approved, Rejected, Delivered, Done:
	default:
		return fmt.Errorf("status %q: %w", w.Status, ErrInvalid)
	}
	// Two ways lead here, straight and over storage, so an old status can come
	// after a new one. Ids grow with time.
	_, err := tx.ExecContext(ctx, `UPDATE message SET status = ?1, reason = ?2, decided_on = ?3, status_rev = ?4, updated_at = ?5
		WHERE id = ?6 AND channel_id = ?7 AND from_role = ?8 AND status_rev < ?4 AND status <> ?9`,
		w.Status, w.Reason, w.Device, rev, c.now().UnixMilli(), w.MessageID, ch.ID, ch.Sides[0].RoleID, Done)
	return err
}

func (c *Core) receiveClose(ctx context.Context, tx *sql.Tx, ch Channel, w wireClose) error {
	if !ch.Open {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE channel SET status = 'closed' WHERE id = ?`, ch.ID); err != nil {
		return err
	}
	if w.Drop {
		if err := c.dropPending(ctx, tx, ch.ID); err != nil {
			return err
		}
	}
	return c.record(ctx, tx, ChannelTopic, "channel.closed.peer", ch.Sides[0].RoleID, ch.ID)
}

// validID keeps an id from a peer from becoming a path.
func validID(id string) bool {
	return id != "" && len(id) <= 64 && !strings.ContainsFunc(id, func(r rune) bool {
		return !(r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'f')
	})
}
