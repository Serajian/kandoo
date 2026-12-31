package link_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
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
	old := k.hub
	k.hub = link.NewHub(k.core, k.net, "test", slog.New(slog.DiscardHandler))
	if old != nil {
		k.hub.Handle = old.Handle
	}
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

func TestSettled_IsTrueOnceTheNewsOfTheOthersAreIn(t *testing.T) {
	t.Parallel()
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	ch := join(t, ali, sara)
	settled := func(gone bool) bool {
		ok, err := sara.hub.Settled(t.Context(), gone)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	sara.stop()
	m := ali.send(t, ch.ID, "while you were away")

	sara.start(t)
	if settled(false) {
		t.Error("settled before ali was reached")
	}
	eventually(t, "settled", func() bool { return settled(false) })
	if sara.status(m.ID) == "" {
		t.Error("settled without the message that waited")
	}

	ali.stop()
	eventually(t, "ali is off", func() bool { return !sara.hub.Online(ali.core.DeviceID()) })
	if settled(false) || !settled(true) {
		t.Errorf("ali is off: settled = %v, and %v without those who are gone, want false and true", settled(false), settled(true))
	}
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

func TestHub_CarriesAChatWithItsFile(t *testing.T) {
	t.Parallel()
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	join(t, ali, sara)
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	me := sara.core.Identity().ID()
	if _, err := sara.core.SendChat(t.Context(), core.NewChat{PeerID: ali.core.Identity().ID(), Body: "look", File: path}); err != nil {
		t.Fatal(err)
	}
	var got []core.Chat
	eventually(t, "the chat arrives", func() bool {
		got, _ = ali.core.Chats(t.Context(), me)
		return len(got) == 1
	})
	if b, err := os.ReadFile(ali.core.FilePath(got[0].File.ID)); err != nil || string(b) != "hello" {
		t.Errorf("want the file, got %q, %v", b, err)
	}
	eventually(t, "the sender learns of it", func() bool {
		all, _ := sara.core.Chats(t.Context(), ali.core.Identity().ID())
		return len(all) == 1 && all[0].Status == core.ChatArrived
	})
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
	var c *tls.Conn
	eventually(t, "Ali listens", func() (ok bool) {
		var err error
		c, err = tls.Dial("tcp", ali.net.Node(), &tls.Config{InsecureSkipVerify: true})
		return err == nil
	})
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

// joined returns two devices of Ali.
func joined(t *testing.T) (first, second *kandoo) {
	t.Helper()
	first, second = newKandoo(t, "Ali"), newKandoo(t, "nobody")
	for _, k := range []*kandoo{first, second} {
		k.hub.Handle = func(ctx context.Context, method string, args json.RawMessage) (any, error) {
			var id string
			if err := json.Unmarshal(args, &id); err != nil {
				return nil, err
			}
			return k.core.Approve(core.OnDevice(ctx, "other"), id)
		}
	}
	l, err := first.hub.NewDeviceLink()
	if err != nil {
		t.Fatal(err)
	}
	if err := second.hub.Join(t.Context(), l); err != nil {
		t.Fatal(err)
	}
	if err := second.hub.Join(t.Context(), l); err == nil {
		t.Error("second use of the link: want an error, got nil")
	}
	eventually(t, "both devices are connected", func() bool {
		return first.hub.Online(second.core.DeviceID()) && second.hub.Online(first.core.DeviceID())
	})
	return first, second
}

func TestJoin_ShowsMessagesOnBothDevicesAndDecidesFromEither(t *testing.T) {
	t.Parallel()
	mac, laptop := joined(t)
	if p, err := laptop.core.Profile(t.Context()); err != nil || p.Name != "Ali" || p.ID != mac.core.Identity().ID() {
		t.Fatalf("want the profile of Ali, got %+v, %v", p, err)
	}
	sara := newKandoo(t, "Sara")
	ch := join(t, mac, sara)
	m := sara.send(t, ch.ID, "Which path?")
	eventually(t, "the message is on both devices", func() bool {
		return mac.status(m.ID) == core.Waiting && laptop.status(m.ID) == core.Waiting
	})
	if owner, err := laptop.core.OwnerOf(t.Context(), m.ID); err != nil || owner != mac.core.DeviceID() {
		t.Errorf("want it owned by the Mac, got %q, %v", owner, err)
	}
	if _, err := laptop.core.Approve(t.Context(), m.ID); !errors.Is(err, core.ErrElsewhere) {
		t.Errorf("approve a copy: want ErrElsewhere, got %v", err)
	}
	args, err := json.Marshal(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := laptop.hub.Call(t.Context(), mac.core.DeviceID(), "approve", args); err != nil {
		t.Fatal(err)
	}
	for name, k := range map[string]*kandoo{"mac": mac, "laptop": laptop, "sara": sara} {
		eventually(t, name+" sees the approval", func() bool { return k.status(m.ID) == core.Approved })
	}
	if got, err := sara.core.Message(t.Context(), m.ID); err != nil || got.DecidedOn != "other" {
		t.Errorf("want the deciding device named, got %q, %v", got.DecidedOn, err)
	}

	// Decided while the Mac is off, done as soon as it is back.
	late := sara.send(t, ch.ID, "And this one?")
	eventually(t, "the second message is on the laptop", func() bool { return laptop.status(late.ID) == core.Waiting })
	mac.stop()
	if _, err := laptop.hub.Call(t.Context(), mac.core.DeviceID(), "approve", args); !errors.Is(err, link.ErrDeviceOff) {
		eventually(t, "the laptop notices", func() bool { return !laptop.hub.Online(mac.core.DeviceID()) })
	}
	args, _ = json.Marshal(late.ID)
	if err := laptop.core.AddCommand(t.Context(), core.Command{DeviceID: mac.core.DeviceID(), Method: "approve", Args: string(args), About: late.ID}); err != nil {
		t.Fatal(err)
	}
	mac.start(t)
	eventually(t, "the Mac does what was decided", func() bool { return mac.status(late.ID) == core.Approved })
}

func TestRemoveDevice_TakesOverItsProjectsAndLocksItOut(t *testing.T) {
	t.Parallel()
	mac, laptop := joined(t)
	eventually(t, "the laptop's role shows on the Mac", func() bool {
		r, err := mac.core.Role(context.Background(), laptop.role.ID)
		return err == nil && r.DeviceID == laptop.core.DeviceID()
	})
	if err := mac.core.RemoveDevice(t.Context(), laptop.core.DeviceID(), ""); err != nil {
		t.Fatal(err)
	}
	r, err := mac.core.Role(t.Context(), laptop.role.ID)
	if err != nil || !r.Removed || r.DeviceID != "" {
		t.Errorf("want the role removed, got %+v, %v", r, err)
	}
	mac.hub.Drop(laptop.core.DeviceID())
	eventually(t, "the laptop is cut off", func() bool { return !mac.hub.Online(laptop.core.DeviceID()) })
	if _, err := mac.core.Knows(t.Context(), laptop.core.Identity().ID(), laptop.core.DeviceID()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want the laptop unknown, got %v", err)
	}
}

func TestShare_LeadsToAChannelWhoseFirstMessageArrives(t *testing.T) {
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	i, err := ali.hub.NewShare(t.Context(), "", ali.role.ProjectID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if i, err = link.ParseInvite(i.Link()); err != nil {
		t.Fatal(err)
	}
	if _, err := sara.hub.AcceptShare(t.Context(), i); err != nil {
		t.Fatal(err)
	}
	mine, err := sara.core.AddRole(t.Context(), core.NewRole{ProjectID: ali.role.ProjectID, Name: "Frontend", Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	if err := sara.core.AskChannel(t.Context(), mine.ID, ali.role.ID); err != nil {
		t.Fatal(err)
	}
	var ask core.Ask
	eventually(t, "the request arrives", func() bool {
		all, err := ali.core.Shares(t.Context())
		if err != nil || len(all) != 1 || len(all[0].Asks) != 1 {
			return false
		}
		ask = all[0].Asks[0]
		return true
	})
	ch, err := ali.core.AcceptAsk(t.Context(), ask.ID, ali.side(t))
	if err != nil {
		t.Fatal(err)
	}
	// Right after the yes, before the other end can know of it.
	m, err := ali.core.Send(t.Context(), core.NewMessage{ChannelID: ch.ID, FromRole: ali.role.ID, Kind: core.Notice, Title: "Hello", Body: "first"})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the first message arrives", func() bool { _, err := sara.core.Message(t.Context(), m.ID); return err == nil })
}

func TestBoard_BringsATaskToTheOtherEndAndItsNoteBack(t *testing.T) {
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	i, err := ali.hub.NewShare(t.Context(), "", ali.role.ProjectID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sara.hub.AcceptShare(t.Context(), i); err != nil {
		t.Fatal(err)
	}
	state := func(k *kandoo, id string) core.JobState {
		j, err := k.core.Job(t.Context(), id)
		if err != nil {
			return ""
		}
		return j.State
	}
	eventually(t, "sara hears that ali has a board", func() bool {
		all, err := sara.core.Shares(t.Context())
		return err == nil && len(all) == 1 && all[0].TheirBoard == core.BoardOn
	})
	// Larger than one frame may be, so that it goes in parts.
	big := strings.Repeat("x", 3<<20)
	for _, title := range []string{"one", "two", "three"} {
		if _, err := ali.core.AddJob(t.Context(), core.NewJob{RoleID: ali.role.ID, Title: title, Body: big}); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "all tasks arrive", func() bool { all, err := sara.core.Jobs(t.Context()); return err == nil && len(all) == 3 })
	j, err := sara.core.AddJob(t.Context(), core.NewJob{RoleID: ali.role.ID, Title: "Please"})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the request lies in ali's inbox", func() bool { return state(ali, j.ID) == core.JobInbox })
	if _, err := ali.core.MoveJob(t.Context(), j.ID, "", core.JobReady, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "sara sees that it was taken", func() bool { return state(sara, j.ID) == core.JobReady })
	if _, err := sara.core.MoveJob(t.Context(), j.ID, "", core.JobDropped, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "sara takes it back at both ends", func() bool {
		return state(ali, j.ID) == core.JobDropped && state(sara, j.ID) == core.JobDropped
	})
}

func TestBoard_BringsTheFilesOfTasksBothWaysAtOnce(t *testing.T) {
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	i, err := ali.hub.NewShare(t.Context(), "", ali.role.ProjectID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sara.hub.AcceptShare(t.Context(), i); err != nil {
		t.Fatal(err)
	}
	eventually(t, "sara hears that ali has a board", func() bool {
		all, err := sara.core.Shares(t.Context())
		return err == nil && len(all) == 1 && all[0].TheirBoard == core.BoardOn
	})
	add := func(k *kandoo, title string) string {
		t.Helper()
		var paths []string
		for _, name := range []string{"one", "two"} {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, bytes.Repeat([]byte(title+name), 1<<20), 0o600); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, path)
		}
		j, err := k.core.AddJob(t.Context(), core.NewJob{RoleID: ali.role.ID, Title: title, Files: paths})
		if err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	all := []string{add(ali, "own"), add(sara, "asked")}
	eventually(t, "every file is at both ends", func() bool {
		for _, k := range []*kandoo{ali, sara} {
			for _, id := range all {
				j, err := k.core.Job(t.Context(), id)
				if err != nil || j.Num == 0 || len(j.Files) != 2 || !j.Files[0].Here || !j.Files[1].Here {
					return false
				}
			}
		}
		return true
	})
}

func TestAcceptShare_RefusesAnInviteThatSomebodyElseUsed(t *testing.T) {
	ali, sara, omid := newKandoo(t, "Ali"), newKandoo(t, "Sara"), newKandoo(t, "Omid")
	i, err := ali.hub.NewShare(t.Context(), "", ali.role.ProjectID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sara.hub.AcceptShare(t.Context(), i); err != nil {
		t.Fatal(err)
	}
	if _, err := omid.hub.AcceptShare(t.Context(), i); !errors.Is(err, link.ErrInvite) {
		t.Errorf("want ErrInvite, got %v", err)
	}
}

func TestOfferShare_OpensAShareWithoutALink(t *testing.T) {
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	join(t, ali, sara)
	offer := func() error {
		return ali.core.OfferShare(t.Context(), []string{sara.core.Identity().ID()}, "", ali.role.ProjectID, false)
	}
	// Ali learns what the Kandoo of Sara speaks when the two are connected.
	eventually(t, "the invite can go", func() bool { return offer() == nil })
	eventually(t, "the invite arrives and gets a yes", func() bool {
		all, err := sara.core.Invites(t.Context())
		return err == nil && len(all) == 1 && sara.core.AnswerInvite(t.Context(), all[0].ID, true) == nil
	})
	eventually(t, "both have the share, with the roles in it", func() bool {
		for _, k := range []*kandoo{ali, sara} {
			all, err := k.core.Shares(t.Context())
			left, err2 := k.core.Invites(t.Context())
			if err != nil || err2 != nil || len(all) != 1 || len(left) != 0 || len(all[0].Theirs.Projects) != 1 {
				return false
			}
		}
		return true
	})
}
