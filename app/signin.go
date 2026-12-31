package app

import (
	"context"
	"crypto/rand"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

const (
	askSignedIn  = 5 * time.Minute
	askSignedOut = 15 * time.Second // the warning goes soon after the sign-in
)

// login is an agent together with its config folder, as in "claude" or
// "claude /Users/ali/.claude-work".
type login string

func loginOf(a core.Agent, home string) login {
	return login(strings.TrimSpace(string(a) + " " + home))
}

func (l login) split() (core.Agent, string) {
	a, home, _ := strings.Cut(string(l), " ")
	return core.Agent(a), home
}

// watchSignIns keeps asking the agents in use whether the user is signed in to
// them. Without that nobody answers a message, and nothing says why.
func (a *App) watchSignIns(ctx context.Context) {
	changed, stop := a.core.Watch()
	defer stop()
	ready := a.findHomes() // the start installs for these
	for {
		if now := a.findHomes(); !slices.Equal(ready, now) {
			a.installAll(ctx) // the roles need their tools there too
			ready = now
		}
		out, err := a.askSignIns(ctx)
		if err != nil && ctx.Err() == nil {
			a.Log.ErrorContext(ctx, "ask the agents for their sign-in", "error", err)
		}
		pause := askSignedIn
		if out {
			pause = askSignedOut
		}
		wait := time.After(pause)
		for again := false; !again; {
			select {
			case <-ctx.Done():
				return
			case <-wait:
				again = true
			case <-changed:
				used, err := a.agentsInUse(ctx)
				again = err == nil && a.anyUnasked(used) // a new role
			}
		}
	}
}

// agentsInUse are the agents of the roles on this device. The value is true for
// those that get the messages of a role.
func (a *App) agentsInUse(ctx context.Context) (map[login]bool, error) {
	roles, err := a.core.Roles(ctx)
	if err != nil {
		return nil, err
	}
	used := map[login]bool{}
	for _, r := range roles {
		if r.Removed || r.DeviceID != "" {
			continue
		}
		for _, x := range r.Agents {
			if x == r.DefaultAgent {
				used[loginOf(x, r.Home)] = true
			} else if key := loginOf(x, ""); !used[key] {
				used[key] = false
			}
		}
	}
	return used, nil
}

func (a *App) anyUnasked(used map[login]bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for x := range used {
		if _, asked := a.signedOut[x]; !asked {
			return true
		}
	}
	return false
}

func (a *App) askSignIns(ctx context.Context) (anyOut bool, err error) {
	used, err := a.agentsInUse(ctx)
	if err != nil {
		return false, err
	}
	now := map[login]bool{}
	for x := range used {
		agent, home := x.split()
		now[x] = a.SignedOut(ctx, agent, home)
		anyOut = anyOut || now[x]
	}
	if ctx.Err() != nil {
		return false, nil // a cut off answer is none
	}
	a.mu.Lock()
	before := a.signedOut
	a.signedOut = now
	a.mu.Unlock()
	if maps.Equal(before, now) {
		return anyOut, nil
	}
	a.Log.InfoContext(ctx, "sign-ins changed", "signed_out", now)
	a.changed()
	return anyOut, a.tellSignIns(ctx, before, now, used)
}

// tellSignIns notifies only about an agent that gets messages. One that is
// merely installed next to it may well stay signed out.
func (a *App) tellSignIns(ctx context.Context, before, now, used map[login]bool) error {
	l := loader{ctx: ctx}
	settings, held := load(&l, a.core.Settings), load(&l, a.core.Snoozes)
	if l.err != nil {
		return l.err
	}
	n := names{fa: a.lang(settings) == "fa"}
	_, quiet := held[core.SnoozeAll]
	for x, out := range now {
		id := "signin:" + string(x)
		switch {
		case out && !before[x] && used[x] && !quiet:
			a.Shell.Notify(Note{ID: id, Title: n.say("به %s وارد نشده‌ای", "You are not signed in to %s", a.loginName(x)),
				Body: n.say("تا وارد نشوی به پیام‌ها جواب نمی‌دهد", "It cannot answer messages until you are")})
		case !out && before[x]:
			a.Shell.Withdraw(id)
		}
	}
	return nil
}

type openRole struct {
	ID    string
	Front bool // the user wants to go there
	phone bool
}

// openRole tells where it opened the agent, see openAgent.
func (a *App) openRole(ctx context.Context, in openRole) (any, error) {
	r, err := a.hereRole(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return a.openAgent(ctx, r, in.Front, in.phone)
}

const (
	inClaude   = "claude"
	inTerminal = "terminal"
)

// openAgent opens the session that the user has in the Claude app. Only a role
// without one gets a new session, in a Terminal window.
func (a *App) openAgent(ctx context.Context, r core.Role, front, phone bool) (string, error) {
	open, err := a.core.RoleSessions(ctx, r.ID)
	if err != nil {
		return "", err
	}
	if id := appSession(a.claude.Sessions(), r, open); id != "" {
		return inClaude, agent.OpenClaudeApp(ctx, id, front)
	}
	if !phone || r.DefaultAgent == core.Codex {
		return inTerminal, agent.OpenTerminal(ctx, a.core.Dir(), r)
	}
	run := agent.Run{ID: rand.Text(), RoleID: r.ID, Phone: true}
	a.server.Expect(run)
	if err := a.OpenCommand(ctx, a.core.Dir(), r, run); err != nil {
		a.server.Forget(run.ID)
		return "", err
	}
	return inTerminal, nil
}

// appSession is the session in the Claude app that would get the work of a role:
// the default one, or else the one of those open that was active last.
func appSession(all agent.AppSessions, r core.Role, open []core.Session) string {
	prefer := []string{r.DefaultSession}
	for _, s := range open {
		prefer = append(prefer, s.ID)
	}
	return all.Find(r, prefer...)
}

// deaf reports whether the session that would get the work of a role hears
// nothing of it.
func (a *App) deaf(r core.Role, open []core.Session) bool {
	if len(open) == 0 {
		return false
	}
	i := slices.IndexFunc(open, func(s core.Session) bool { return s.ID == r.DefaultSession })
	return a.server.Deaf(open[max(i, 0)])
}

// loginName is what the user calls it, as in "Claude Code · work".
func (a *App) loginName(l login) string {
	x, home := l.split()
	name := agentNames[string(x)]
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, h := range a.homes {
		if h.Agent == x && h.Dir == home {
			return name + " · " + h.Name
		}
	}
	return name
}

func (a *App) signIn(ctx context.Context, in struct {
	Agent core.Agent
	Home  string
}) error {
	return agent.SignIn(ctx, a.core.Dir(), in.Agent, in.Home)
}
