package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// chatting is two people who have a channel and both know the chat.
func chatting(t *testing.T) two {
	t.Helper()
	x := newTwo(t)
	for at, other := range map[*core.Core]*core.Core{x.ali: x.sara, x.sara: x.ali} {
		if err := at.SawDevice(t.Context(), other.DeviceID(), "test", core.ProtocolTopics, ""); err != nil {
			t.Fatal(err)
		}
	}
	return x
}

func say(t *testing.T, from, to *core.Core, n core.NewChat) core.Chat {
	t.Helper()
	n.PeerID = to.Identity().ID()
	m, err := from.SendChat(t.Context(), n)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func talk(t *testing.T, at, with *core.Core) []core.Chat {
	t.Helper()
	all, err := at.Chats(t.Context(), with.Identity().ID())
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func room(t *testing.T, at *core.Core) core.ChatRoom {
	t.Helper()
	all, err := at.ChatRooms(t.Context())
	if err != nil || len(all) != 1 {
		t.Fatalf("want one conversation, got %v, %v", all, err)
	}
	return all[0]
}

func TestChat_TellsTheSenderWhenAMessageArrivedAndWhenItWasSeen(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	first := say(t, x.sara, x.ali, core.NewChat{Body: "hello"})
	x.carry(t, x.sara, x.ali)
	x.carry(t, x.ali, x.sara)
	if got := talk(t, x.sara, x.ali)[0].Status; got != core.ChatArrived {
		t.Errorf("want arrived, got %s", got)
	}
	if got := room(t, x.ali); got.Unread != 1 || got.Last.Body != "hello" {
		t.Errorf("want one unread hello, got %+v", got)
	}
	if err := x.ali.SeeChat(t.Context(), x.sara.Identity().ID()); err != nil {
		t.Fatal(err)
	}
	say(t, x.ali, x.sara, core.NewChat{Body: "hi", ReplyTo: first.ID})
	x.carry(t, x.ali, x.sara)
	got := talk(t, x.sara, x.ali)
	if len(got) != 2 || got[0].Status != core.ChatSeen || got[1].ReplyTo != first.ID || got[1].Mine {
		t.Errorf("want hello seen and hi as its reply, got %+v", got)
	}
}

func TestSeeChat_KeepsItToItselfWhenTheUserWantsThat(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	if err := x.ali.SetSetting(t.Context(), core.SettingChatSeen, "0"); err != nil {
		t.Fatal(err)
	}
	say(t, x.sara, x.ali, core.NewChat{Body: "hello"})
	x.carry(t, x.sara, x.ali)
	if err := x.ali.SeeChat(t.Context(), x.sara.Identity().ID()); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.ali, x.sara)
	if got := talk(t, x.sara, x.ali)[0].Status; got != core.ChatArrived {
		t.Errorf("sender: want arrived, got %s", got)
	}
	if got := room(t, x.ali).Unread; got != 0 {
		t.Errorf("reader: want nothing unread, got %d", got)
	}
}

func TestSeeChat_SendsNothingWhenOnlyAMissedCallIsUnread(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	peer := x.ali.Identity().ID()
	if err := x.sara.NoteCall(t.Context(), peer, core.VoiceCall, false, 0, true); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.SeeChat(t.Context(), peer); err != nil {
		t.Fatal(err)
	}
	if got := room(t, x.sara).Unread; got != 0 {
		t.Errorf("want nothing unread, got %d", got)
	}
	if out, err := x.sara.Outbox(t.Context(), x.ali.DeviceID()); err != nil || len(out) != 0 {
		t.Errorf("want nothing to send, got %+v, %v", out, err)
	}
}

func TestChat_WaitsForAPeerWhoseKandooDoesNotKnowIt(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	say(t, x.sara, x.ali, core.NewChat{Body: "hello"})
	x.carry(t, x.sara, x.ali)
	if got := talk(t, x.ali, x.sara); len(got) != 0 {
		t.Fatalf("an old Kandoo got %+v", got)
	}
	if !room(t, x.sara).Old {
		t.Error("want the user to see that the other Kandoo is too old")
	}
	if err := x.sara.SawDevice(t.Context(), x.ali.DeviceID(), "new", core.ProtocolChat, ""); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.sara, x.ali)
	if got := talk(t, x.ali, x.sara); len(got) != 1 {
		t.Errorf("after the update: want the message, got %+v", got)
	}
}

