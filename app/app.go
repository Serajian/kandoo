// Package app puts the core, the network, the storage and the agents together
// into the running Kandoo. It knows no UI toolkit: what it needs from the
// desktop around it comes in as a Shell.
package app

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/Serajian/kandoo/core/discover"
	"github.com/Serajian/kandoo/core/link"
	"github.com/Serajian/kandoo/core/speech"
	"github.com/Serajian/kandoo/core/store"
	"github.com/Serajian/kandoo/core/tailnet"
)

// Shell is the desktop around the app. A dialog the user cancelled returns "".
type Shell interface {
	OpenURL(url string) error
	Reveal(path string) error // shows a file without opening it
	PickFolder() (string, error)
	PickFiles() ([]string, error)
	PickBackup() (string, error)
	SaveAs(name string) (string, error)
	Copy(text string)
	Notify(Note)
	Withdraw(id string) // takes a notification back
	Badge(waiting int, trouble bool)
	Calling(rings, busy bool) // a call wants to be heard, and nothing may end the app during one
	OpenAtLogin(on bool) error
	CheckUpdate(ctx context.Context) (version, notes string, err error)
	InstallUpdate(ctx context.Context) error // gets it ready
	Restart(ctx context.Context) error       // into the version that is ready
}

// Network is how this Kandoo is reached. The real one is a tailnet.Net.
type Network interface {
	link.Network
	Run(ctx context.Context)
	State() tailnet.State
	Logout(ctx context.Context) error
	// ListenPacket opens the way for a call with the device at peer.
	ListenPacket(ctx context.Context, peer netip.Addr) (net.PacketConn, error)
	// ListenWeb opens the door for the browsers of the user's own devices, and
	// Own tells which of them calls from an address.
	ListenWeb(ctx context.Context) (net.Listener, error)
	Own(ctx context.Context, remote string) (tailnet.Peer, error)
	// ListenPhone opens the way for a call that one of these browsers has.
	ListenPhone(ctx context.Context) (net.PacketConn, error)
}

type Config struct {
	Version string
	Command string // the kandoo command that came with the app
	Home    string // where the agents keep the list of their folders
	Lang    string // the language of the system, fa or en
	Secrets func(test bool) core.Secrets
	Network func(dir, hostname string, changed func()) Network
	Shell   Shell
	Log     *slog.Logger
	Logs    *Logs // where Log ends up
	Speech  *speech.Store
	// HearsMac says that this Mac lets Kandoo listen to its other programs.
	HearsMac bool
	Pages    fs.FS  // the interface, for a phone
	Engine   fs.FS  // what turns speech into text, for a phone
	Changed  func() // the state is not what it was
	// SignedOut asks an agent whether the user has to sign in to it.
	SignedOut func(ctx context.Context, a core.Agent, home string) bool
	// OpenCommand opens a session of Claude Code, with a command or without.
	OpenCommand func(ctx context.Context, dir string, r core.Role, run agent.Run) error
	// WriteCard lets Claude suggest the card of a role.
	WriteCard func(ctx context.Context, r core.Role, project string) (string, error)
	// AskGuide lets Claude answer a question about Kandoo itself.
	AskGuide func(ctx context.Context, lang, page, question string) (agent.Help, error)
	// API talks to Tailscale with a token, tailnet.NewAPI when nil.
	API func(token string) tailnet.API
}

// App is one open data folder with everything that works on it.
type App struct {
	Config
	core   *core.Core
	net    Network
	hub    *link.Hub
	stores *store.Manager
	agents agent.Installer
	claude *agent.ClaudeApp
	server *agent.Server
	phones phones
	test   bool

	within func(context.Context) (context.Context, context.CancelFunc) // ends a call with the app
	cancel context.CancelFunc
	wg     sync.WaitGroup
	callMu sync.Mutex // the shell hears of a call in the right order
	runMu  sync.Mutex // one command after the other
	poke   chan struct{}

	moreCards chan struct{}

	askedEnd bool // when the token ends, only follow uses it

	mu         sync.Mutex
	tokens     map[string]string // the keychain is slow to ask
	repos      map[string]*watched
	problem    string            // why agents cannot reach this Kandoo
	syncing    bool              // the first round after the start is on its way
	pictured   bool              // the picture of the profile was asked for
	signedOut  map[login]bool    // what each agent in use said last
	homes      []discover.Home   // config folders of the agents next to the usual ones
	cards      []string          // roles whose card is being written, the first one right now
	cardErrors map[string]string // why the last try failed, by role
	reading    string            // the person whose chat is in front of the user
	calling    *liveCall         // the one call there is
	callOver   CallOver
}

