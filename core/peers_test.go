package core_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// two is a channel between two Kandoos. carry plays the network.
type two struct {
	ali, sara         *core.Core
	aliRole, saraRole core.Role
	ch                string
}

func newTwo(t *testing.T) two {
	t.Helper()
	x := two{ali: open(t, t.TempDir()), sara: open(t, t.TempDir()), ch: "c1"}
	x.aliRole, x.saraRole = addRole(t, x.ali, "Backend"), addRole(t, x.sara, "Frontend")
	join := func(at *core.Core, mine core.Role, other *core.Core, theirs core.Role) {
		peer, err := other.Profile(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		remote, err := other.Introduce(t.Context(), theirs.ID)
		if err != nil {
			t.Fatal(err)
		}
		side, mb, err := at.Defaults(t.Context(), mine.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = at.OpenExternal(t.Context(), core.NewExternal{ID: x.ch, Peer: core.Peer{ID: peer.ID, BoxKey: peer.BoxKey, Name: "peer"}, Device: core.Device{ID: other.DeviceID()}, Remote: remote, Side: side, FileCapMB: mb})
		if err != nil {
			t.Fatal(err)
		}
	}
	join(x.ali, x.aliRole, x.sara, x.saraRole)
	join(x.sara, x.saraRole, x.ali, x.aliRole)
	return x
}

func (x two) carry(t *testing.T, from, to *core.Core) {
	t.Helper()
	out, err := from.Outbox(t.Context(), to.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range out {
		var file io.Reader
		if o.FilePath != "" {
			b, err := os.ReadFile(o.FilePath)
			if err != nil {
				t.Fatal(err)
			}
			file = bytes.NewReader(b)
		}
		if err := to.Receive(t.Context(), from.Identity().ID(), o.Envelope, file, ""); err != nil {
			t.Fatalf("%s: %v", o.Kind, err)
		}
		if err := from.Arrived(t.Context(), o.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func get(t *testing.T, c *core.Core, id string) core.Message {
	t.Helper()
	m, err := c.Message(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestExternalChannel_CarriesAQuestionItsStatusAndTheAnswer(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	q, err := x.sara.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.saraRole.ID, Kind: core.Question, Title: "Which path?"})
	if err != nil {
		t.Fatal(err)
	}
	if q.Status != core.Sent {
		t.Fatalf("want sent, got %s", q.Status)
	}
	x.carry(t, x.sara, x.ali)
	x.carry(t, x.ali, x.sara)
	if got := get(t, x.sara, q.ID).Status; got != core.Waiting {
		t.Errorf("sender after arrival: want waiting, got %s", got)
	}
	if _, err := x.ali.Approve(t.Context(), q.ID); err != nil {
		t.Fatal(err)
	}
	a, err := x.ali.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.aliRole.ID, Kind: core.Answer, Title: "v2", ReplyTo: q.ID})
	if err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.ali, x.sara)
	if got := get(t, x.sara, q.ID).Status; got != core.Done {
		t.Errorf("question after the answer: want done, got %s", got)
	}
	if got := get(t, x.sara, a.ID); got.ThreadID != q.ID || got.FromRole != x.aliRole.ID {
		t.Errorf("want the answer in thread %s from %s, got %+v", q.ID, x.aliRole.ID, got)
	}
}

func TestWipe_ClearsASentMessageOnceThePeerHasItAndThePeerStillDecides(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	q, err := x.sara.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.saraRole.ID, Kind: core.Question, Title: "Which path?"})
	if err != nil {
		t.Fatal(err)
	}
	wipe := func(c *core.Core, want int) {
		t.Helper()
		if n, err := c.Wipe(t.Context(), []string{q.ID}); err != nil || n != want {
			t.Errorf("want %d cleared, got %d, %v", want, n, err)
		}
	}
	wipe(x.sara, 0) // it has not left yet
	x.carry(t, x.sara, x.ali)
	x.carry(t, x.ali, x.sara)
	wipe(x.ali, 0) // it waits for this user
	wipe(x.sara, 1)
	if _, err := x.ali.Approve(t.Context(), q.ID); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.ali, x.sara)
	if got := get(t, x.ali, q.ID).Title; got != "Which path?" {
		t.Errorf("want the copy of the peer untouched, got title %q", got)
	}
	if got := get(t, x.sara, q.ID); !got.Wiped || got.Status != core.Approved {
		t.Errorf("want it cleared and approved, got wiped %v, %s", got.Wiped, got.Status)
	}
}

