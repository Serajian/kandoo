package core

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What one chat message may carry. Both ends hold the same limits.
const (
	ChatFileMB = 50
	ChatVoice  = 5 * time.Minute
	chatBody   = 64 << 10
)

// SettingChatSeen is "0" when a peer must not learn what was read.
const SettingChatSeen = "chat_seen"

type ChatStatus string

const (
	ChatSent    ChatStatus = "sent"    // on its way to the peer
	ChatArrived ChatStatus = "arrived" // the other one has it, and has not looked yet
	ChatSeen    ChatStatus = "seen"
	ChatFailed  ChatStatus = "failed" // the peer will never take it
)

// Chat is one message between the user and a peer. It is apart from the messages
// of the roles: no agent sees it unless the user hands it over.
type Chat struct {
	ID        string
	PeerID    string
	Mine      bool
	Body      string
	ReplyTo   string
	Voice     int    // the seconds of a recording, 0 for anything else
	Heard     string // what this computer made of the recording, once the user asked
	Call      Call   // set when this is no message but a call that took place
	CallSecs  int    // how long they talked, 0 when nobody answered
	File      *File  // at most one, or the recording
	Status    ChatStatus
	HandedTo  string // the role that got it last
	HandedAll bool   // with everything before it
	Taken     bool   // its agent has it
	CreatedAt time.Time
}

// Call is the kind of a call, "" for none.
type Call string

const (
	VoiceCall Call = "voice"
	VideoCall Call = "video"
)

// ChatRoom is the conversation with one peer at a glance.
type ChatRoom struct {
	PeerID string
	Open   bool // there is a channel, so messages can go out
	Old    bool // the Kandoo of the peer does not know the chat yet
	Topics bool // it knows topics too
	Calls  bool // and it can be called
	Unread int
	Count  int
	Files  int
	Size   int64
	Last   *Chat
}

type NewChat struct {
	PeerID  string
	Body    string
	ReplyTo string
	File    string // a path
	Sound   []byte // a recording, with its seconds in Voice
	Voice   int
}

type wireChat struct {
	ID        string    `json:"id"` // not that of the envelope: each device of a peer gets one
	Body      string    `json:"body,omitempty"`
	ReplyTo   string    `json:"reply_to,omitempty"`
	Voice     int       `json:"voice,omitempty"`
	CreatedAt int64     `json:"at"`
	File      *wireFile `json:"file,omitempty"`
}

type wireChatState struct {
	IDs  []string `json:"ids"`
	Seen bool     `json:"seen,omitempty"`
}

func checkChat(body string, voice int, file bool) error {
	if strings.TrimSpace(body) == "" && !file || len(body) > chatBody || voice < 0 || voice > int(ChatVoice/time.Second) || voice > 0 && !file {
		return fmt.Errorf("chat message: %w", ErrInvalid)
	}
	return nil
}

// chatLines picks one open channel for each device of a peer, the one with a
// space if there is any: over that it also gets through while they are off.
func chatLines(ctx context.Context, q querier, peerID string) ([]Channel, error) {
	all, err := channels(ctx, q, `WHERE c.status = 'open' AND c.peer_id = ? AND r.device_id = '' AND NOT r.person AND NOT c.remote_person`, peerID)
	var out []Channel
	for _, ch := range all {
		i := slices.IndexFunc(out, func(x Channel) bool { return x.RemoteDevice == ch.RemoteDevice })
		switch {
		case i < 0:
			out = append(out, ch)
		case out[i].AccessKind == "":
			out[i] = ch
		}
	}
	return out, err
}

