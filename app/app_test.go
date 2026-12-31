package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Serajian/kandoo/app/changes"
	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/Serajian/kandoo/core/secrets"
	"github.com/Serajian/kandoo/core/speech"
	"github.com/Serajian/kandoo/core/tailnet"
)

// The real commands of the agents would write to the user's own settings.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "bin")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o700); err != nil {
			panic(err)
		}
	}
	os.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// loopback is a network on this computer that can be switched off.
type loopback struct {
	addr string

	mu     sync.Mutex
	web    string // where phones come, "" while HTTPS is off
	off    bool
	caller string // the own device that comes, "" for a stranger
	login  string // the user has to sign in there first
}

func (l *loopback) Node() string { return l.addr }
func (l *loopback) Listen(ctx context.Context) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, "tcp", l.addr)
}

func (l *loopback) Dial(ctx context.Context, node string) (net.Conn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.off {
		return nil, errors.New("switched off")
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp", node)
}
func (l *loopback) ListenPacket(ctx context.Context, _ netip.Addr) (net.PacketConn, error) {
	return (&net.ListenConfig{}).ListenPacket(ctx, "udp4", "127.0.0.1:0")
}
func (l *loopback) ListenPhone(ctx context.Context) (net.PacketConn, error) {
	return l.ListenPacket(ctx, netip.Addr{})
}
func (l *loopback) Run(ctx context.Context) { <-ctx.Done() }
func (l *loopback) State() tailnet.State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return tailnet.State{Running: l.login == "", LoginURL: l.login, Name: "Ali", Login: "ali@example.org", WebName: l.web}
}
func (l *loopback) Logout(context.Context) error { return nil }
func (l *loopback) ListenWeb(ctx context.Context) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, "tcp", l.State().WebName)
}

func (l *loopback) Own(context.Context, string) (tailnet.Peer, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.caller == "" {
		return tailnet.Peer{}, tailnet.ErrStranger
	}
	return tailnet.Peer{ID: l.caller, Name: "pixel", Addrs: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}, nil
}

// spy is a desktop that writes down what it was asked for.
type spy struct {
	Shell
	mu        sync.Mutex
	notes     []Note
	withdrawn []string
	path      string // what the next dialog returns
	newer     string // the version the update server has
	news      string // and what is new in it
	fetched   int
	rings     bool
	out       map[login]bool // agents without a sign-in
	card      func(core.Role) (string, error)
	help      func(lang, page, question string) (agent.Help, error)
}

func (s *spy) signedOut(_ context.Context, a core.Agent, home string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out[loginOf(a, home)]
}

func (s *spy) askGuide(_ context.Context, lang, page, question string) (agent.Help, error) {
	return s.help(lang, page, question)
}

func (s *spy) writeCard(_ context.Context, r core.Role, _ string) (string, error) { return s.card(r) }

func (s *spy) Notify(n Note) { s.mu.Lock(); defer s.mu.Unlock(); s.notes = append(s.notes, n) }
func (s *spy) Withdraw(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.withdrawn = append(s.withdrawn, id)
}
func (s *spy) Calling(rings, _ bool)                               { s.mu.Lock(); defer s.mu.Unlock(); s.rings = rings }
func (s *spy) Badge(int, bool)                                     {}
func (s *spy) SaveAs(string) (string, error)                       { return s.path, nil }
func (s *spy) PickBackup() (string, error)                         { return s.path, nil }
func (s *spy) CheckUpdate(context.Context) (string, string, error) { return s.newer, s.news, nil }
func (s *spy) InstallUpdate(context.Context) error                 { s.fetched++; return nil }
func (s *spy) noted(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.notes, func(n Note) bool { return n.ID == id })
}

type desk struct {
	*Host
	t     *testing.T
	shell *spy
	net   *loopback
	dir   string
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	root, err := os.MkdirTemp("", "k") // the path of a socket must be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	command := filepath.Join(root, "kandoo")
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	d := &desk{t: t, shell: &spy{}, net: &loopback{addr: ln.Addr().String()}, dir: filepath.Join(root, "data")}
	keys := map[bool]core.Secrets{true: &secrets.Memory{}, false: &secrets.Memory{}}
	logs := &Logs{Dir: d.dir + " Logs"}
	d.Host, err = Start(context.Background(), Config{
		Version: "1.0.0", Command: command, Home: root, Lang: "en",
		Secrets: func(test bool) core.Secrets { return keys[test] },
		Network: func(string, string, func()) Network { return d.net },
		Shell:   d.shell, Log: slog.New(logs.Handler()), Logs: logs, Speech: &speech.Store{Dir: d.dir + " Speech", HTTP: &http.Client{Transport: nowhere{}}}, Changed: func() {}, SignedOut: d.shell.signedOut, WriteCard: d.shell.writeCard, AskGuide: d.shell.askGuide, Pages: phonePages, Engine: phoneEngine,
	}, d.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Stop() })
	return d
}

// nowhere is the internet of a computer that is offline.
type nowhere struct{}

func (nowhere) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }

// call goes the way of the interface: through JSON, there and back.
func call[T any](d *desk, method string, args any) (T, error) {
	d.t.Helper()
	var out T
	in, err := json.Marshal(args)
	if err != nil {
		d.t.Fatal(err)
	}
	v, err := d.Call(d.t.Context(), method, in)
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		d.t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		d.t.Fatalf("%s returned %s: %v", method, raw, err)
	}
	return out, nil
}

func must[T any](d *desk, method string, args any) T {
	d.t.Helper()
	out, err := call[T](d, method, args)
	if err != nil {
		d.t.Fatalf("%s: %v", method, err)
	}
	return out
}

type obj = map[string]any

func (d *desk) state() State {
	d.t.Helper()
	s, err := d.State(d.t.Context())
	if err != nil {
		d.t.Fatal(err)
	}
	return s
}

func (d *desk) project(name, workspaceID string) string {
	d.t.Helper()
	return must[core.Project](d, "project.add", obj{"Name": name, "WorkspaceID": workspaceID}).ID
}