func TestChat_CarriesAFileAndARecording(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	path := filepath.Join(t.TempDir(), "order.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	say(t, x.sara, x.ali, core.NewChat{File: path})
	say(t, x.sara, x.ali, core.NewChat{Sound: []byte("sound"), Voice: 3})
	x.carry(t, x.sara, x.ali)
	got := talk(t, x.ali, x.sara)
	if len(got) != 2 || got[0].File.Name != "order.json" || got[1].Voice != 3 {
		t.Fatalf("want a file and a recording, got %+v", got)
	}
	for i, want := range []string{"{}", "sound"} {
		if b, err := os.ReadFile(x.ali.FilePath(got[i].File.ID)); err != nil || string(b) != want {
			t.Errorf("want %q, got %q, %v", want, b, err)
		}
	}
}

func TestHearChat_KeepsTheTextOfARecordingOnlyHere(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	voice := say(t, x.sara, x.ali, core.NewChat{Sound: []byte("sound"), Voice: 3})
	text := say(t, x.sara, x.ali, core.NewChat{Body: "hello"})
	x.carry(t, x.sara, x.ali)
	if err := x.ali.HearChat(t.Context(), voice.ID, " add the field "); err != nil {
		t.Fatal(err)
	}
	if got := talk(t, x.ali, x.sara); got[0].Heard != "add the field" || got[1].Heard != "" {
		t.Errorf("want the text on the recording, got %+v", got)
	}
	if got := talk(t, x.sara, x.ali); got[0].Heard != "" {
		t.Errorf("want nothing at the sender, got %q", got[0].Heard)
	}
	if err := x.ali.HearChat(t.Context(), text.ID, "x"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a written message: want ErrNotFound, got %v", err)
	}
	if err := x.ali.HearChat(t.Context(), voice.ID, " "); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("no text: want ErrInvalid, got %v", err)
	}
}

func TestSendChat_RefusesWhatCannotGoOut(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	ali := x.ali.Identity().ID()
	for name, tc := range map[string]struct {
		in   core.NewChat
		want error
	}{
		"nothing in it":              {core.NewChat{PeerID: ali, Body: "  "}, core.ErrInvalid},
		"a stranger":                 {core.NewChat{PeerID: "nobody", Body: "x"}, core.ErrClosed},
		"a reply to nothing":         {core.NewChat{PeerID: ali, Body: "x", ReplyTo: "none"}, core.ErrNotFound},
		"a recording without length": {core.NewChat{PeerID: ali, Sound: []byte("x")}, core.ErrInvalid},
		"a recording too long":       {core.NewChat{PeerID: ali, Sound: []byte("x"), Voice: 3600}, core.ErrInvalid},
		"a folder":                   {core.NewChat{PeerID: ali, File: t.TempDir()}, core.ErrInvalid},
	} {
		if _, err := x.sara.SendChat(t.Context(), tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: want %v, got %v", name, tc.want, err)
		}
	}
	if got := talk(t, x.sara, x.ali); len(got) != 0 {
		t.Errorf("want nothing stored, got %+v", got)
	}
}