func (c *Core) enqueueChat(ctx context.Context, tx *sql.Tx, ch Channel, kind envelopeKind, body any, chatID, fileID string) error {
	id := newID()
	if err := c.enqueue(ctx, tx, ch, id, kind, body, fileID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE outbox SET chat_id = ? WHERE id = ?`, chatID, id)
	return err
}

// SendChat writes to a peer.
func (c *Core) SendChat(ctx context.Context, n NewChat) (Chat, error) {
	n.Body = strings.TrimSpace(n.Body)
	if err := checkChat(n.Body, n.Voice, n.File != "" || len(n.Sound) > 0); err != nil {
		return Chat{}, err
	}
	if len(n.Sound) > 0 && n.Voice == 0 {
		return Chat{}, fmt.Errorf("a recording needs its length: %w", ErrInvalid)
	}
	m := Chat{ID: newID(), PeerID: n.PeerID, Mine: true, Body: n.Body, ReplyTo: n.ReplyTo, Voice: n.Voice, Status: ChatSent, CreatedAt: c.now()}
	var err error
	switch {
	case len(n.Sound) > 0:
		m.File, err = c.keepChatFile(File{Name: "voice.m4a", Size: int64(len(n.Sound))}, bytes.NewReader(n.Sound))
	case n.File != "":
		m.File, err = c.takeChatFile(n.File)
	}
	if err != nil {
		return Chat{}, err
	}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		lines, err := chatLines(ctx, tx, n.PeerID)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return ErrClosed
		}
		if m.ReplyTo != "" {
			if _, err := oneChat(ctx, tx, m.ReplyTo, n.PeerID); err != nil {
				return err
			}
		}
		if err := insertChat(ctx, tx, m); err != nil {
			return err
		}
		w, fileID := wireChat{ID: m.ID, Body: m.Body, ReplyTo: m.ReplyTo, Voice: m.Voice, CreatedAt: m.CreatedAt.UnixMilli()}, ""
		if m.File != nil {
			f := m.File.wire()
			w.File, fileID = &f, m.File.ID
		}
		for _, ch := range lines {
			if err := c.enqueueChat(ctx, tx, ch, chatSent, w, m.ID, fileID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil && m.File != nil {
		c.removeFiles([]File{*m.File})
	}
	return m, err
}

func (c *Core) takeChatFile(path string) (*File, error) {
	src, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a file: %w", ErrInvalid)
	}
	return c.keepChatFile(File{Name: filepath.Base(path), Size: info.Size()}, src)
}

// keepChatFile stores a copy under an id of its own, never under one of a peer.
func (c *Core) keepChatFile(f File, src io.Reader) (*File, error) {
	f.ID = newID()
	f, err := c.keepFile(f, src, ChatFileMB)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func insertChat(ctx context.Context, q querier, m Chat) error {
	f := File{}
	if m.File != nil {
		f = *m.File
	}
	_, err := q.ExecContext(ctx, `INSERT INTO chat (id, peer_id, mine, body, reply_to, voice, call, call_secs, status, file_id, file_name, file_size, file_sha256, file_here, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.PeerID, m.Mine, m.Body, m.ReplyTo, m.Voice, m.Call, m.CallSecs, m.Status, f.ID, f.Name, f.Size, f.SHA256, f.Here, m.CreatedAt.UnixMilli())
	return err
}

func (c *Core) receiveChat(ctx context.Context, ch Channel, e Envelope, file io.Reader) error {
	return receiveAs(e, func(w wireChat) error {
		if !validID(w.ID) || w.ReplyTo != "" && !validID(w.ReplyTo) {
			return fmt.Errorf("chat id: %w", ErrInvalid)
		}
		if err := checkChat(w.Body, w.Voice, w.File != nil); err != nil {
			return err
		}
		peer, err := c.Peer(ctx, ch.PeerID)
		if err != nil {
			return err
		}
		if peer.Blocked {
			return fmt.Errorf("chat: %w", ErrNotAllowed)
		}
		var known bool
		if err := c.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM chat WHERE id = ?)`, w.ID).Scan(&known); err != nil || known {
			return err
		}
		m := Chat{ID: w.ID, PeerID: peer.ID, Body: w.Body, ReplyTo: w.ReplyTo, Voice: w.Voice, Status: ChatArrived, CreatedAt: c.now()}
		// A clock that runs ahead must not keep a message at the end for ever.
		if at := time.UnixMilli(w.CreatedAt); w.CreatedAt > 0 && at.Before(m.CreatedAt) {
			m.CreatedAt = at
		}
		if w.File != nil {
			if m.File, err = c.keepChatFile(File{Name: filepath.Base(w.File.Name), Size: w.File.Size, SHA256: w.File.SHA256}, file); err != nil {
				return err
			}
		}
		err = c.inTx(ctx, func(tx *sql.Tx) error {
			if err := insertChat(ctx, tx, m); err != nil {
				return err
			}
			return c.enqueueChat(ctx, tx, ch, chatState, wireChatState{IDs: []string{m.ID}}, "", "")
		})
		if err != nil && m.File != nil {
			c.removeFiles([]File{*m.File})
		}
		return err
	})
}

func receiveChatState(ctx context.Context, tx *sql.Tx, ch Channel, w wireChatState) error {
	to := ChatArrived
	if w.Seen {
		to = ChatSeen
	}
	for _, id := range w.IDs {
		// It may overtake the word that the message arrived.
		if _, err := tx.ExecContext(ctx, `UPDATE chat SET status = ? WHERE id = ? AND peer_id = ? AND mine AND status <> ?`, to, id, ch.PeerID, ChatSeen); err != nil {
			return err
		}
	}
	return nil
}

// SeeChat notes that the user has read what a peer wrote.
func (c *Core) SeeChat(ctx context.Context, peerID string) error {
	const unread = `SELECT id FROM chat WHERE peer_id = ? AND NOT mine AND status = ?`
	// Without this every look would count as a change, and lead to the next look.
	if ids, err := list(ctx, c.db, scanString, unread, peerID, ChatArrived); err != nil || len(ids) == 0 {
		return err
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		ids, err := list(ctx, tx, scanString, unread+` AND call = ''`, peerID, ChatArrived) // their end has no such call
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE chat SET status = ? WHERE peer_id = ? AND NOT mine`, ChatSeen, peerID); err != nil {
			return err
		}
		if v, err := setting(ctx, tx, SettingChatSeen); err != nil || v == "0" || len(ids) == 0 {
			return err
		}
		lines, err := chatLines(ctx, tx, peerID)
		if err != nil {
			return err
		}
		for _, ch := range lines {
			if err := c.enqueueChat(ctx, tx, ch, chatState, wireChatState{IDs: ids, Seen: true}, "", ""); err != nil {
				return err
			}
		}
		return nil
	})
}

