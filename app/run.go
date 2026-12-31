package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

// settingCommands holds the locked commands that the user lets Kandoo start, one
// list for all projects: a JSON object with the name of each, and whether it
// asks a second time. The Mac alone can change it.
const settingCommands = "commands"

func allowedCommands(settings map[string]string) map[string]bool {
	out := map[string]bool{}
	_ = json.Unmarshal([]byte(settings[settingCommands]), &out) // empty until one is allowed
	return out
}

// commandHome is the config folder of the Claude that works for a role.
func commandHome(r core.Role) (home string, ok bool) {
	if r.DefaultAgent == core.Claude {
		return r.Home, true
	}
	return "", slices.Contains(r.Agents, core.Claude)
}

// commands lists what can be started: every locked command of the user, or for
// a role only those they allowed.
func (a *App) commands(ctx context.Context, in struct{ RoleID string }) (any, error) {
	usual := filepath.Join(a.Home, ".claude")
	dirs := append([]string{usual}, a.homesOf(core.Claude)...)
	if in.RoleID != "" {
		r, err := a.hereRole(ctx, in.RoleID)
		if err != nil {
			return nil, err
		}
		home, ok := commandHome(r)
		if !ok {
			return []agent.Command{}, nil
		}
		if dirs = dirs[:1]; home != "" {
			dirs = []string{home}
		}
	}
	settings, err := a.core.Settings(ctx)
	if err != nil {
		return nil, err
	}
	allowed, seen, out := allowedCommands(settings), map[string]bool{}, []agent.Command{}
	for _, dir := range dirs {
		for _, c := range agent.Commands(os.DirFS(dir), os.DirFS) {
			if _, on := allowed[c.Name]; seen[c.Name] || in.RoleID != "" && !on {
				continue
			}
			seen[c.Name] = true
			out = append(out, c)
		}
	}
	return out, nil
}

// hereRole is a role that works on this Mac.
func (a *App) hereRole(ctx context.Context, id string) (core.Role, error) {
	roles, err := a.core.Roles(ctx)
	if err != nil {
		return core.Role{}, err
	}
	i := slices.IndexFunc(roles, func(r core.Role) bool { return r.ID == id && !r.Removed })
	if i < 0 {
		return core.Role{}, fmt.Errorf("role: %w", core.ErrNotFound)
	}
	if roles[i].DeviceID != "" {
		return core.Role{}, core.ErrElsewhere
	}
	return roles[i], nil
}

type runCommand struct {
	ID      string // of this press of the button: the same one again opens nothing
	RoleID  string
	JobID   string // the task that goes along, or ""
	Command string // with all that follows it
	Sure    bool   // the user said yes a second time
	phone   bool
}

// Ran says what came of a command.
type Ran struct {
	State   string        // runOpen, runSure or runBusy
	Session *core.Session // the one that is busy, nil while one is just opening
}

const (
	runOpen = "open"
	runSure = "sure" // nothing happened yet, it wants a second yes
	runBusy = "busy" // nothing happened, somebody works in that folder
)

// runCommand opens a new session with a command. Only the pages of the user come
// here: nothing that an agent, a colleague or a task says calls it.
func (a *App) runCommand(ctx context.Context, in runCommand) (any, error) {
	if in.ID == "" || len(in.ID) > 64 {
		return nil, fmt.Errorf("a command needs the id of its press: %w", core.ErrInvalid)
	}
	names, err := core.CommandNames(in.Command)
	if err != nil {
		return nil, err
	}
	settings, err := a.core.Settings(ctx)
	if err != nil {
		return nil, err
	}
	allowed, twice := allowedCommands(settings), false
	for _, name := range names {
		again, ok := allowed[name]
		if !ok {
			return nil, fmt.Errorf("command %s is not on the list of the user: %w", name, core.ErrNotAllowed)
		}
		twice = twice || again || agent.Serious(name)
	}
	r, err := a.hereRole(ctx, in.RoleID)
	if err != nil {
		return nil, err
	}
	home, ok := commandHome(r)
	if !ok {
		return nil, fmt.Errorf("only Claude Code has these commands: %w", core.ErrInvalid)
	}
	r.Home = home

	a.runMu.Lock() // two presses at once see each other
	defer a.runMu.Unlock()
	if a.server.Expected(in.ID) {
		return Ran{State: runOpen}, nil
	}
	if in.JobID != "" {
		if err := a.core.CanRun(ctx, in.JobID, r.ID); err != nil {
			return nil, err
		}
	}
	if twice && !in.Sure {
		return Ran{State: runSure}, nil
	}
	open, err := a.core.RoleSessions(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(open, func(s core.Session) bool { return s.Busy }); i >= 0 {
		return Ran{State: runBusy, Session: &open[i]}, nil
	}
	if a.server.Opening(r.ID) {
		return Ran{State: runBusy}, nil
	}
	run := agent.Run{ID: in.ID, RoleID: r.ID, JobID: in.JobID, Command: in.Command, Phone: in.phone}
	a.server.Expect(run)
	if err := a.OpenCommand(ctx, a.core.Dir(), r, run); err != nil {
		a.server.Forget(in.ID)
		return nil, err
	}
	a.Log.InfoContext(ctx, "a session with a command was opened", "role", r.ID, "command", names) // what follows it is the user's
	return Ran{State: runOpen}, nil
}