// twoRoles makes a project with two roles and a channel between them.
func (d *desk) twoRoles() (a, b core.Role, ch core.Channel) {
	d.t.Helper()
	roles := must[[]core.Role](d, "roles.add", obj{"ProjectID": d.project("Shop", ""), "Folders": []obj{
		{"Path": d.t.TempDir(), "Agents": []string{"codex"}, "Name": "backend"},
		{"Path": d.t.TempDir(), "Agents": []string{"claude", "codex"}, "Name": "frontend"},
	}})
	return roles[0], roles[1], must[core.Channel](d, "channel.open", obj{"A": roles[0].ID, "B": roles[1].ID})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

func TestCall_TakesAMessageFromOneRoleToTheOther(t *testing.T) {
	d := newDesk(t)
	a, b, ch := d.twoRoles()
	side := must[struct{ Side core.Side }](d, "channel.defaults", obj{"ID": b.ID}).Side
	side.RoleID, side.AskIn, side.AskOut = b.ID, true, false
	must[any](d, "channel.side", obj{"ID": ch.ID, "Side": side})
	m := must[core.Message](d, "message.send", obj{"ChannelID": ch.ID, "FromRole": a.ID, "Kind": "question", "Title": "Which port?", "Body": "?"})
	if !m.Manual {
		t.Error("a message the user wrote is not marked as such")
	}
	eventually(t, "a notification that asks", func() bool { return d.shell.noted(m.ID) })
	must[any](d, "message.approve", obj{"ID": m.ID})
	eventually(t, "the notification goes away", func() bool {
		d.shell.mu.Lock()
		defer d.shell.mu.Unlock()
		return slices.Contains(d.shell.withdrawn, m.ID)
	})
	s := d.state()
	if len(s.Messages) != 1 || s.Messages[0].Status != core.Approved || len(s.Roles) != 2 || s.Roles[0].InstallError != "" {
		t.Errorf("state = %+v", s)
	}
	if _, err := os.Stat(filepath.Join(d.dir, "bin", "kandoo")); err != nil {
		t.Error("the command for the hooks is not in its place:", err)
	}
}

func TestCall_RefusesWhatItDoesNotKnow(t *testing.T) {
	d := newDesk(t)
	for method, args := range map[string]obj{"nothing": {}, "workspace.add": {"Nmae": "x"}, "setting": {"Key": "repo:1", "Value": "x"}, "url.open": {"URL": "file:///etc/passwd"}} {
		if _, err := call[any](d, method, args); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s(%v) = %v, want ErrInvalid", method, args, err)
		}
	}
}

func TestState_KeepsTokensOut(t *testing.T) {
	d := newDesk(t)
	a, _, _ := d.twoRoles()
	const token = "tskey-very-secret"
	must[any](d, "repo.token", obj{"RoleID": a.ID, "Token": token})
	if err := d.app.setSecret(core.SecretTailscale, token); err != nil {
		t.Fatal(err)
	}
	s := d.state()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), token) || !s.Net.Token {
		t.Errorf("state shows a token or does not know of it: %s", raw)
	}
}