func scanChat(scan func(...any) error) (Chat, error) {
	var m Chat
	var f File
	var at int64
	err := scan(&m.ID, &m.PeerID, &m.Mine, &m.Body, &m.ReplyTo, &m.Voice, &m.Heard, &m.Call, &m.CallSecs, &m.Status, &f.ID, &f.Name, &f.Size, &f.SHA256, &f.Here, &at, &m.HandedTo, &m.Taken, &m.HandedAll)
	if f.ID != "" {
		m.File = &f
	}
	m.CreatedAt = time.UnixMilli(at)
	return m, err
}

func chats(ctx context.Context, q querier, where string, args ...any) ([]Chat, error) {
	return list(ctx, q, scanChat, `SELECT c.id, c.peer_id, c.mine, c.body, c.reply_to, c.voice, c.heard, c.call, c.call_secs, c.status, c.file_id, c.file_name, c.file_size, c.file_sha256, c.file_here, c.created_at,
			COALESCE(h.role_id, ''), COALESCE(h.taken, 0), COALESCE(h.body ->> 'All', 0)
		FROM chat c LEFT JOIN handover h ON h.id = c.handover `+where+` ORDER BY c.created_at, c.id`, args...)
}

func oneChat(ctx context.Context, q querier, id, peerID string) (Chat, error) {
	all, err := chats(ctx, q, `WHERE c.id = ? AND c.peer_id = ?`, id, peerID)
	return one(all, err, "chat message")
}

// Chats lists the conversation with a peer, the oldest first.
func (c *Core) Chats(ctx context.Context, peerID string) ([]Chat, error) {
	return chats(ctx, c.db, `WHERE c.peer_id = ?`, peerID)
}

// HearChat keeps the text of a recording. It stays on this computer.
func (c *Core) HearChat(ctx context.Context, id, text string) error {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > chatBody {
		return fmt.Errorf("the text of a recording: %w", ErrInvalid)
	}
	return c.update(ctx, `UPDATE chat SET heard = ? WHERE id = ? AND voice > 0`, text, id)
}

// NoteCall leaves a call in the conversation. Each end notes its own, so nothing
// is sent. missed means that the user does not know of it yet.
func (c *Core) NoteCall(ctx context.Context, peerID string, kind Call, mine bool, talked time.Duration, missed bool) error {
	m := Chat{ID: newID(), PeerID: peerID, Mine: mine, Call: kind, Status: ChatSeen, CreatedAt: c.now()}
	if talked > 0 {
		m.CallSecs = max(1, int(talked.Round(time.Second)/time.Second))
	}
	if missed {
		m.Status = ChatArrived
	}
	return c.inTx(ctx, func(tx *sql.Tx) error { return insertChat(ctx, tx, m) })
}