func open(ctx context.Context, cfg Config, dir string, test bool) (*App, error) {
	c, err := core.Open(ctx, dir, cfg.Secrets(test))
	if err != nil {
		return nil, err
	}
	a := &App{Config: cfg, core: c, test: test, poke: make(chan struct{}, 1), moreCards: make(chan struct{}, 1),
		tokens: map[string]string{}, repos: map[string]*watched{}, cardErrors: map[string]string{}, syncing: true}
	a.phones = phones{app: a, http: pushClient, away: phoneAway, beat: ringBeat, streams: map[chan struct{}]string{}}
	command, err := copyCommand(cfg.Command, dir)
	if err != nil {
		cfg.Log.ErrorContext(ctx, "copy the kandoo command", "error", err)
		a.problem = err.Error()
	}
	a.homes = discover.Homes(cfg.Home)
	a.claude = agent.NewClaudeApp(os.DirFS(filepath.Join(cfg.Home, "Library", "Application Support", "Claude", "claude-code-sessions")))
	a.server = agent.NewServer(c)
	a.server.Changed = a.changed
	a.agents = agent.Installer{Command: command, Dir: dir, Homes: a.homesOf}
	a.net = cfg.Network(dir, hostname(c.DeviceName(ctx), test), a.changed)
	a.hub = link.NewHub(c, a.net, cfg.Version, cfg.Log)
	a.hub.Handle, a.hub.Hear = a.answer, a.hear
	a.stores = store.NewManager(c, a.hub.Online, cfg.Log)

	ctx, a.cancel = context.WithCancel(ctx)
	a.within = func(call context.Context) (context.Context, context.CancelFunc) {
		call, cancel := context.WithCancel(call)
		stop := context.AfterFunc(ctx, cancel)
		return call, func() { stop(); cancel() }
	}
	a.wg.Go(func() { a.serveAgents(ctx) })
	a.wg.Go(func() {
		agent.NewDeliverer(c, cfg.Log, func(ctx context.Context, r core.Role) error {
			_, err := a.openAgent(ctx, r, false, false)
			return err
		}).Run(ctx)
	})
	a.wg.Go(func() { a.net.Run(ctx) })
	a.wg.Go(func() { a.hub.Run(ctx) })
	a.wg.Go(func() { a.stores.Run(ctx) })
	a.wg.Go(func() { a.watchRepos(ctx) })
	a.wg.Go(func() { a.follow(ctx) })
	a.wg.Go(func() { a.installAll(ctx) })
	a.wg.Go(func() { a.watchSignIns(ctx) })
	a.wg.Go(func() { a.writeCards(ctx) })
	a.wg.Go(func() { a.firstRound(ctx) })
	return a, nil
}

// stop ends all work. The core stays open, for what comes after it.
func (a *App) stop() {
	a.cancel()
	a.wg.Wait()
	a.hangUp() // one that came in the last moment
}

func (a *App) changed() {
	select {
	case a.poke <- struct{}{}:
	default:
	}
}

const (
	roundFor = 15 * time.Second // no start waits longer
	reachFor = 3 * time.Second  // a device that is on answers sooner
)