func TestState_SyncsUntilTheOtherDeviceHasAnsweredOrNobodyCan(t *testing.T) {
	mac, laptop := newDesk(t), newDesk(t)
	eventually(t, "a new Kandoo has nobody to wait for", func() bool { return !mac.state().Syncing && !laptop.state().Syncing })
	eventually(t, "the names come from Tailscale", func() bool { return mac.state().Me.Name == "Ali" && laptop.state().Me.Name == "Ali" })
	must[any](laptop, "device.join", obj{"Link": must[struct{ Link string }](mac, "device.link", obj{}).Link})
	again := func() {
		a := laptop.app
		a.mu.Lock()
		a.syncing = true
		a.mu.Unlock()
		a.wg.Go(func() { a.firstRound(t.Context()) })
	}

	again()
	eventually(t, "the mac has told everything", func() bool { return !laptop.state().Syncing })
	if !laptop.state().Devices[0].Online {
		t.Error("the round was over before the mac was there")
	}

	if err := mac.Stop(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the mac is off", func() bool { return !laptop.state().Devices[0].Online })
	again()
	time.Sleep(50 * time.Millisecond)
	if !laptop.state().Syncing {
		t.Error("the laptop did not wait for the mac at all")
	}
	began := time.Now()
	laptop.net.mu.Lock()
	laptop.net.login = "https://login.example.org"
	laptop.net.mu.Unlock()
	eventually(t, "without a network nobody is waited for", func() bool { return !laptop.state().Syncing })
	if took := time.Since(began); took > reachFor/2 {
		t.Errorf("that took %v", took)
	}
}

func TestCall_DecidesOnTheDeviceAMessageBelongsTo(t *testing.T) {
	mac, laptop := newDesk(t), newDesk(t)
	link := must[struct{ Link, QR string }](mac, "device.link", obj{})
	if link.QR == "" {
		t.Error("the link has no QR code")
	}
	eventually(t, "the names come from Tailscale", func() bool { return mac.state().Me.Name == "Ali" && laptop.state().Me.Name == "Ali" })
	must[any](laptop, "device.join", obj{"Link": link.Link})
	a, b, ch := mac.twoRoles()
	side := must[struct{ Side core.Side }](mac, "channel.defaults", obj{"ID": b.ID}).Side
	side.RoleID, side.AskIn = b.ID, true
	must[any](mac, "channel.side", obj{"ID": ch.ID, "Side": side})
	send := func(title string) core.Message {
		m := must[core.Message](mac, "message.send", obj{"ChannelID": ch.ID, "FromRole": a.ID, "Kind": "question", "Title": title, "Body": "?"})
		eventually(t, "the laptop sees "+title, func() bool {
			return slices.ContainsFunc(laptop.state().Messages, func(x core.Message) bool { return x.ID == m.ID && x.Status == core.Waiting })
		})
		return m
	}
	status := func(id string) (core.Status, string) {
		for _, m := range mac.state().Messages {
			if m.ID == id {
				return m.Status, m.DecidedOn
			}
		}
		return "", ""
	}

	now, later := send("now"), send("later")
	must[any](laptop, "message.approve", obj{"ID": now.ID})
	if s, on := status(now.ID); s != core.Approved || on != laptop.state().DeviceName {
		t.Errorf("status = %s on %q, want approved on the laptop", s, on)
	}

	// The settings of one device are no business of the other.
	if _, err := mac.app.answer(t.Context(), "setting", json.RawMessage(`{"Key":"theme","Value":"dark"}`)); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("setting from another device = %v, want ErrNotAllowed", err)
	}

	if err := mac.Stop(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the mac is off", func() bool { return !laptop.state().Devices[0].Online })
	must[any](laptop, "message.reject", obj{"ID": later.ID, "Reason": "no"})
	if got := laptop.state().Commands; len(got) != 1 || got[0].About != later.ID {
		t.Errorf("waiting decisions = %v, want the one about %s", got, later.ID)
	}
}

func TestTestMode_HasItsOwnDataAndGivesTheFolderBack(t *testing.T) {
	d := newDesk(t)
	folder := t.TempDir()
	add := func() {
		t.Helper()
		must[any](d, "roles.add", obj{"ProjectID": d.project("Shop", ""), "Folders": []obj{{"Path": folder, "Agents": []string{"codex"}, "Name": "backend"}}})
	}
	setup := func() string {
		raw, err := os.ReadFile(filepath.Join(folder, ".codex", "config.toml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	add()
	must[any](d, "test.set", obj{"On": true})
	if s := d.state(); !s.Test || len(s.Roles) != 0 {
		t.Fatalf("test mode %v with %d roles, want true with none", s.Test, len(s.Roles))
	}
	add()
	if !strings.Contains(setup(), d.testDir()) {
		t.Errorf("the folder does not talk to the test mode: %s", setup())
	}
	must[any](d, "test.set", obj{"On": false})
	eventually(t, "the folder talks to the real mode again", func() bool {
		raw, err := os.ReadFile(filepath.Join(folder, ".codex", "config.toml"))
		return err == nil && strings.Contains(string(raw), d.dir) && !strings.Contains(string(raw), d.testDir())
	})
	must[any](d, "test.reset", obj{})
	if _, err := os.Stat(d.testDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the test data is still there: %v", err)
	}
	if n := len(d.state().Roles); n != 1 {
		t.Errorf("%d roles after the reset of the test mode, want 1", n)
	}
}

func TestRestore_BringsTheDataBackAndKeepsItWhenThePasswordIsWrong(t *testing.T) {
	d := newDesk(t)
	must[any](d, "workspace.add", obj{"Name": "Home"})
	d.shell.path = filepath.Join(t.TempDir(), "backup")
	must[string](d, "backup.make", obj{"Password": "long enough"})
	must[any](d, "workspace.add", obj{"Name": "Work"})
	if _, err := call[bool](d, "backup.restore", obj{"Password": "wrong wrong"}); !errors.Is(err, core.ErrPassword) {
		t.Errorf("wrong password = %v, want ErrPassword", err)
	}
	if n := len(d.state().Workspaces); n != 2 {
		t.Fatalf("%d workspaces after a failed restore, want 2", n)
	}
	must[bool](d, "backup.restore", obj{"Password": "long enough"})
	if got := d.state().Workspaces; len(got) != 1 || got[0].Name != "Home" {
		t.Errorf("workspaces = %v, want only Home", got)
	}
}

func TestLogout_WithWipeStartsAnew(t *testing.T) {
	d := newDesk(t)
	d.twoRoles()
	must[any](d, "logout", obj{"Wipe": true})
	if s := d.state(); len(s.Roles) != 0 || len(s.Channels) != 0 || s.Problem != "" {
		t.Errorf("state after the wipe = %+v", s)
	}
}

func TestReport_NamesNobody(t *testing.T) {
	d := newDesk(t)
	a, _, ch := d.twoRoles()
	must[any](d, "message.send", obj{"ChannelID": ch.ID, "FromRole": a.ID, "Kind": "notice", "Title": "the secret plan", "Body": "words"})
	d.shell.path = filepath.Join(t.TempDir(), "report.txt")
	must[string](d, "report.make", obj{})
	raw, err := os.ReadFile(d.shell.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"secret plan", "words", "Shop", "ali@example.org"} {
		if strings.Contains(string(raw), word) {
			t.Errorf("the report contains %q", word)
		}
	}
}

func TestLook_HoldsBackWhileSnoozedAndTellsAfterwards(t *testing.T) {
	t.Parallel()
	roles := []core.Role{{ID: "r", ProjectID: "p", Name: "backend", DoneMessage: true}}
	channels := []core.Channel{{ID: "c", PeerID: "x", Open: true, Sides: []core.Side{{RoleID: "r", Notify: true}}}}
	in := func(s core.Status, held ...string) news {
		n := news{names: namesOf("en", roles, channels, []core.Peer{{ID: "x", Name: "Sara"}}), projects: map[string]core.Project{"p": {ID: "p"}}, held: map[string]bool{}}
		for _, h := range held {
			n.held[h] = true
		}
		if s != "" {
			n.messages = []core.Message{{ID: "m", ChannelID: "c", ToRole: "r", Title: "Hi", Status: s}}
		}
		return n
	}
	var n notifier
	n.look(in(""))
	if notes, _, waiting, _ := n.look(in(core.Waiting, core.SnoozeProject("p"))); len(notes) != 0 || waiting != 0 {
		t.Errorf("snoozed: %v, %d waiting, want silence", notes, waiting)
	}
	notes, _, waiting, _ := n.look(in(core.Waiting))
	if len(notes) != 1 || !notes[0].Decide || !strings.HasPrefix(notes[0].Title, "Sara") || waiting != 1 {
		t.Errorf("after the snooze: %+v, %d waiting, want the message", notes, waiting)
	}
	if notes, _, _, _ := n.look(in(core.Waiting)); len(notes) != 0 {
		t.Errorf("told twice: %v", notes)
	}
	if _, gone, _, _ := n.look(in(core.Delivered)); !slices.Equal(gone, []string{"m"}) {
		t.Errorf("withdrawn = %v, want m", gone)
	}
	if notes, _, _, _ := n.look(in(core.Done)); len(notes) != 1 || notes[0].Decide {
		t.Errorf("done: %v, want one note", notes)
	}
}

func TestLook_TellsAPersonWhatCameForThemAndWhatWasRejected(t *testing.T) {
	t.Parallel()
	roles := []core.Role{{ID: "me", ProjectID: "p", Removed: true, Person: true, DoneMessage: true}}
	channels := []core.Channel{{ID: "c", PeerID: "x", Open: true, Remote: core.Remote{RoleID: "far", Role: "backend"}, Sides: []core.Side{{RoleID: "me", Notify: true, Person: true}}}}
	in := func(m ...core.Message) news {
		return news{names: namesOf("en", roles, channels, []core.Peer{{ID: "x", Name: "Ali"}}), projects: map[string]core.Project{"p": {ID: "p"}}, held: map[string]bool{}, messages: m}
	}
	mine := core.Message{ID: "q", ChannelID: "c", FromRole: "me", ToRole: "far", Kind: core.Question, Title: "Hi", Status: core.Sent}
	no := mine
	no.Status = core.Rejected
	for want, now := range map[string]core.Message{
		"Ali · backend rejected your message":  no,
		"Ali · backend answered":               {ID: "a", ChannelID: "c", FromRole: "far", ToRole: "me", Kind: core.Answer, Status: core.Done},
		"Ali · backend finished your task":     {ID: "a", ChannelID: "c", FromRole: "far", ToRole: "me", Kind: core.Result, Status: core.Done},
		"Ali · backend has a question for you": {ID: "a", ChannelID: "c", FromRole: "far", ToRole: "me", Kind: core.Question, Status: core.Delivered},
		"A new message from Ali · backend":     {ID: "a", ChannelID: "c", FromRole: "far", ToRole: "me", Kind: core.Notice, Status: core.Done},
	} {
		var n notifier
		n.look(in(mine))
		all := []core.Message{now}
		if now.ID != mine.ID {
			all = append(all, mine)
		}
		notes, _, waiting, _ := n.look(in(all...))
		if len(notes) != 1 || notes[0].Title != want || waiting != 0 {
			t.Errorf("notes = %+v, %d waiting, want %q", notes, waiting, want)
		}
		if notes, _, _, _ := n.look(in(all...)); len(notes) != 0 {
			t.Errorf("told twice: %+v", notes)
		}
	}
	// The card on the board tells of its own end.
	card := core.Job{ID: "j", MessageID: "q", PeerID: "x", Manual: true, State: core.JobReview}
	before, after := in(mine), in(mine, core.Message{ID: "a", ChannelID: "c", FromRole: "far", ToRole: "me", Kind: core.Result, ReplyTo: "q", Status: core.Done})
	before.jobs, after.jobs = []core.Job{card}, []core.Job{card}
	var n notifier
	n.look(before)
	if notes, _, _, _ := n.look(after); len(notes) != 0 {
		t.Errorf("a task on the board: %+v", notes)
	}
}

func TestLook_CountsEverythingThatWaitsForTheUser(t *testing.T) {
	t.Parallel()
	mine := core.Role{ID: "r", ProjectID: "p", Name: "backend"}
	open := core.Channel{ID: "c", PeerID: "x", Open: true, Sides: []core.Side{{RoleID: "r"}}}
	card, full, closed, space, removed, second := mine, open, open, open, mine, mine
	card.CardNew, removed.CardNew, second.CardNew = "new", "new", "new"
	removed.Removed, second.DeviceID = true, "other"
	full.CapAskedMB, space.AccessNew = 100, "s3"
	closed.CapAskedMB, closed.Open = 100, false
	own := full
	own.CapAskedHere = true
	both := full
	both.AccessNew = "s3"
	asked := func(a core.Ask) news {
		return news{shares: []core.Share{{Theirs: core.Part{Projects: []core.SharedProject{{Roles: []core.Remote{{RoleID: "far"}}}}}, Asks: []core.Ask{a}}}}
	}
	for name, c := range map[string]struct {
		role    core.Role
		channel core.Channel
		in      news
		want    int
	}{
		"nothing":                    {mine, open, news{}, 0},
		"a message":                  {mine, open, news{messages: []core.Message{{ID: "m", ChannelID: "c", ToRole: "r", Status: core.Waiting}}}, 1},
		"a role card":                {card, open, news{}, 1},
		"a card of a removed role":   {removed, open, news{}, 0},
		"a card on another device":   {second, open, news{}, 0},
		"a newer skill":              {mine, open, news{skills: map[string]bool{"r": true}}, 1},
		"a file cap":                 {mine, full, news{}, 1},
		"a file cap asked here":      {mine, own, news{}, 0},
		"a file cap, channel closed": {mine, closed, news{}, 0},
		"another storage space":      {mine, space, news{}, 1},
		"a file cap and a space":     {mine, both, news{}, 2},
		"an ask for a channel":       {mine, open, asked(core.Ask{RoleID: "r", RemoteID: "far", Status: core.Asked}), 1},
		"an ask made here":           {mine, open, asked(core.Ask{RoleID: "r", RemoteID: "far", Status: core.Asked, Here: true}), 0},
		"an ask that was answered":   {mine, open, asked(core.Ask{RoleID: "r", RemoteID: "far", Status: core.Declined}), 0},
		"an ask of a role that left": {mine, open, asked(core.Ask{RoleID: "r", RemoteID: "gone", Status: core.Asked}), 0},
		"an ask of a guest":          {mine, open, asked(core.Ask{RoleID: "r", RemoteID: "gone", Guest: core.Remote{RoleID: "gone"}, Status: core.Asked}), 1},
		"a task that asks the user":  {mine, open, news{jobs: []core.Job{{ID: "j", RoleID: "r", State: core.JobWaiting, ForUser: true}}}, 1},
		"a task that waits so":       {mine, open, news{jobs: []core.Job{{ID: "j", RoleID: "r", State: core.JobWaiting}}}, 0},
		"a task in the inbox": {mine, open, news{jobs: []core.Job{{ID: "j", RoleID: "r", MessageID: "m", State: core.JobInbox}},
			messages: []core.Message{{ID: "m", ChannelID: "c", ToRole: "r", Status: core.Waiting}}}, 1},
		"a card, a skill and a cap": {card, full, news{skills: map[string]bool{"r": true}}, 3},
	} {
		c.in.names = namesOf("en", []core.Role{c.role}, []core.Channel{c.channel}, nil)
		c.in.projects = map[string]core.Project{"p": {ID: "p"}}
		var n notifier
		if _, _, got, _ := n.look(c.in); got != c.want {
			t.Errorf("%s: %d waiting, want %d", name, got, c.want)
		}
		c.in.held = map[string]bool{core.SnoozeProject("p"): true}
		if _, _, got, _ := n.look(c.in); got != 0 {
			t.Errorf("%s, held: %d waiting, want none", name, got)
		}
	}

	other := mine
	other.ID = "r2"
	in := news{skills: map[string]bool{"r": true, "r2": true}, projects: map[string]core.Project{"p": {ID: "p"}}}
	in.names = namesOf("en", []core.Role{mine, other}, nil, nil)
	var n notifier
	if _, _, got, _ := n.look(in); got != 1 {
		t.Errorf("a newer skill for two roles: %d waiting, want one", got)
	}
}

func TestLook_TellsWhenAnAgentEndsATaskOfTheUserAndOnlyThen(t *testing.T) {
	t.Parallel()
	in := func(manual bool, state core.JobState, by string) news {
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend", DoneMessage: true}}, nil, nil), projects: map[string]core.Project{"p": {ID: "p"}},
			jobs: []core.Job{{ID: "j", Num: 7, RoleID: "r", Title: "Fix it", Manual: manual, State: state, Log: []core.JobEntry{{Who: by}}}}}
	}
	for name, c := range map[string]struct {
		manual bool
		by     string
		want   int
	}{
		"a task of the user":       {true, "r", 1},
		"one the user closed":      {true, "", 0},
		"a task of another agent ": {false, "web", 0},
	} {
		var n notifier
		n.look(in(c.manual, core.JobDoing, c.by))
		notes, _, _, _ := n.look(in(c.manual, core.JobDone, c.by))
		if len(notes) != c.want || c.want > 0 && notes[0].Page != "job:j" {
			t.Errorf("%s: %+v, want %d", name, notes, c.want)
		}
	}
}

func TestLook_TellsTheEndOfATaskThatAnAgentMadeAndTheUserStarted(t *testing.T) {
	t.Parallel()
	in := func(from string, state core.JobState, log ...core.JobEntry) news {
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend", DoneMessage: true}}, nil, nil), projects: map[string]core.Project{"p": {ID: "p"}},
			jobs: []core.Job{{ID: "j", RoleID: "r", FromRole: from, State: state, Log: append(log, core.JobEntry{Who: "r", Kind: "result"})}}}
	}
	start := core.JobEntry{Kind: "ask"}
	for name, c := range map[string]struct {
		from string
		log  []core.JobEntry
		want int
	}{
		"started on the board":         {"r", []core.JobEntry{start}, 1},
		"made in the turn of the user": {"r", nil, 0}, // the end of the turn tells it
		"asked by another agent":       {"web", []core.JobEntry{start}, 0},
	} {
		var n notifier
		n.look(in(c.from, core.JobDoing, c.log...))
		if notes, _, _, _ := n.look(in(c.from, core.JobDone, c.log...)); len(notes) != c.want {
			t.Errorf("%s: %+v, want %d", name, notes, c.want)
		}
	}
}

func TestLook_TellsOfEachQuestionOnceAndTakesItBackWhenItIsAnswered(t *testing.T) {
	t.Parallel()
	in := func(state core.JobState, ask *core.JobAsk) news {
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend"}}, nil, nil), projects: map[string]core.Project{"p": {ID: "p"}},
			jobs: []core.Job{{ID: "j", Num: 7, RoleID: "r", Title: "Fix it", State: state, ForUser: ask != nil, Ask: ask}}}
	}
	which := &core.JobAsk{ID: "1", Questions: []core.AskQuestion{{Text: "Which port?"}}}
	run := &core.JobAsk{ID: "2", Hook: true, Tool: "Bash", Text: "rm -rf build"}
	var n notifier
	n.look(in(core.JobDoing, nil))
	for i, c := range []struct {
		in         news
		note, gone int
		body       string
	}{
		{in(core.JobWaiting, which), 1, 0, "Which port?"},
		{in(core.JobWaiting, which), 0, 0, ""},
		{in(core.JobWaiting, run), 1, 0, "It wants to run Bash. See it in Kandoo and answer."}, // another question of the same task
		{in(core.JobDoing, nil), 0, 1, ""},
	} {
		notes, gone, _, _ := n.look(c.in)
		if len(notes) != c.note || len(gone) != c.gone || c.note > 0 && notes[0].Body != c.body {
			t.Errorf("look %d: notes %+v, gone %v, want %d and %d", i, notes, gone, c.note, c.gone)
		}
	}
}

func TestLook_AsksTheUserOnceToCheckFinishedWork(t *testing.T) {
	t.Parallel()
	in := func(state core.JobState, forUser bool) news {
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend"}}, nil, nil), projects: map[string]core.Project{"p": {ID: "p"}},
			jobs: []core.Job{{ID: "j", Num: 7, RoleID: "r", Title: "Fix it", State: state, ForUser: forUser}}}
	}
	var n notifier
	n.look(in(core.JobDoing, false))
	for i, c := range []struct {
		in         news
		note, gone int
	}{
		{in(core.JobReview, false), 0, 0}, // another role checks it first
		{in(core.JobReview, true), 1, 0},
		{in(core.JobReview, true), 0, 0},
		{in(core.JobDone, false), 0, 1},
	} {
		notes, gone, _, _ := n.look(c.in)
		if len(notes) != c.note || len(gone) != c.gone || c.note > 0 && notes[0].Title != "Task 7 is finished and waits for your check" {
			t.Errorf("look %d: notes %+v, gone %v, want %d and %d", i, notes, gone, c.note, c.gone)
		}
	}
}

