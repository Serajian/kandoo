package agent

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/Serajian/kandoo/core"
)

// Deliverer does what a hook cannot: it queues messages into open Codex
// sessions, opens a session where the user allowed that, and forgets sessions
// whose program is gone. Claude Code sessions fetch their messages themselves.
type Deliverer struct {
	Core   *core.Core
	Log    *slog.Logger
	Queue  func(ctx context.Context, folder string, s core.Session, text string) error
	Open   func(ctx context.Context, role core.Role) error
	failed map[string]time.Time // Codex sessions that took nothing, by id
	opened map[string]time.Time // roles that got a new session, by id
}

// NewDeliverer takes how a session is opened for a role.
func NewDeliverer(c *core.Core, log *slog.Logger, open func(context.Context, core.Role) error) *Deliverer {
	d := &Deliverer{Core: c, Log: log, Open: open, failed: map[string]time.Time{}, opened: map[string]time.Time{}}
	d.Queue = func(ctx context.Context, folder string, s core.Session, text string) error {
		return runIn(ctx, folder, core.Codex, s.Home, "queue", "--thread", s.ID, "--message", text)
	}
	return d
}

// Run works until ctx ends.
func (d *Deliverer) Run(ctx context.Context) {
	changed, stop := d.Core.Watch()
	defer stop()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		if err := d.Step(ctx); err != nil && ctx.Err() == nil {
			d.Log.ErrorContext(ctx, "deliver messages", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-tick.C:
		}
	}
}

// Step looks at everything once.
func (d *Deliverer) Step(ctx context.Context) error {
	roles, err := d.Core.Roles(ctx)
	if err != nil {
		return err
	}
	roles = slices.DeleteFunc(roles, func(r core.Role) bool { return r.DeviceID != "" })
	sessions, err := d.Core.Sessions(ctx)
	if err != nil {
		return err
	}
	open := map[string]bool{}
	for _, s := range sessions {
		if !slices.ContainsFunc(roles, func(r core.Role) bool { return r.ID == s.RoleID }) {
			continue
		}
		if s.PID > 0 && errors.Is(syscall.Kill(s.PID, 0), syscall.ESRCH) {
			if err := d.Core.EndSession(ctx, s.ID); err != nil {
				return err
			}
			continue
		}
		open[s.RoleID] = true
		if s.Agent == core.Codex && !s.Busy && time.Since(d.failed[s.ID]) > time.Minute {
			if err := d.queue(ctx, s); err != nil {
				return err
			}
		}
	}
	for _, r := range roles {
		// The new session needs time to show up, and the user may close it at
		// once: never more than one window in ten minutes.
		if r.Removed || !r.OpenSession || open[r.ID] || time.Since(d.opened[r.ID]) < 10*time.Minute {
			continue
		}
		n, err := d.Core.Ready(ctx, r.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		d.opened[r.ID] = time.Now()
		if err := d.Open(ctx, r); err != nil {
			d.Log.ErrorContext(ctx, "open a session", "role", r.Name, "error", err)
		}
	}
	return nil
}

func (d *Deliverer) queue(ctx context.Context, s core.Session) error {
	m, err := d.Core.Claim(ctx, s.ID)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	n, err := readNames(ctx, d.Core)
	if err != nil {
		return errors.Join(err, d.Core.Unclaim(ctx, m.ID))
	}
	r := n.roles[s.RoleID]
	if err := d.Queue(ctx, r.Folder, s, n.deliver(d.Core, m)); err != nil {
		d.failed[s.ID] = time.Now()
		d.Log.ErrorContext(ctx, "queue a message into Codex", "session", s.ID, "error", err)
		return d.Core.Unclaim(ctx, m.ID)
	}
	return nil
}

// OpenTerminal starts the agent of a role in a window of the Terminal app.
func OpenTerminal(ctx context.Context, dir string, r core.Role) error {
	start := inSight(dir) + claude
	if r.DefaultAgent == core.Codex {
		// Codex has no session to queue into before its first turn.
		start = "codex " + quote("Check the Kandoo mailbox of this folder and handle what is there.")
	}
	return inTerminal(ctx, filepath.Join(dir, "open-"+r.ID+".command"), setHome(r.DefaultAgent, r.Home)+"cd "+quote(r.Folder)+" && exec "+start)
}

// setHome is the start of a shell command for an agent with another config folder.
func setHome(a core.Agent, home string) string {
	if home == "" {
		return ""
	}
	return "export " + a.HomeVar() + "=" + quote(home) + " && "
}

// inTerminal uses a command file, which needs no permission to control another app.
func inTerminal(ctx context.Context, path, command string) error {
	if err := os.WriteFile(path, []byte("#!/bin/zsh -il\n"+command+"\n"), 0o700); err != nil {
		return err
	}
	return exec.CommandContext(ctx, "/usr/bin/open", path).Run()
}