func TestChat_EndsWithABlockAndOutlivesAClosedChannel(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	say(t, x.sara, x.ali, core.NewChat{Body: "before"})
	if err := x.sara.CloseChannel(t.Context(), x.ch, true); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.sara, x.ali)
	if got := talk(t, x.ali, x.sara); len(got) != 1 {
		t.Errorf("written before the channel closed: want it to arrive, got %+v", got)
	}
	if got := room(t, x.sara); got.Open {
		t.Error("want no way to write without a channel")
	}

	x = chatting(t)
	say(t, x.sara, x.ali, core.NewChat{Body: "to somebody who blocks"})
	if err := x.ali.Block(t.Context(), x.sara.Identity().ID(), true); err != nil {
		t.Fatal(err)
	}
	out, err := x.sara.Outbox(t.Context(), x.ali.DeviceID())
	if err != nil || len(out) != 1 {
		t.Fatalf("want one envelope, got %v, %v", out, err)
	}
	if err := x.ali.Receive(t.Context(), x.sara.Identity().ID(), out[0].Envelope, nil, ""); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("want a refusal, got %v", err)
	}
	if err := x.sara.Refused(t.Context(), out[0].ID, "no"); err != nil {
		t.Fatal(err)
	}
	if got := talk(t, x.sara, x.ali)[0].Status; got != core.ChatFailed {
		t.Errorf("sender: want failed, got %s", got)
	}
}