func TestLook_TellsOnceOfAResultThatNobodyCheckedForADay(t *testing.T) {
	t.Parallel()
	in := func(since time.Duration, change func(*core.Job)) news {
		j := core.Job{ID: "j", Num: 7, RoleID: "far", FromRole: "r", Title: "Fix it", State: core.JobReview, Since: time.Now().Add(-since)}
		change(&j)
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend"}}, nil, nil), projects: map[string]core.Project{"p": {ID: "p"}}, jobs: []core.Job{j}}
	}
	same := func(*core.Job) {}
	var n notifier
	n.look(in(0, same))
	for i, c := range []struct {
		in         news
		note, gone int
	}{
		{in(23*time.Hour, same), 0, 0},
		{in(25*time.Hour, func(j *core.Job) { j.ForUser = true }), 1, 0}, // the word that it waits for the user, and no other
		{in(25*time.Hour, func(j *core.Job) { j.AskedBy = "sara" }), 0, 1},
		{in(25*time.Hour, func(j *core.Job) { j.FromRole = "unknown" }), 0, 0},
		{in(25*time.Hour, func(j *core.Job) { j.Wishes = []core.Wish{{Here: true, Kind: core.WishReview, Status: core.WishWaits}} }), 0, 0},
		{in(25*time.Hour, same), 1, 0},
		{in(26*time.Hour, same), 0, 0},
		{in(26*time.Hour, func(j *core.Job) { j.State = core.JobDone }), 0, 1},
	} {
		notes, gone, waiting, _ := n.look(c.in)
		if len(notes) != c.note || len(gone) != c.gone || i == 5 && (notes[0].Title != "A result has waited a day for its check" || notes[0].Body != "Fix it" || waiting != 0) {
			t.Errorf("look %d: notes %+v, gone %v, want %d and %d", i, notes, gone, c.note, c.gone)
		}
	}
}