// firstRound tells the window when the news that came while Kandoo was closed are
// in: from the own spaces and from the devices that are on.
func (a *App) firstRound(ctx context.Context) {
	defer func() {
		a.mu.Lock()
		a.syncing = false
		a.mu.Unlock()
		a.changed()
	}()
	ctx, cancel := context.WithTimeout(ctx, roundFor)
	defer cancel()
	select {
	case <-ctx.Done():
		return
	case <-a.stores.Looked():
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	var up time.Time
	for {
		n := a.net.State()
		if n.Running && up.IsZero() {
			up = time.Now()
		}
		// Without a network there is nobody to wait for.
		gone := n.LoginURL != "" || n.Approval || n.Error != "" || !up.IsZero() && time.Since(up) > reachFor
		done, err := a.hub.Settled(ctx, gone)
		if err != nil && ctx.Err() == nil {
			a.Log.WarnContext(ctx, "first round", "error", err)
		}
		if done || err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (a *App) serveAgents(ctx context.Context) {
	s := a.server
	s.SetAvatar = func(ctx context.Context, id, avatar string) error { return a.changeAvatar(ctx, id, avatar, "") }
	s.SetPhoto = a.agentPhoto
	if err := s.Serve(ctx); err != nil && ctx.Err() == nil {
		a.Log.ErrorContext(ctx, "listen for agents", "error", err)
		a.mu.Lock()
		a.problem = err.Error()
		a.mu.Unlock()
		a.changed()
	}
}

// installAll brings the folders up to date with this version and this mode.
func (a *App) installAll(ctx context.Context) {
	roles, err := a.core.Roles(ctx)
	if err != nil {
		a.Log.ErrorContext(ctx, "list roles", "error", err)
		return
	}
	for _, r := range roles {
		if !r.Removed && r.DeviceID == "" && ctx.Err() == nil {
			a.install(ctx, r)
		}
	}
}

// findHomes looks for the config folders again: the user may have set up one
// more Claude since.
func (a *App) findHomes() []discover.Home {
	now := discover.Homes(a.Home)
	a.mu.Lock()
	old := a.homes
	a.homes = now
	a.mu.Unlock()
	if !slices.Equal(old, now) {
		a.changed()
	}
	return now
}

func (a *App) homesOf(x core.Agent) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, h := range a.homes {
		if h.Agent == x {
			out = append(out, h.Dir)
		}
	}
	return out
}

// install shows on the role itself when it does not work.
func (a *App) install(ctx context.Context, r core.Role) error {
	text := ""
	if err := a.agents.Install(ctx, r); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		text = err.Error()
	}
	if text == r.InstallError {
		return nil
	}
	return a.core.SetInstallError(ctx, r.ID, text)
}

// follow does what a change asks for, and tells the interface about it.
func (a *App) follow(ctx context.Context) {
	changed, stop := a.core.Watch()
	defer stop()
	tick := time.NewTicker(30 * time.Second) // a snooze ends without a change
	defer tick.Stop()
	n := notifier{app: a}
	for {
		for _, step := range []func(context.Context) error{a.fillProfile, a.learnTokenEnd, a.remind, a.core.WipeClosedThreads, a.sweep, a.phones.tend, n.step} {
			if err := step(ctx); err != nil && ctx.Err() == nil {
				a.Log.ErrorContext(ctx, "after a change", "error", err)
			}
		}
		if ctx.Err() == nil {
			a.Changed()
			a.phones.changed()
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-a.poke:
		case <-tick.C:
		}
		select { // one change often comes with a few more
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// sweep deletes the copies in the own spaces of messages that were cleared.
func (a *App) sweep(ctx context.Context) error {
	kept, err := a.core.Kept(ctx)
	if err != nil || len(kept) == 0 {
		return err
	}
	all, err := a.core.Messages(ctx)
	if err != nil {
		return err
	}
	wiped := map[string]bool{}
	for _, m := range all {
		wiped[m.ID] = m.Wiped
		for _, f := range m.Files {
			wiped[f.ID] = m.Wiped
		}
	}
	var errs []error
	for _, k := range kept {
		if wiped[k.ID] {
			errs = append(errs, a.stores.Erase(ctx, k))
		}
	}
	return errors.Join(errs...)
}

// fillProfile takes the name and the picture from Tailscale. A name the user
// gave stays.
func (a *App) fillProfile(ctx context.Context) error {
	s := a.net.State()
	if !s.Running || s.Name == "" {
		return nil
	}
	p, err := a.core.Profile(ctx)
	if err != nil {
		return err
	}
	if p.Name != "" && p.Email == s.Login && (p.Avatar != "" || s.Avatar == "" || a.pictured) {
		return nil
	}
	a.pictured = true
	picture, err := fetchPicture(ctx, http.DefaultClient, s.Avatar)
	if err != nil {
		a.Log.InfoContext(ctx, "no picture for the profile", "error", err)
	}
	return a.core.SetProfile(ctx, cmp.Or(p.Name, s.Name), s.Login, picture)
}

const maxPicture = 64 << 10

// fetchPicture turns the picture into a part of the profile itself. An address
// would let its host see who opens Kandoo, and when.
func fetchPicture(ctx context.Context, hc *http.Client, address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" {
		return "", errors.New("no address of a picture")
	}
	if strings.HasSuffix(u.Host, "githubusercontent.com") {
		q := u.Query()
		q.Set("s", "96")
		u.RawQuery = q.Encode()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPicture+1))
	if err != nil {
		return "", err
	}
	kind := http.DetectContentType(raw)
	if resp.StatusCode != http.StatusOK || len(raw) > maxPicture || !strings.HasPrefix(kind, "image/") {
		return "", fmt.Errorf("no small picture there: %s, %s", resp.Status, kind)
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

// copyCommand gives the hooks a command that stays in its place when the app
// is moved or updated.
func copyCommand(from, dir string) (string, error) {
	to := filepath.Join(dir, "bin", "kandoo")
	src, err := os.Open(from)
	if err != nil {
		return to, err
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return to, err
	}
	// The old file may be running right now, so it is replaced and not changed.
	tmp, err := os.CreateTemp(filepath.Dir(to), "kandoo-*")
	if err != nil {
		return to, err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, src)
	if err := errors.Join(err, tmp.Chmod(0o700), tmp.Close()); err != nil {
		return to, err
	}
	return to, os.Rename(tmp.Name(), to)
}

// hostname is the name of this Kandoo in the network of the user.
func hostname(device string, test bool) string {
	name := strings.Trim(strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return '-'
	}, device), "-")
	name = strings.TrimSuffix("kandoo-"+name, "-")
	if len(name) > 50 {
		name = strings.TrimRight(name[:50], "-")
	}
	if test {
		name += "-test"
	}
	return name
}

// secret is a token of the user, "" when there is none.
func (a *App) secret(name string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v, ok := a.tokens[name]; ok {
		return v
	}
	v, err := a.core.Secrets().Get(name)
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		a.Log.Error("read the keychain", "name", name, "error", err)
		return ""
	}
	a.tokens[name] = v
	return v
}

func (a *App) setSecret(name, value string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var err error
	if value == "" {
		if err = a.core.Secrets().Delete(name); errors.Is(err, core.ErrNotFound) {
			err = nil
		}
	} else {
		err = a.core.Secrets().Set(name, value)
	}
	if err == nil {
		a.tokens[name] = value
	}
	return err
}
