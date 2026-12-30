package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Serajian/kandoo/core"
)

// Host holds the open app and exchanges it: for the test mode, for a backup,
// and after everything was erased.
type Host struct {
	cfg  Config
	dir  string
	open func(test bool) (*App, error)
	life context.Context // until the program ends

	mu  sync.RWMutex // held for writing while the app is exchanged
	app *App

	small  sync.Mutex // for what follows
	link   string     // a kandoo:// link that waits for the user
	update Update
}

var errNotOpen = errors.New("Kandoo could not open its data")

// Start opens the data folder in the mode it was left in.
func Start(ctx context.Context, cfg Config, dir string) (*Host, error) {
	h := &Host{cfg: cfg, dir: dir, life: ctx}
	h.open = func(test bool) (*App, error) {
		if test {
			return open(ctx, cfg, h.testDir(), true)
		}
		return open(ctx, cfg, dir, false)
	}
	app, err := h.open(h.testMode())
	h.app = app
	return h, err
}

// Stop ends all work and closes the data.
func (h *Host) Stop() error {
	h.HangUp()
	h.cancelCalls()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.app == nil {
		return nil
	}
	h.app.stop()
	err := h.app.core.Close()
	h.app = nil
	return err
}

func (h *Host) testDir() string  { return strings.TrimRight(h.dir, "/") + " Test" }
func (h *Host) testMark() string { return filepath.Join(h.dir, "test-mode") }
func (h *Host) testMode() bool   { _, err := os.Stat(h.testMark()); return err == nil }

// HangUp ends a call while the way to the other Kandoo is still open.
func (h *Host) HangUp() {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.app != nil {
		h.app.hangUp()
	}
}

func (h *Host) cancelCalls() {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.app != nil {
		h.app.cancel()
	}
}

// exchange closes the app, lets between work on the closed data, and opens the
// app again. between has to close the core.
func (h *Host) exchange(between func(old *App) error) error {
	h.HangUp()
	h.cancelCalls()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.app == nil {
		return errNotOpen
	}
	h.app.stop()
	err := between(h.app)
	var openErr error
	h.app, openErr = h.open(h.testMode())
	h.cfg.Changed()
	return errors.Join(err, openErr)
}

func closeCore(old *App) error { return old.core.Close() }

// OpenLink takes a kandoo:// link from the system. The interface shows it.
func (h *Host) OpenLink(link string) {
	h.small.Lock()
	h.link = link
	h.small.Unlock()
	h.cfg.Changed()
}

// State is everything the interface shows.
func (h *Host) State(ctx context.Context) (State, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.app == nil {
		return State{}, errNotOpen
	}
	s, err := h.app.State(ctx)
	s.Speech = h.cfg.Speech.Packs()
	h.small.Lock()
	defer h.small.Unlock()
	s.Link, s.Update = h.link, h.update
	return s, err
}

// Call runs what the user asked for.
func (h *Host) Call(ctx context.Context, method string, args json.RawMessage) (any, error) {
	v, err := h.call(ctx, method, args)
	logFailed(ctx, h.cfg.Log, method, err)
	return v, err
}

func logFailed(ctx context.Context, log *slog.Logger, method string, err error) {
	if err == nil {
		return
	}
	level := slog.LevelInfo // the user is told, and can do something about it
	if codeOf(err) == "" {
		level = slog.LevelError
	}
	log.Log(ctx, level, "call failed", "method", method, "error", err)
}