func TestLook_TellsWhatASessionWithoutATaskAsksAndTakesItBack(t *testing.T) {
	t.Parallel()
	in := func(jobs ...core.Job) news {
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend"}}, nil, nil), projects: map[string]core.Project{"p": {ID: "p"}}, jobs: jobs}
	}
	loose := func(id string, a core.JobAsk) core.Job {
		a.ID = id
		return core.Job{ID: id, Loose: true, ProjectID: "p", RoleID: "r", Title: "Shop", State: core.JobWaiting, ForUser: true, Ask: &a}
	}
	question, command := loose("q", core.JobAsk{Questions: []core.AskQuestion{{Text: "Which one?"}}}), loose("c", core.JobAsk{Tool: "Bash", Text: "rm secret"})
	var n notifier
	n.look(in())
	notes, _, waiting, _ := n.look(in(question, command))
	if len(notes) != 2 || waiting != 2 || notes[0].Title != "An agent asks you" || notes[0].Body != "Which one?" || notes[0].Subtitle == "" || !notes[0].Phone || notes[1].Title != "An agent wants permission" || strings.Contains(notes[1].Body, "secret") {
		t.Errorf("notes = %+v, %d waiting", notes, waiting)
	}
	if notes, _, _, _ := n.look(in(question, command, loose("p", core.JobAsk{Tool: core.PlanTool, Text: "sell the shop"}))); len(notes) != 1 || notes[0].Title != "The plan of an agent is ready" || strings.Contains(notes[0].Body, "shop") {
		t.Errorf("want one note about the plan, without it, got %+v", notes)
	}
	if notes, gone, _, _ := n.look(in(command)); len(notes) != 0 || !slices.Equal(slices.Sorted(slices.Values(gone)), []string{"job:p", "job:q"}) {
		t.Errorf("once it is answered: want its note taken back, got %+v, %v", notes, gone)
	}
}

