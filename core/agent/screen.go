package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Serajian/kandoo/core"
)

// Screen is what stands in the terminal of a session that Kandoo opened, while
// that session waits for a key.
type Screen struct {
	ID     string // of the terminal
	RoleID string
	JobID  string // the task that goes to the session, or ""
	Text   string
	Seen   string // stands for this text, so that no key goes to another one
	Next   bool   // the user has just answered the one before it
}

// Keys are all that Kandoo passes on to a terminal: enough to choose an answer,
// and nothing to write with.
var Keys = []string{"enter", "up", "down", "esc"}

// still is a screen that has stopped moving. It lasts as long as the request of
// its terminal, which ends with the next change there.
type still struct {
	Screen
	run   string
	pid   int // of the agent, which leads all that runs in the terminal
	at    time.Time
	keys  chan string
	aside bool
}

func seen(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// screen holds the request of a terminal that stands still, until the user
// presses a key in Kandoo. That key is the answer.
func (s *Server) screen(ctx context.Context, role core.Role, r Request) (string, error) {
	if r.Name == "" || r.PID <= 0 || len(r.Body) > maxAsk {
		return "", fmt.Errorf("screen: %w", core.ErrInvalid)
	}
	x := &still{Screen: Screen{ID: r.Name, RoleID: role.ID, Text: r.Body, Seen: seen(r.Body)}, run: r.Run, pid: r.PID, at: time.Now(), keys: make(chan string)}
	s.mu.Lock()
	if run := s.runs[r.Run]; run != nil && !run.arrived {
		x.JobID = run.JobID
	}
	if time.Since(s.pressed[x.ID]) < 10*time.Second { // the user is at it, and need not wait for the next question
		x.at, x.Next = time.Time{}, true
	}
	s.screens[x.ID] = x
	s.mu.Unlock()
	timer := time.AfterFunc(time.Until(x.at.Add(s.ScreenDelay)), s.Changed)
	defer timer.Stop()
	defer func() {
		s.mu.Lock()
		if s.screens[x.ID] == x {
			delete(s.screens, x.ID)
		}
		s.mu.Unlock()
		if time.Since(x.at) >= s.ScreenDelay {
			s.Changed()
		}
	}()
	select {
	case key := <-x.keys:
		return key, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// question is how the last lines of a window with choices read. Without it a
// session that has started only stands at its prompt.
// shortcut: known by the words of Claude Code, look at them again when it says them differently.
var question = regexp.MustCompile(`(?i)\b(enter|return) to (confirm|select|continue|submit)|\bpress enter|\besc to (cancel|exit|go back|close|reject|keep|skip)`)

func asksSomething(text string) bool {
	lines := slices.DeleteFunc(strings.Split(text, "\n"), func(l string) bool { return strings.TrimSpace(l) == "" })
	return question.MatchString(strings.Join(lines[max(0, len(lines)-4):], "\n"))
}

// Screens are the terminals that wait for the user, the oldest first. What the
// hooks have brought to Kandoo already is not among them.
func (s *Server) Screens(ctx context.Context) ([]Screen, error) {
	s.mu.Lock()
	all := []still{}
	for _, x := range s.screens {
		if !x.aside && time.Since(x.at) >= s.ScreenDelay {
			all = append(all, *x)
		}
	}
	asked := map[string]bool{}
	for _, a := range s.asks {
		asked[a.session] = true
	}
	s.mu.Unlock()
	out := []Screen{}
	if len(all) == 0 {
		return out, nil
	}
	sessions, err := s.core.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(all, func(a, b still) int { return a.at.Compare(b.at) })
	for _, x := range all {
		started, here := false, false
		for _, o := range sessions {
			if o.PID <= 0 || o.RoleID != x.RoleID {
				continue
			}
			if leader, err := unix.Getsid(o.PID); err == nil && leader == x.pid {
				started, here = true, here || asked[o.ID]
			}
		}
		if here || started && !asksSomething(x.Text) {
			continue
		}
		out = append(out, x.Screen)
	}
	return out, nil
}

// Press gives a key to a terminal, when it still shows what the user has seen.
// It gives what the terminal asks next, or nil when that does not come at once.
func (s *Server) Press(ctx context.Context, id, saw, key string) (*Screen, error) {
	if !slices.Contains(Keys, key) {
		return nil, fmt.Errorf("key %q: %w", key, core.ErrNotAllowed)
	}
	if now, err := s.asksNow(ctx, id); err != nil {
		return nil, err
	} else if now == nil || now.Seen != saw {
		return nil, fmt.Errorf("screen: %w", core.ErrNotFound)
	}
	s.mu.Lock()
	x := s.screens[id]
	s.mu.Unlock()
	if x == nil || x.Seen != saw {
		return nil, fmt.Errorf("screen: %w", core.ErrNotFound)
	}
	select {
	case x.keys <- key:
	case <-time.After(time.Second): // another press came first
		return nil, fmt.Errorf("screen: %w", core.ErrNotFound)
	}
	s.mu.Lock()
	for old, at := range s.pressed {
		if time.Since(at) > time.Minute {
			delete(s.pressed, old)
		}
	}
	s.pressed[id] = time.Now()
	s.mu.Unlock()
	for range 50 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		s.mu.Lock()
		next := s.screens[id]
		s.mu.Unlock()
		if next != nil && next != x {
			break
		}
	}
	return s.asksNow(ctx, id)
}

// asksNow is the screen of one terminal, or nil when it does not wait for the user.
func (s *Server) asksNow(ctx context.Context, id string) (*Screen, error) {
	all, err := s.Screens(ctx)
	if i := slices.IndexFunc(all, func(x Screen) bool { return x.ID == id }); i >= 0 {
		return &all[i], err
	}
	return nil, err
}

// Aside puts a screen out of sight until it shows something else.
func (s *Server) Aside(id, saw string) {
	s.mu.Lock()
	if x := s.screens[id]; x != nil && x.Seen == saw {
		x.aside = true
	}
	s.mu.Unlock()
	s.Changed()
}