func TestWipeChats_ClearsOnlyHereAndLeavesWhatHasNotLeft(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	say(t, x.sara, x.ali, core.NewChat{Body: "text"})
	voice := say(t, x.sara, x.ali, core.NewChat{Sound: []byte("sound"), Voice: 3})
	x.carry(t, x.sara, x.ali)
	say(t, x.sara, x.ali, core.NewChat{Body: "still here"})

	wipe := func(w core.ChatWipe, want int) {
		t.Helper()
		if n, err := x.sara.WipeChats(t.Context(), w); err != nil || n.Messages != want {
			t.Fatalf("%+v: want %d cleared, got %+v, %v", w, want, n, err)
		}
	}
	wipe(core.ChatWipe{Before: time.Now().Add(-time.Hour)}, 0)
	wipe(core.ChatWipe{Dry: true}, 2)
	wipe(core.ChatWipe{FilesOnly: true}, 1)
	if _, err := os.Stat(x.sara.FilePath(voice.File.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("want the recording gone, got %v", err)
	}
	if got := talk(t, x.sara, x.ali); len(got) != 3 {
		t.Errorf("files only: want all messages kept, got %+v", got)
	}
	wipe(core.ChatWipe{PeerID: x.ali.Identity().ID()}, 2)
	if got := talk(t, x.sara, x.ali); len(got) != 1 || got[0].Body != "still here" {
		t.Errorf("want only what waits, got %+v", got)
	}
	if got := talk(t, x.ali, x.sara); len(got) != 2 || !got[1].File.Here {
		t.Errorf("the peer: want everything kept, got %+v", got)
	}
}

func TestHandOver_IsATurnOfTheUserWhoseEndIsTold(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	a := say(t, x.sara, x.ali, core.NewChat{Body: "one"})
	if err := x.sara.HandOver(t.Context(), x.saraRole.ID, "do it", []string{a.ID}); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.StartSession(t.Context(), core.Session{ID: "s", RoleID: x.saraRole.ID, Agent: core.Claude}); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.Claim(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.SessionIdle(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if got := ownDone(t, x.sara); len(got) != 1 {
		t.Errorf("told %q, want one turn", got)
	}
}

func TestHandOver_ReachesASessionOnceInTheOrderOfTheChat(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	a := say(t, x.sara, x.ali, core.NewChat{Body: "one"})
	b := say(t, x.sara, x.ali, core.NewChat{Body: "two"})
	if err := x.sara.HandOver(t.Context(), x.saraRole.ID, "do it", []string{b.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if n, err := x.sara.Ready(t.Context(), x.saraRole.ID); err != nil || n != 1 {
		t.Fatalf("want one thing ready, got %d, %v", n, err)
	}
	if err := x.sara.StartSession(t.Context(), core.Session{ID: "s", RoleID: x.saraRole.ID, Agent: core.Claude}); err != nil {
		t.Fatal(err)
	}
	for range 2 { // what could not be handed over comes again
		m, err := x.sara.Claim(t.Context(), "s")
		if err != nil {
			t.Fatal(err)
		}
		if h := m.Chat; h == nil || h.Note != "do it" || len(h.Lines) != 2 || h.Lines[0].Body != "one" {
			t.Fatalf("want both lines in order, got %+v", h)
		}
		if got := talk(t, x.sara, x.ali)[0]; got.HandedTo != x.saraRole.ID || !got.Taken {
			t.Errorf("want the chat to show who has it, got %+v", got)
		}
		if err := x.sara.Unclaim(t.Context(), m.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := x.sara.Claim(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.Claim(t.Context(), "s"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing more, got %v", err)
	}
	if msgs, err := x.sara.Messages(t.Context()); err != nil || len(msgs) != 0 {
		t.Errorf("want no message between roles, got %v, %v", msgs, err)
	}
}

func TestHandOverAll_GivesTheWholeChatAndMarksOnlyItsLastMessage(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	peer := x.ali.Identity().ID()
	if err := x.sara.HandOverAll(t.Context(), x.saraRole.ID, "", peer, false); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("an empty chat: want ErrInvalid, got %v", err)
	}
	say(t, x.sara, x.ali, core.NewChat{Body: "one"})
	say(t, x.ali, x.sara, core.NewChat{Body: "two"})
	x.carry(t, x.sara, x.ali)
	x.carry(t, x.ali, x.sara)
	if err := x.sara.HandOverAll(t.Context(), x.saraRole.ID, "read it", peer, false); err != nil {
		t.Fatal(err)
	}
	if got := talk(t, x.sara, x.ali); len(got) != 2 || got[0].HandedTo != "" || got[1].HandedTo != x.saraRole.ID || !got[1].HandedAll {
		t.Errorf("want the mark on the last message only, got %+v", got)
	}
	if err := x.sara.StartSession(t.Context(), core.Session{ID: "s", RoleID: x.saraRole.ID, Agent: core.Claude}); err != nil {
		t.Fatal(err)
	}
	m, err := x.sara.Claim(t.Context(), "s")
	if err != nil {
		t.Fatal(err)
	}
	if h := m.Chat; h == nil || !h.All || len(h.Lines) != 2 || !h.Lines[0].Mine || h.Lines[1].Mine {
		t.Fatalf("want both sides of the chat, got %+v", h)
	}

	path, err := x.sara.HandoverFile(m.ID, "text")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.WipeChats(t.Context(), core.ChatWipe{PeerID: peer}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("want the text gone with the chat, got %v", err)
	}
}

func TestNoteCall_CountsAMissedCallAndKeepsCallsOutOfTopicsAndHandovers(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	peer := x.ali.Identity().ID()
	first := say(t, x.sara, x.ali, core.NewChat{Body: "hello"})
	for _, c := range []struct {
		kind   core.Call
		talked time.Duration
		missed bool
	}{{core.VideoCall, 90 * time.Second, false}, {core.VoiceCall, 0, true}} {
		if err := x.sara.NoteCall(t.Context(), peer, c.kind, false, c.talked, c.missed); err != nil {
			t.Fatal(err)
		}
	}
	all := talk(t, x.sara, x.ali)
	if len(all) != 3 || all[1].Call != core.VideoCall || all[1].CallSecs != 90 || all[2].Call != core.VoiceCall || all[2].CallSecs != 0 {
		t.Fatalf("want a video call of 90 seconds and a missed voice call, got %+v", all)
	}
	if got := room(t, x.sara); got.Unread != 1 || got.Calls {
		t.Errorf("want one unread and no calls with an old Kandoo, got %+v", got)
	}
	if err := x.sara.StartTopic(t.Context(), core.NewChatTopic{PeerID: peer, Name: "x", From: all[1].ID}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("topic from a call: want %v, got %v", core.ErrNotFound, err)
	}
	if err := x.sara.StartTopic(t.Context(), core.NewChatTopic{PeerID: peer, Name: "x", From: first.ID}); err != nil {
		t.Fatal(err)
	}
	if ts, err := x.sara.Topics(t.Context(), peer); err != nil || len(ts) != 1 || ts[0].Count != 1 {
		t.Errorf("want a topic with the one message, got %+v, %v", ts, err)
	}
	if err := x.sara.HandOver(t.Context(), x.saraRole.ID, "", []string{all[1].ID}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("hand over a call: want %v, got %v", core.ErrInvalid, err)
	}
}