// ChatFile finds the file of a chat message.
func (c *Core) ChatFile(ctx context.Context, id string) (File, error) {
	all, err := chats(ctx, c.db, `WHERE c.file_id = ?`, id)
	m, err := one(all, err, "file")
	if err != nil {
		return File{}, err
	}
	return *m.File, nil
}

// ChatRooms lists everyone the user can write to or has written with.
func (c *Core) ChatRooms(ctx context.Context) ([]ChatRoom, error) {
	rooms, err := list(ctx, c.db, func(scan func(...any) error) (ChatRoom, error) {
		var r ChatRoom
		return r, scan(&r.PeerID, &r.Open, &r.Old, &r.Topics, &r.Calls, &r.Unread, &r.Count, &r.Files, &r.Size)
	}, `SELECT p.id, o.devices > 0, o.devices > 0 AND o.knows < ?2, o.knows >= ?3, o.knows >= ?4,
			(SELECT count(*) FROM chat c WHERE c.peer_id = p.id AND NOT c.mine AND c.status = ?1),
			(SELECT count(*) FROM chat c WHERE c.peer_id = p.id),
			(SELECT count(*) FROM chat c WHERE c.peer_id = p.id AND c.file_here),
			(SELECT COALESCE(sum(c.file_size), 0) FROM chat c WHERE c.peer_id = p.id AND c.file_here)
		FROM peer p JOIN (SELECT p.id, count(d.id) AS devices, COALESCE(max(d.protocol), 0) AS knows FROM peer p
			LEFT JOIN channel c ON c.peer_id = p.id AND c.status = 'open' AND NOT c.remote_person
				AND EXISTS (SELECT 1 FROM side s JOIN role r ON r.id = s.role_id WHERE s.channel_id = c.id AND r.device_id = '' AND NOT r.person)
			LEFT JOIN device d ON d.id = c.remote_device GROUP BY p.id) o ON o.id = p.id
		WHERE o.devices > 0 OR EXISTS (SELECT 1 FROM chat c WHERE c.peer_id = p.id) ORDER BY p.name, p.id`, ChatArrived, ProtocolChat, ProtocolTopics, ProtocolCalls)
	if err != nil {
		return nil, err
	}
	last, err := chats(ctx, c.db, `WHERE c.id IN (SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY peer_id ORDER BY created_at DESC, id DESC) AS n FROM chat) WHERE n = 1)`)
	for i := range rooms {
		for j := range last {
			if last[j].PeerID == rooms[i].PeerID {
				rooms[i].Last = &last[j]
			}
		}
	}
	return rooms, err
}

// ChatWipe says what to clear from this computer. The peer keeps their copy.
type ChatWipe struct {
	PeerID    string    // "" for everybody
	Before    time.Time // the zero time for everything
	FilesOnly bool      // the texts stay
	Dry       bool      // only count
}

// ChatWiped is what a ChatWipe clears.
type ChatWiped struct {
	Messages int
	Files    int
	Size     int64
}

// WipeChats clears conversations and says how much that was. What has not left
// yet stays.
func (c *Core) WipeChats(ctx context.Context, w ChatWipe) (n ChatWiped, err error) {
	var gone []File
	var texts []string
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		before := int64(1) << 62
		if !w.Before.IsZero() {
			before = w.Before.UnixMilli()
		}
		all, err := chats(ctx, tx, `WHERE (?1 = '' OR c.peer_id = ?1) AND c.created_at < ?2 AND (NOT ?3 OR c.file_here)
			AND c.id NOT IN (SELECT chat_id FROM outbox)`, w.PeerID, before, w.FilesOnly)
		if err != nil {
			return err
		}
		for _, m := range all {
			n.Messages++
			if m.File != nil && m.File.Here {
				n.Files++
				n.Size += m.File.Size
			}
		}
		if w.Dry {
			return nil
		}
		change := `DELETE FROM chat WHERE id = ?`
		if w.FilesOnly {
			change = `UPDATE chat SET file_here = 0 WHERE id = ?`
		}
		for _, m := range all {
			if _, err := tx.ExecContext(ctx, change, m.ID); err != nil {
				return err
			}
			if m.File != nil {
				gone = append(gone, *m.File)
			}
		}
		if err := clearTopics(ctx, tx); err != nil {
			return err
		}
		texts, err = list(ctx, tx, scanString, `DELETE FROM handover WHERE taken AND id NOT IN (SELECT handover FROM chat) RETURNING id`)
		return err
	})
	if err != nil {
		return ChatWiped{}, err
	}
	c.removeFiles(gone)
	for _, id := range texts {
		os.RemoveAll(filepath.Join(c.dir, "named", id))
	}
	return n, nil
}