func (h *Host) call(ctx context.Context, method string, args json.RawMessage) (any, error) {
	if m, ok := hostMethods[method]; ok {
		return m(h, ctx, args)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.app == nil {
		return nil, errNotOpen
	}
	ctx, cancel := h.app.within(ctx)
	defer cancel()
	return h.app.Call(ctx, method, args)
}

type hostMethod func(h *Host, ctx context.Context, args json.RawMessage) (any, error)

func onHost[A any](f func(h *Host, ctx context.Context, in A) (any, error)) hostMethod {
	return func(h *Host, ctx context.Context, args json.RawMessage) (any, error) {
		in, err := decode[A](args)
		if err != nil {
			return nil, err
		}
		return f(h, ctx, in)
	}
}

type none struct{}

var hostMethods map[string]hostMethod

func init() {
	hostMethods = map[string]hostMethod{
		"test.set":       onHost((*Host).setTest),
		"test.reset":     onHost((*Host).resetTest),
		"backup.restore": onHost((*Host).restore),
		"logout":         onHost((*Host).logout),
		"link.open": onHost(func(h *Host, _ context.Context, in struct{ Link string }) (any, error) {
			h.OpenLink(in.Link)
			return nil, nil
		}),
		"link.done":      onHost(func(h *Host, _ context.Context, _ none) (any, error) { h.OpenLink(""); return nil, nil }),
		"logs.read":      onHost((*Host).readLogs),
		"logs.save":      onHost((*Host).saveLogs),
		"guide.read":     onHost((*Host).readGuide),
		"guide.ask":      onHost((*Host).askGuide),
		"speech.packs":   onHost(func(h *Host, _ context.Context, _ none) (any, error) { return h.cfg.Speech.Packs(), nil }),
		"speech.install": onHost((*Host).installSpeech),
		"speech.remove":  onHost((*Host).removeSpeech),
		"update.check":   onHost(func(h *Host, ctx context.Context, _ none) (any, error) { return h.CheckUpdate(ctx) }),
		"update.install": onHost(func(h *Host, ctx context.Context, _ none) (any, error) { return nil, h.InstallUpdate(ctx) }),
		"update.restart": onHost(func(h *Host, ctx context.Context, _ none) (any, error) { return nil, h.cfg.Shell.Restart(ctx) }),
	}
}

func (h *Host) setTest(ctx context.Context, in struct{ On bool }) (any, error) {
	if in.On == h.testMode() {
		return nil, nil
	}
	return nil, h.exchange(func(old *App) error {
		if in.On {
			return errors.Join(closeCore(old), os.WriteFile(h.testMark(), nil, 0o600))
		}
		// Folders with a role in the real data get its setup back right after this.
		err := old.uninstallAll(ctx)
		return errors.Join(err, closeCore(old), os.Remove(h.testMark()))
	})
}

func (h *Host) resetTest(ctx context.Context, _ none) (any, error) {
	erase := func(old *App) error {
		err := old.uninstallAll(ctx)
		return errors.Join(err, old.core.Erase(ctx))
	}
	if h.testMode() {
		return nil, h.exchange(erase)
	}
	if _, err := os.Stat(h.testDir()); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	c, err := core.Open(ctx, h.testDir(), h.cfg.Secrets(true)) // its folders were freed when the test mode ended
	if err != nil {
		return nil, err
	}
	return nil, c.Erase(ctx)
}

func (h *Host) restore(ctx context.Context, in struct{ Password string }) (any, error) {
	path, err := h.cfg.Shell.PickBackup()
	if err != nil || path == "" {
		return false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dir := h.dir
	if h.testMode() {
		dir = h.testDir()
	}
	return true, h.exchange(func(old *App) error {
		secrets := old.core.Secrets()
		if err := closeCore(old); err != nil {
			return err
		}
		return core.Restore(dir, secrets, f, in.Password)
	})
}

func (h *Host) logout(ctx context.Context, in struct{ Wipe bool }) (any, error) {
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app == nil {
		return nil, errNotOpen
	}
	err := app.net.Logout(ctx)
	if !in.Wipe {
		return nil, err
	}
	if err != nil { // being offline is no reason to keep the messages
		h.cfg.Log.WarnContext(ctx, "log out of Tailscale", "error", err)
	}
	return nil, h.exchange(func(old *App) error {
		err := old.uninstallAll(ctx)
		if err != nil {
			h.cfg.Log.WarnContext(ctx, "clean the folders of the roles", "error", err)
		}
		return errors.Join(old.core.Erase(ctx), h.cfg.Logs.Clear(), h.cfg.Speech.Clear())
	})
}

func (a *App) uninstallAll(ctx context.Context) error {
	roles, err := a.core.Roles(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range roles {
		if !r.Removed && r.DeviceID == "" {
			errs = append(errs, a.agents.Uninstall(ctx, r))
		}
	}
	return errors.Join(errs...)
}