func TestState_ShowsWhatASessionWithoutATaskAsksWithItsDrawing(t *testing.T) {
	d := newDesk(t)
	a, _, _ := d.twoRoles()
	if err := d.app.core.StartSession(t.Context(), core.Session{ID: "s", RoleID: a.ID, Agent: core.Claude, Name: "Shop"}); err != nil {
		t.Fatal(err)
	}
	id, ask, err := d.app.core.PutAsk(t.Context(), core.JobAsk{Session: "s", Questions: []core.AskQuestion{{Text: "Which one?"}}}, core.Picture{Name: "one.svg", Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)})
	if err != nil {
		t.Fatal(err)
	}
	jobs := d.state().Jobs
	if len(jobs) != 1 || !jobs[0].Loose || jobs[0].Title != "Shop" {
		t.Fatalf("want the question on the board, got %+v", jobs)
	}
	if m := must[Media](d, "file.look", obj{"Key": jobs[0].Ask.Pictures()[0].ID}); m.Type != "image/svg+xml" {
		t.Errorf("want its drawing, got %q", m.Type)
	}
	must[any](d, "job.answer", obj{"ID": id, "Ask": ask, "Texts": []string{"This"}})
	if jobs := d.state().Jobs; len(jobs) != 0 {
		t.Errorf("once it is answered: want it gone, got %+v", jobs)
	}
}

func TestArchive_IsCountedForEachProjectAndOpensAWholeTask(t *testing.T) {
	d := newDesk(t)
	a, _, _ := d.twoRoles()
	j := must[core.Job](d, "job.add", obj{"ProjectID": a.ProjectID, "RoleID": a.ID, "Title": "Fix it", "Body": "All of it"})
	if n := len(d.state().Archived); n != 0 {
		t.Errorf("before it ends: want nothing in the archive, got %d", n)
	}
	must[any](d, "job.move", obj{"ID": j.ID, "To": "dropped", "Note": "no need"})
	if n := d.state().Archived[a.ProjectID]; n != 1 {
		t.Errorf("want one in the archive, got %d", n)
	}
	got := must[core.Archive](d, "job.archive", obj{"Text": "all need", "Limit": 5})
	if len(got.Jobs) != 1 || got.Jobs[0].ID != j.ID || len(got.Ends) != 1 {
		t.Fatalf("archive = %+v", got)
	}
	if whole := must[core.Job](d, "job.one", obj{"ID": j.ID}); whole.Body != "All of it" || len(whole.Log) == 0 {
		t.Errorf("want the whole task, got %+v", whole)
	}
}

func TestLook_CountsWhatAColleagueWantsOnTheBoardAndTellsItOnce(t *testing.T) {
	t.Parallel()
	in := func(jobs ...core.Job) news {
		return news{names: namesOf("en", []core.Role{{ID: "r", ProjectID: "p", Name: "backend"}}, nil, []core.Peer{{ID: "sara", Name: "Sara"}}), projects: map[string]core.Project{"p": {ID: "p"}}, jobs: jobs}
	}
	fresh := core.Job{ID: "a", RoleID: "r", Title: "Text message", State: core.JobInbox, Manual: true, AskedBy: "sara"}
	noted := core.Job{ID: "b", Num: 2, RoleID: "r", Title: "API", State: core.JobDoing, Wishes: []core.Wish{{ID: "w", Kind: core.WishNote, WishBody: core.WishBody{Text: "use red"}}}}
	theirs := core.Job{ID: "c", RoleID: "far", Title: "Cart", State: core.JobWaiting, ForUser: true, PeerID: "sara", Wishes: []core.Wish{{ID: "x", Here: true, Status: core.WishWaits}}}
	var n notifier
	n.look(in())
	notes, _, waiting, _ := n.look(in(fresh, noted, theirs))
	if waiting != 2 || len(notes) != 2 || notes[0].Title != "Sara wants something done" || notes[1].Body != "use red" {
		t.Errorf("want one for the new task and one for the note, got %d, %+v", waiting, notes)
	}
	if notes, gone, waiting, _ := n.look(in(noted)); len(notes) != 0 || waiting != 1 || !slices.Equal(gone, []string{"new:a"}) {
		t.Errorf("want only the answered one gone, got %+v, %v, %d", notes, gone, waiting)
	}
}

func TestJob_GoesOverTheBoardOfTheInterface(t *testing.T) {
	d := newDesk(t)
	a, _, _ := d.twoRoles()
	j := must[core.Job](d, "job.add", obj{"ProjectID": a.ProjectID, "RoleID": a.ID, "Title": "Fix it", "Checks": []string{"it runs"}, "FromRole": a.ID})
	if !j.Manual || j.FromRole != "" {
		t.Errorf("want a task of the user, got %+v", j)
	}
	must[any](d, "job.edit", obj{"ID": j.ID, "Body": "Now.", "Urgent": true})
	must[any](d, "job.note", obj{"ID": j.ID, "Text": "Mind the cache."})
	must[any](d, "job.ask", obj{"ID": j.ID})
	must[any](d, "job.move", obj{"ID": j.ID, "To": "done"})
	s := d.state()
	if len(s.Jobs) != 1 || s.Jobs[0].Body != "Now." || !s.Jobs[0].Urgent || s.Jobs[0].State != core.JobDone || s.Jobs[0].Checks[0].Text != "it runs" {
		t.Errorf("state = %+v", s.Jobs)
	}
	next := must[core.Job](d, "job.add", obj{"ProjectID": a.ProjectID, "RoleID": a.ID, "Title": "Then this", "After": []string{must[core.Job](d, "job.add", obj{"ProjectID": a.ProjectID, "Title": "First"}).ID}})
	if len(next.Waits) != 1 || next.State != core.JobWaiting {
		t.Errorf("want a task that waits for one, got %+v", next)
	}
	if _, err := call[any](d, "job.answer", obj{"ID": next.ID, "Ask": "gone", "Texts": []string{"yes"}}); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("answer to nothing = %v, want ErrWrongStatus", err)
	}
	if _, err := call[any](d, "job.review", obj{"ID": j.ID, "OK": true}); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("check of what is done = %v, want ErrWrongStatus", err)
	}
}