func TestExternalChannel_DeliversAFileAndRefusesOneOutsideTheRole(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	want := []byte("a screenshot")
	if err := os.WriteFile(filepath.Join(x.saraRole.Folder, "shot.png"), want, 0o600); err != nil {
		t.Fatal(err)
	}
	send := func(path string) (core.Message, error) {
		return x.sara.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.saraRole.ID, Kind: core.Notice, Title: "look", Files: []string{path}})
	}
	m, err := send("shot.png")
	if err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.sara, x.ali)
	files := get(t, x.ali, m.ID).Files
	if len(files) != 1 || files[0].Name != "shot.png" || !files[0].Here {
		t.Fatalf("want shot.png here, got %+v", files)
	}
	got, err := os.ReadFile(x.ali.FilePath(files[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("want %q, got %q", want, got)
	}

	secret := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(secret, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(x.saraRole.Folder, "innocent.txt")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{secret, "../" + filepath.Base(secret), "innocent.txt"} {
		if _, err := send(path); err == nil {
			t.Errorf("attach %s: want an error, got nil", path)
		}
	}
}

func TestReceive_TakesNothingFromAStrangerAndNothingTwice(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	if _, err := x.sara.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.saraRole.ID, Kind: core.Notice, Title: "hi"}); err != nil {
		t.Fatal(err)
	}
	out, err := x.sara.Outbox(t.Context(), x.ali.DeviceID())
	if err != nil || len(out) != 1 {
		t.Fatalf("want one envelope, got %d, %v", len(out), err)
	}
	if err := x.ali.Receive(t.Context(), "stranger", out[0].Envelope, nil, ""); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("stranger: want ErrNotAllowed, got %v", err)
	}
	for range 2 {
		if err := x.ali.Receive(t.Context(), x.sara.Identity().ID(), out[0].Envelope, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	all, err := x.ali.Messages(t.Context())
	if err != nil || len(all) != 1 {
		t.Errorf("want one message, got %d, %v", len(all), err)
	}
}

func TestBlock_ClosesTheChannelOnBothEndsAndRefusesANewOne(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	sara := x.sara.Identity().ID()
	if err := x.ali.Block(t.Context(), sara, true); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.ali, x.sara)
	ch, err := x.sara.Channel(t.Context(), x.ch)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Open {
		t.Error("want the channel closed at the other end too")
	}
	_, err = x.ali.OpenExternal(t.Context(), core.NewExternal{ID: "c2", Peer: core.Peer{ID: sara, BoxKey: "x"}, Device: core.Device{ID: "d"}, Remote: core.Remote{RoleID: "r"},
		Side: core.Side{RoleID: x.aliRole.ID}, FileCapMB: 1})
	if !errors.Is(err, core.ErrBlocked) {
		t.Errorf("want ErrBlocked, got %v", err)
	}
}

func TestFileCap_ChangesOnlyAfterTheOtherEndAgrees(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	cap := func(c *core.Core) int {
		ch, err := c.Channel(t.Context(), x.ch)
		if err != nil {
			t.Fatal(err)
		}
		return ch.FileCapMB
	}
	if err := x.ali.AskFileCap(t.Context(), x.ch, 80); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.ali, x.sara)
	if a, s := cap(x.ali), cap(x.sara); a != 50 || s != 50 {
		t.Fatalf("before the answer: want 50 and 50, got %d and %d", a, s)
	}
	if err := x.sara.AnswerFileCap(t.Context(), x.ch, true); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.sara, x.ali)
	if a, s := cap(x.ali), cap(x.sara); a != 80 || s != 80 {
		t.Errorf("after the answer: want 80 and 80, got %d and %d", a, s)
	}
}
