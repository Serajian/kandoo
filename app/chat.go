package app

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/Serajian/kandoo/core"
)

// chatPicture is how large a picture of a chat may be to show it in the page.
const chatPicture = 10 << 20

// lookAtChat says which conversation is in front of the user, "" for none. What
// is in it counts as seen, and what comes in needs no notification.
func (a *App) lookAtChat(ctx context.Context, in byID) error {
	a.mu.Lock()
	a.reading = in.ID
	a.mu.Unlock()
	return a.core.SeeChat(ctx, in.ID)
}

// ChatTalk is a conversation as the page shows it.
type ChatTalk struct {
	Messages []core.Chat
	Topics   []core.ChatTopic
}

func (a *App) chatTalk(ctx context.Context, peerID string) (t ChatTalk, err error) {
	if t.Messages, err = a.core.Chats(ctx, peerID); err != nil {
		return t, err
	}
	t.Topics, err = a.core.Topics(ctx, peerID)
	return t, err
}

// Media is a picture or a recording for the page to show.
type Media struct {
	Type string
	Data []byte
}

func (a *App) chatMedia(ctx context.Context, in byID) (any, error) {
	f, err := a.core.ChatFile(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if !f.Here {
		return nil, fmt.Errorf("%s: %w", f.Name, core.ErrNotFound)
	}
	if f.Size > chatPicture {
		return nil, core.ErrTooBig
	}
	return media(a.core.FilePath(f.ID))
}

func media(path string) (any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	kind := mediaType(b)
	if kind == "" {
		return nil, fmt.Errorf("neither a picture nor a recording: %w", core.ErrInvalid)
	}
	return Media{Type: kind, Data: b}, nil
}

// mediaType goes by what is in a file, not by the name that somebody gave it. It
// knows only what is safe to show.
func mediaType(b []byte) string {
	if len(b) >= 12 && string(b[4:8]) == "ftyp" {
		if slices.Contains([]string{"heic", "heix", "mif1"}, string(b[8:12])) {
			return "image/heic"
		}
		return "audio/mp4"
	}
	switch kind := http.DetectContentType(b[:min(len(b), 512)]); kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return kind
	case "video/webm":
		return "audio/webm"
	}
	if bytes.HasPrefix(b, []byte("OggS")) {
		return "audio/ogg"
	}
	return ""
}

func (a *App) showChatFile(ctx context.Context, in byID) error {
	f, err := a.core.ChatFile(ctx, in.ID)
	if err != nil {
		return err
	}
	path, err := a.core.NamedFile(f)
	if err != nil {
		return err
	}
	return a.Shell.Reveal(path)
}

// lookCall tells that somebody calls, as long as they do.
func (n *notifier) lookCall(in news) (notes []Note, gone []string) {
	id := ""
	if in.call.rings() && !in.held[core.SnoozeAll] && on(in.settings, "notify_mac") {
		id = in.call.ID
	}
	if id == n.rang {
		return nil, nil
	}
	if n.rang != "" {
		gone = append(gone, "call:"+n.rang)
		if in.over.ID == n.rang && in.over.Missed {
			n.missed = in.over.PeerID
		}
	}
	if n.rang = id; id != "" {
		n.missed = ""
		body := in.names.say("تماس صوتی", "Voice call")
		if in.call.Video {
			body = in.names.say("تماس تصویری", "Video call")
		}
		notes = append(notes, Note{ID: "call:" + id, Title: in.names.say("%s زنگ می‌زند", "%s is calling", in.caller()), Body: body, Page: "chat:" + in.call.PeerID})
	}
	return notes, gone
}

// lookVoice tells that the microphone went away in a call, until it is back.
func (n *notifier) lookVoice(in news) (notes []Note, gone []string) {
	note := Note{}
	if in.call != nil && in.call.Unheard != "" && !in.held[core.SnoozeAll] && on(in.settings, "notify_mac") {
		note = Note{ID: "unheard:" + in.call.ID, Title: in.names.say("صدایت به %s نمی‌رسد", "%s does not hear you", in.caller()), Page: "chat:" + in.call.PeerID}
		note.Body = in.names.say("میکروفون قطع شد. کندو را باز کن تا دوباره وصل شود.", "The microphone went away. Open Kandoo to connect it again.")
		if in.call.Unheard == micNone {
			note.Body = in.names.say("هیچ میکروفونی وصل نیست. یکی را وصل کن.", "No microphone is connected. Connect one.")
		}
	}
	if note == n.deaf {
		return nil, nil
	}
	if n.deaf.ID != "" {
		gone = append(gone, n.deaf.ID)
	}
	if n.deaf = note; note.ID != "" {
		notes = append(notes, note)
	}
	return notes, gone
}

// lookChats tells once for each person who wrote, and never what they wrote.
func (n *notifier) lookChats(in news, first bool) (notes []Note, gone []string) {
	if n.unread == nil {
		n.unread = map[string]int{}
	}
	for _, r := range in.chats {
		id, before := "chat:"+r.PeerID, n.unread[r.PeerID]
		if r.Unread == 0 && before > 0 {
			gone = append(gone, id)
		}
		// After a snooze the ones that came meanwhile are told too.
		if in.held[core.SnoozeAll] && r.Unread > before {
			continue
		}
		n.unread[r.PeerID] = r.Unread
		if first || r.Unread <= before || r.PeerID == in.reading || !on(in.settings, "notify_mac") || !on(in.settings, "chat_notify") {
			continue
		}
		body, told := in.names.say("پیام تازه در گفتگو", "New message in your chat"), false
		if r.Last != nil && r.Last.Call != "" {
			body = in.names.say("تماس بی‌پاسخ", "Missed call")
			if told = n.missed == r.PeerID; told { // the phones know from the ring
				n.missed = ""
			}
		} else if r.Unread > 1 {
			body = in.names.say("%d پیام تازه در گفتگو", "%d new messages in your chat", r.Unread)
		}
		notes = append(notes, Note{ID: id, Title: strings.TrimSpace(in.names.peers[r.PeerID].Name), Body: body, Page: id, Phone: !told})
	}
	return notes, gone
}