func TestTellUpdated_NamesTheVersionThatRunsNow(t *testing.T) {
	d := newDesk(t)
	tell := func(want int) {
		t.Helper()
		if err := d.TellUpdated(t.Context()); err != nil {
			t.Fatal(err)
		}
		if n := d.shell.notes; len(n) != want || want > 0 && (n[0].Page != "update" || !strings.Contains(n[0].Body, d.state().Version)) {
			t.Errorf("notes = %+v, want %d with version %s", n, want, d.state().Version)
		}
	}
	tell(0)                                        // new here
	for _, before := range []string{"0.0.1", ""} { // a Kandoo that did not remember its version leaves none
		must[any](d, "setting", obj{"Key": "welcomed", "Value": "1"})
		if err := d.app.core.SetSetting(t.Context(), settingVersion, before); err != nil {
			t.Fatal(err)
		}
		d.shell.notes = nil
		tell(1)
		tell(1) // once
	}
}

func TestLookForUpdate_TellsOnceAndFetchesOnlyWhenAllowed(t *testing.T) {
	d := newDesk(t)
	must[any](d, "setting", obj{"Key": "auto_update", "Value": "0"})
	d.shell.newer, d.shell.news = "1.1.0", `[{"Version":"1.1.0","Fa":["ب"],"En":["b"]},{"Version":"1.0.0","Fa":["الف"],"En":["a"]}]`
	want := Update{Version: "1.1.0", Changes: []changes.Version{{Version: "1.1.0", Fa: []string{"ب"}, En: []string{"b"}}}}
	for range 2 {
		if err := d.lookForUpdate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if u := d.state().Update; !reflect.DeepEqual(u, want) || len(d.shell.notes) != 1 || d.shell.fetched != 0 {
		t.Errorf("after two looks: %+v, %d notes, fetched %d times", u, len(d.shell.notes), d.shell.fetched)
	}
	if n := d.shell.notes[0]; n.Page != "update" || !strings.Contains(n.Body, "1.1.0") {
		t.Errorf("the note is %+v, want one with the version that leads to the updates", n)
	}
	must[any](d, "setting", obj{"Key": "auto_update", "Value": "1"})
	if err := d.lookForUpdate(t.Context()); err != nil {
		t.Fatal(err)
	}
	d.shell.newer, d.shell.news = "", "" // what the desktop says once the new version waits for a restart
	want.Ready = true
	if u := must[Update](d, "update.check", obj{}); !reflect.DeepEqual(u, want) || !reflect.DeepEqual(d.state().Update, want) {
		t.Errorf("a check forgot the version that is ready: %+v", u)
	}
}

func TestInstallSpeech_TellsTheUserWhenItDidNotWork(t *testing.T) {
	d := newDesk(t)
	must[any](d, "speech.install", obj{"ID": "tr-az", "Name": "Turkish"})
	eventually(t, "a note about the model", func() bool { return d.shell.noted("speech") })
	d.shell.mu.Lock()
	n := d.shell.notes[0]
	d.shell.mu.Unlock()
	if n.Page != "speech" || !strings.Contains(n.Title, "Turkish was not installed") {
		t.Errorf("the note is %+v", n)
	}
	i := slices.IndexFunc(d.state().Speech, func(p speech.Pack) bool { return p.ID == "tr-az" })
	if p := d.state().Speech[i]; p.Busy || p.Here || !p.Broke {
		t.Errorf("the state has %+v, want one that broke off", p)
	}
}

func TestMoveProject_MovesTheOthersNamedWithIt(t *testing.T) {
	d := newDesk(t)
	ws := must[core.Workspace](d, "workspace.add", obj{"Name": "Shop"})
	must[any](d, "project.move", obj{"ID": d.project("One", ""), "With": []string{d.project("Two", "")}, "WorkspaceID": ws.ID, "Keep": true})
	for _, p := range d.state().Projects {
		if p.WorkspaceID != ws.ID {
			t.Errorf("project %s stayed behind", p.Name)
		}
	}
}

func TestAskSignIns_WarnsOnlyAboutTheAgentThatGetsMessagesUntilTheUserSignedIn(t *testing.T) {
	d := newDesk(t)
	d.shell.out = map[login]bool{"claude": true, "codex": true}
	must[[]core.Role](d, "roles.add", obj{"ProjectID": d.project("Shop", ""), "Folders": []obj{{"Path": t.TempDir(), "Agents": []string{"claude", "codex"}, "Name": "web"}}})
	eventually(t, "a note about Claude Code", func() bool { return d.shell.noted("signin:claude") })
	if got := d.state().SignedOut; !got["claude"] || !got["codex"] {
		t.Errorf("want both agents signed out in the state, got %v", got)
	}
	if d.shell.noted("signin:codex") {
		t.Error("want no note about Codex, which gets no messages here")
	}

	d.shell.mu.Lock()
	d.shell.out = nil
	d.shell.mu.Unlock()
	if _, err := d.app.askSignIns(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := d.state().SignedOut; got["claude"] || got["codex"] {
		t.Errorf("want nobody signed out after the sign-in, got %v", got)
	}
	d.shell.mu.Lock()
	defer d.shell.mu.Unlock()
	if !slices.Contains(d.shell.withdrawn, "signin:claude") {
		t.Errorf("want the note taken back, got %v", d.shell.withdrawn)
	}
}

func TestShare_LetsTheColleagueAddARoleAndAskForAChannel(t *testing.T) {
	ali, sara := newDesk(t), newDesk(t)
	ws := must[core.Workspace](ali, "workspace.add", obj{"Name": "Work"})
	project := ali.project("Shop", ws.ID)
	role := func(d *desk, name string) core.Role {
		return must[[]core.Role](d, "roles.add", obj{"ProjectID": project, "Folders": []obj{{"Path": t.TempDir(), "Agents": []string{"claude"}, "Name": name}}})[0]
	}
	backend := role(ali, "backend")
	link := must[struct{ Link string }](ali, "share.new", obj{"WorkspaceID": ws.ID, "Here": true}).Link
	if info := must[struct{ Space struct{ N string } }](sara, "invite.read", obj{"Link": link}); info.Space.N != "Work" {
		t.Errorf("the invite says %+v", info)
	}
	must[any](sara, "invite.accept", obj{"Link": link})
	s := sara.state()
	if len(s.Workspaces) != 1 || len(s.Projects) != 1 || len(s.Roles) != 0 || len(s.Shares) != 1 {
		t.Fatalf("after the invite: %+v", s)
	}
	frontend := role(sara, "frontend")
	must[any](sara, "ask.new", obj{"RoleID": frontend.ID, "RemoteID": backend.ID})
	var ask core.Ask
	eventually(t, "the request", func() bool {
		if s := ali.state().Shares; len(s) == 1 && len(s[0].Asks) == 1 {
			ask = s[0].Asks[0]
		}
		return ask.ID != ""
	})
	side := must[struct{ Side core.Side }](ali, "channel.defaults", obj{"ID": backend.ID}).Side
	must[any](ali, "ask.accept", obj{"ID": ask.ID, "Side": side})
	eventually(t, "the channel at the one who asked", func() bool {
		c := sara.state().Channels
		return len(c) == 1 && c[0].ID == ask.ID && c[0].Open
	})
}

func TestAskSignIns_AsksTheClaudeThatTheRoleUses(t *testing.T) {
	d := newDesk(t)
	work := filepath.Join(d.app.Home, ".claude-work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".claude.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	must[any](d, "folders", obj{})
	if h := d.state().Homes; len(h) != 1 || h[0].Dir != work || h[0].Name != "work" {
		t.Fatalf("want the second Claude found, got %+v", h)
	}
	key := loginOf(core.Claude, work)
	d.shell.mu.Lock()
	d.shell.out = map[login]bool{key: true}
	d.shell.mu.Unlock()
	must[[]core.Role](d, "roles.add", obj{"ProjectID": d.project("Shop", ""), "Folders": []obj{{"Path": t.TempDir(), "Agents": []string{"claude"}, "Home": work, "Name": "web"}}})
	eventually(t, "a note about the second Claude", func() bool { return d.shell.noted("signin:" + string(key)) })
	if got := d.state().SignedOut; !got[key] || len(got) != 1 {
		t.Errorf("want only the second Claude signed out, got %v", got)
	}
	if got := d.app.loginName(key); got != "Claude Code · work" {
		t.Errorf("want it called by its name, got %q", got)
	}
}

func TestLook_TellsHowAColleagueEndedATaskOfTheUser(t *testing.T) {
	t.Parallel()
	in := func(jobs ...core.Job) news {
		return news{names: namesOf("en", nil, nil, []core.Peer{{ID: "sara", Name: "Sara"}}), jobs: jobs}
	}
	card := func(state core.JobState, ended, reason string) core.Job {
		return core.Job{ID: "a", Num: 3, RoleID: "far", PeerID: "sara", Owner: "Sara", Direct: true, Manual: true, Title: "Cart", State: state, Ended: ended, Reason: reason,
			Names: map[string]string{"far": "Mobile"}, Log: []core.JobEntry{{Who: "sara", State: state}}}
	}
	for _, c := range []struct {
		name string
		to   core.Job
		want Note
	}{
		{"done", card(core.JobDone, "", ""), Note{Title: "Sara did your task", Subtitle: "Mobile", Body: "Cart"}},
		{"refused with a reason", card(core.JobDropped, core.EndRefused, "no time"), Note{Title: "Sara did not accept your task", Subtitle: "Cart", Body: "no time"}},
		{"dropped", card(core.JobDropped, core.EndDropped, ""), Note{Title: "Sara cancelled your task", Subtitle: "Mobile", Body: "Cart"}},
		{"closed", card(core.JobDropped, core.EndClosed, ""), Note{Title: "Your task ended with its channel", Subtitle: "Mobile", Body: "Cart"}},
	} {
		var n notifier
		n.look(in(card(core.JobInbox, "", "")))
		c.want.ID, c.want.Page = "job:a", "job:a"
		if notes, _, _, _ := n.look(in(c.to)); len(notes) != 1 || notes[0] != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, notes, c.want)
		}
		if notes, _, _, _ := n.look(in(c.to)); len(notes) != 0 {
			t.Errorf("%s: told twice: %+v", c.name, notes)
		}
	}
	for name, old := range map[string]core.Job{"done long ago": card(core.JobDone, "", ""), "dropped by the user": card(core.JobDropped, "", "")} {
		var n notifier
		n.look(in())
		if notes, _, _, _ := n.look(in(old)); len(notes) != 0 {
			t.Errorf("a board that arrives with a task %s: want no word, got %+v", name, notes)
		}
	}
}

func TestLook_IsQuietAboutAProjectThatWasSetAsideUnlessItAsksTheUser(t *testing.T) {
	t.Parallel()
	in := func(state core.JobState, ended string, forUser bool, peer string) news {
		return news{names: namesOf("en", nil, nil, []core.Peer{{ID: "sara", Name: "Sara"}}), settings: map[string]string{settingAside: `["shop"]`},
			jobs: []core.Job{{ID: "a", ProjectID: "shop", PeerID: peer, Manual: true, ForUser: forUser, State: state, Ended: ended, Log: []core.JobEntry{{Who: "sara", State: state}}}}}
	}
	for _, c := range []struct {
		name string
		to   news
		want int
	}{
		{"done by a colleague", in(core.JobDone, "", false, "sara"), 0},
		{"refused by a colleague", in(core.JobDropped, core.EndRefused, false, "sara"), 1},
		{"a question for the user", in(core.JobWaiting, "", true, ""), 1},
	} {
		n := notifier{}
		n.look(in(core.JobDoing, "", false, c.to.jobs[0].PeerID))
		if notes, _, _, _ := n.look(c.to); len(notes) != c.want {
			t.Errorf("%s: got %d notes, want %d: %+v", c.name, len(notes), c.want, notes)
		}
	}
}

func TestLook_CountsTheInviteOfAColleagueUntilItIsAnswered(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		invite core.Invite
		want   int
	}{
		"new":       {core.Invite{Status: core.Asked}, 1},
		"answered":  {core.Invite{Status: core.Accepted}, 0},
		"sent here": {core.Invite{Status: core.Asked, Here: true}, 0},
	} {
		var n notifier
		if _, _, got, _ := n.look(news{invites: []core.Invite{c.invite}, names: namesOf("en", nil, nil, nil)}); got != c.want {
			t.Errorf("%s: %d waiting, want %d", name, got, c.want)
		}
	}
}