// FromChat is the kind of a message that is a part of a chat, handed over by the
// user. It is not in Kinds: nobody can send it.
const FromChat Kind = "chat"

// Handover is a part of a chat for the agent of a role. The lines are a copy:
// they stay when the chat is cleared.
type Handover struct {
	PeerID string
	Note   string // what the user adds
	All    bool   // the whole conversation up to then
	New    bool   // of that only what the role did not have yet
	Topic  string // the name of the topic it is
	Lines  []HandoverLine
}

type HandoverLine struct {
	Mine  bool
	At    time.Time
	Body  string
	Voice int
	Heard string
	File  *File
}

// HandOver gives chat messages of one conversation to the agent of a role.
func (c *Core) HandOver(ctx context.Context, roleID, note string, ids []string) error {
	return c.handOver(ctx, roleID, Handover{Note: note}, func(q querier, _ *Handover) ([]Chat, error) {
		all, err := chats(ctx, q, `WHERE c.id IN (SELECT value FROM json_each(?))`, toJSON(ids))
		if err == nil && len(all) != len(ids) {
			err = fmt.Errorf("chat message: %w", ErrNotFound)
		}
		return all, err
	})
}

// HandOverAll gives the whole conversation with a peer to the agent of a role, or
// only what came after the last time that role got it.
func (c *Core) HandOverAll(ctx context.Context, roleID, note, peerID string, onlyNew bool) error {
	return c.handOver(ctx, roleID, Handover{Note: note, All: true, New: onlyNew}, func(q querier, _ *Handover) ([]Chat, error) {
		all, err := chats(ctx, q, `WHERE c.peer_id = ?`, peerID)
		for i := len(all) - 1; onlyNew && i >= 0; i-- {
			if all[i].HandedAll && all[i].HandedTo == roleID {
				return all[i+1:], err
			}
		}
		return all, err
	})
}

func (c *Core) handOver(ctx context.Context, roleID string, h Handover, pick func(querier, *Handover) ([]Chat, error)) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		r, err := role(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if r.DeviceID != "" {
			return ErrElsewhere
		}
		all, err := pick(tx, &h)
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(m Chat) bool { return m.Call != "" }) // there is nothing in it to read
		if r.Removed || len(all) == 0 {
			return fmt.Errorf("hand over: %w", ErrInvalid)
		}
		h.PeerID, h.Note = all[0].PeerID, strings.TrimSpace(h.Note)
		var ids []string
		for _, m := range all {
			if m.PeerID != h.PeerID {
				return fmt.Errorf("messages of two conversations: %w", ErrInvalid)
			}
			h.Lines = append(h.Lines, HandoverLine{Mine: m.Mine, At: m.CreatedAt, Body: m.Body, Voice: m.Voice, Heard: m.Heard, File: m.File})
			ids = append(ids, m.ID)
		}
		if h.All {
			ids = ids[len(ids)-1:] // the last one carries the mark for all
		}
		id := newID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO handover (id, role_id, body, created_at) VALUES (?, ?, ?, ?)`, id, roleID, toJSON(h), c.now().UnixMilli()); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE chat SET handover = ? WHERE id IN (SELECT value FROM json_each(?))`, id, toJSON(ids))
		return err
	})
}

// handovers lists what waits for an agent of the role, in the form of messages.
func handovers(ctx context.Context, q querier, roleID string) ([]Message, error) {
	return list(ctx, q, func(scan func(...any) error) (Message, error) {
		m := Message{ToRole: roleID, Kind: FromChat, Status: Approved, Chat: &Handover{}}
		var body string
		var at int64
		if err := scan(&m.ID, &body, &at); err != nil {
			return m, err
		}
		m.CreatedAt = time.UnixMilli(at)
		return m, fromJSON(body, m.Chat)
	}, `SELECT id, body, created_at FROM handover WHERE role_id = ? AND NOT taken`, roleID)
}

// unclaimChat puts a handover back, and says whether id is one.
func unclaimChat(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	err := mustAffect(tx.ExecContext(ctx, `UPDATE session SET busy = 0, from_message = 0 WHERE id = (SELECT session FROM handover WHERE id = ? AND taken)`, id))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	err = mustAffect(tx.ExecContext(ctx, `UPDATE handover SET taken = 0, session = '' WHERE id = ? AND taken`, id))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
