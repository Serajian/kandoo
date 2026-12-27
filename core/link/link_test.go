package link_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/link"
	"github.com/Serajian/kandoo/core/secrets"
)

// local is a network on this computer. A Kandoo keeps its address when it is
// started again.
type local struct {
	mu   sync.Mutex
	addr string
}

func (l *local) Node() string { l.mu.Lock(); defer l.mu.Unlock(); return l.addr }

func (l *local) Listen(ctx context.Context) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, "tcp", l.Node())
}

func (l *local) Dial(ctx context.Context, node string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", node)
}

type kandoo struct {
	core *core.Core
	role core.Role
	net  *local
	hub  *link.Hub
	stop func()
}

func newKandoo(t *testing.T, name string) *kandoo {
	t.Helper()
	c, err := core.Open(t.Context(), t.TempDir(), &secrets.Memory{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.SetProfile(t.Context(), name, "", ""); err != nil {
		t.Fatal(err)
	}
	p, err := c.AddProject(t.Context(), "Store", "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.AddRole(t.Context(), core.NewRole{ProjectID: p.ID, Name: name + "'s role", Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	k := &kandoo{core: c, role: r, net: &local{addr: ln.Addr().String()}, stop: func() {}}
	k.start(t)
	return k
}

func (k *kandoo) start(t *testing.T) {
	k.hub = link.NewHub(k.core, k.net, "test", slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); k.hub.Run(ctx) }()
	k.stop = sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(k.stop)
}

func (k *kandoo) side(t *testing.T) core.Side {
	t.Helper()
	s, _, err := k.core.Defaults(t.Context(), k.role.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (k *kandoo) invite(t *testing.T) link.Invite {
	t.Helper()
	i, err := k.hub.NewInvite(t.Context(), k.side(t), 20, "", false)
	if err != nil {
		t.Fatal(err)
	}
	// Through the link, the way it really travels.
	if i, err = link.ParseInvite(i.Link()); err != nil {
		t.Fatal(err)
	}
	return i
}

// join opens a channel: ali invites, sara accepts, so only sara can dial.
func join(t *testing.T, ali, sara *kandoo) core.Channel {
	t.Helper()
	ch, err := sara.hub.Accept(t.Context(), ali.invite(t), sara.side(t))
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

func (k *kandoo) status(id string) core.Status {
	m, err := k.core.Message(context.Background(), id)
	if err != nil {
		return ""
	}
	return m.Status
}

func (k *kandoo) send(t *testing.T, ch string, title string, files ...string) core.Message {
	t.Helper()
	m, err := k.core.Send(t.Context(), core.NewMessage{ChannelID: ch, FromRole: k.role.ID, Kind: core.Question, Title: title, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestInvite_OpensAChannelThatCarriesMessagesBothWays(t *testing.T) {
	t.Parallel()
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	ch := join(t, ali, sara)
	if ch.Remote.Role != "Ali's role" || ch.FileCapMB != 20 {
		t.Errorf("want Ali's role with 20 MB, got %+v", ch)
	}
	want := bytes.Repeat([]byte("picture "), 200_000)
	if err := os.WriteFile(filepath.Join(sara.role.Folder, "a.png"), want, 0o600); err != nil {
		t.Fatal(err)
	}
	q := sara.send(t, ch.ID, "Which path?", "a.png")
	eventually(t, "the question waits at Ali", func() bool { return ali.status(q.ID) == core.Waiting })
	eventually(t, "Sara sees that", func() bool { return sara.status(q.ID) == core.Waiting })
	m, err := ali.core.Message(t.Context(), q.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(ali.core.FilePath(m.Files[0].ID)); err != nil || !bytes.Equal(got, want) {
		t.Errorf("want the file as it was sent, got %d bytes, %v", len(got), err)
	}
	back := ali.send(t, ch.ID, "Why?")
	eventually(t, "Ali's message arrives though Ali cannot dial", func() bool { return sara.status(back.ID) == core.Waiting })
	if p, err := ali.core.Peer(t.Context(), sara.core.Identity().ID()); err != nil || p.Name != "Sara" {
		t.Errorf("want Sara known by name, got %+v, %v", p, err)
	}
}

func TestHub_KeepsMessagesForAKandooThatIsClosed(t *testing.T) {
	t.Parallel()
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	ch := join(t, ali, sara)
	online := func(k, other *kandoo) bool { return k.hub.Online(other.core.DeviceID()) }
	eventually(t, "both are online", func() bool { return online(ali, sara) && online(sara, ali) })
	sara.stop()
	eventually(t, "Ali sees Sara go", func() bool { return !online(ali, sara) })
	m := ali.send(t, ch.ID, "Are you there?")
	if got := ali.status(m.ID); got != core.Sent {
		t.Fatalf("want sent, got %s", got)
	}
	sara.start(t)
	eventually(t, "the message arrives", func() bool { return sara.status(m.ID) == core.Waiting })
}

func TestInvite_WorksForOnePersonOnly(t *testing.T) {
	t.Parallel()
	ali, sara, eve := newKandoo(t, "Ali"), newKandoo(t, "Sara"), newKandoo(t, "Eve")
	i := ali.invite(t)
	for range 2 { // the answer may have been lost, so the same person may repeat it
		if _, err := sara.hub.Accept(t.Context(), i, sara.side(t)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := eve.hub.Accept(t.Context(), i, eve.side(t)); !errors.Is(err, link.ErrInvite) {
		t.Errorf("used invite: want ErrInvite, got %v", err)
	}
	i.Code = "guess"
	if _, err := eve.hub.Accept(t.Context(), i, eve.side(t)); !errors.Is(err, link.ErrInvite) {
		t.Errorf("guessed code: want ErrInvite, got %v", err)
	}
	if err := ali.core.Block(t.Context(), sara.core.Identity().ID(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := sara.hub.Accept(t.Context(), ali.invite(t), sara.side(t)); !errors.Is(err, core.ErrBlocked) {
		t.Errorf("blocked person: want ErrBlocked, got %v", err)
	}
	if chs, err := ali.core.Channels(t.Context()); err != nil || len(chs) != 1 {
		t.Errorf("want one channel, got %d, %v", len(chs), err)
	}
}

func TestAccept_RefusesSomebodyElseAtTheAddress(t *testing.T) {
	t.Parallel()
	ali, sara, eve := newKandoo(t, "Ali"), newKandoo(t, "Sara"), newKandoo(t, "Eve")
	i := ali.invite(t)
	i.Node = eve.net.Node()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := sara.hub.Accept(ctx, i, sara.side(t)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("want no channel within the time, got %v", err)
	}
}

func TestHub_KeepsOneConnectionWhenBothCanDial(t *testing.T) {
	t.Parallel()
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	ch := join(t, ali, sara)
	join(t, sara, ali)
	var last core.Message
	for range 20 {
		last = ali.send(t, ch.ID, "again")
		sara.send(t, ch.ID, "again")
	}
	eventually(t, "all messages arrive", func() bool { return sara.status(last.ID) == core.Waiting })
	eventually(t, "both stay online", func() bool {
		return ali.hub.Online(sara.core.DeviceID()) && sara.hub.Online(ali.core.DeviceID())
	})
}

func TestHub_TellsAStrangerNothing(t *testing.T) {
	t.Parallel()
	ali := newKandoo(t, "Ali")
	c, err := tls.Dial("tcp", ali.net.Node(), &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if n, err := c.Read(make([]byte, 1)); err == nil {
		t.Errorf("without a key: want the connection refused, got %d bytes", n)
	}
}

func TestParseInvite_RefusesAForeignShareLink(t *testing.T) {
	t.Parallel()
	ali := newKandoo(t, "Ali")
	i, err := ali.hub.NewInvite(t.Context(), ali.side(t), 20, "https://login.tailscale.com.evil.example/x", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := link.ParseInvite(i.Link()); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("want ErrInvalid, got %v", err)
	}
}
