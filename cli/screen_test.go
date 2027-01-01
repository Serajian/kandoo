package cli_test

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Serajian/kandoo/cli"
	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/creack/pty"
)

type glass struct { // what the user has before them
	mu  sync.Mutex
	all bytes.Buffer
}

func (g *glass) Write(b []byte) (int, error) { g.mu.Lock(); defer g.mu.Unlock(); return g.all.Write(b) }
func (g *glass) String() string              { g.mu.Lock(); defer g.mu.Unlock(); return g.all.String() }

// shows waits for a text: what was written is read a moment later.
func (g *glass) shows(text string) bool {
	for range 500 {
		if strings.Contains(g.String(), text) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// terminal runs a script the way Kandoo opens an agent.
func (w world) terminal(t *testing.T, script string) (keyboard *os.File, seen *glass, status <-chan int) {
	t.Helper()
	outer, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { outer.Close(); tty.Close() })
	if err := pty.Setsize(outer, &pty.Winsize{Rows: 20, Cols: 70}); err != nil {
		t.Fatal(err)
	}
	seen = &glass{}
	go io.Copy(seen, outer)
	done := make(chan int, 1)
	go func() {
		done <- cli.Run(t.Context(), cli.Env{Args: []string{"screen", "/bin/sh", "-c", script}, Dir: w.core.Dir(), Folder: w.api.Folder, Stdin: tty, Stdout: tty, Stderr: tty})
	}()
	return outer, seen, done
}

func (w world) waits(t *testing.T, ok func([]agent.Screen) bool) []agent.Screen {
	t.Helper()
	for range 600 {
		all, err := w.server.Screens(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if ok(all) {
			return all
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the screen does not get there")
	return nil
}

func one(all []agent.Screen) bool  { return len(all) == 1 }
func none(all []agent.Screen) bool { return len(all) == 0 }

func ends(t *testing.T, status <-chan int) int {
	t.Helper()
	select {
	case s := <-status:
		return s
	case <-time.After(10 * time.Second):
		t.Fatal("the session does not end")
		return 0
	}
}

func TestScreen_ShowsAQuestionOfTheTerminalAndPressesTheKeyOfTheUser(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	keyboard, _, status := w.terminal(t, `printf 'loading\033[2J\033[H\033[1mTrust it?\033[0m\n\n> Yes\n  No'; stty size; read a; echo "first <$a>"; read b; echo "second <$b>"; exit 3`)
	first := w.waits(t, one)[0]
	if want := "Trust it?\n\n> Yes\n  No20 70"; first.Text != want || first.RoleID != w.api.ID {
		t.Errorf("want %q of the role, got %+v", want, first)
	}
	if _, err := w.server.Press(t.Context(), first.ID, "other", "enter"); err == nil {
		t.Error("want no key for a screen the user has not seen")
	}
	if _, err := w.server.Press(t.Context(), first.ID, first.Seen, "y"); err == nil {
		t.Error("want no other keys than those to choose with")
	}
	next, err := w.server.Press(t.Context(), first.ID, first.Seen, "enter")
	if err != nil || next == nil {
		t.Fatalf("want what it asks next, got %v, %v", next, err)
	}
	if !strings.HasSuffix(next.Text, "first <>") || !next.Next || next.ID != first.ID {
		t.Errorf("want the next screen at once, got %+v", next)
	}
	if _, err := w.server.Press(t.Context(), first.ID, first.Seen, "enter"); err == nil {
		t.Error("want no second key for a screen that is over")
	}
	w.server.Aside(next.ID, next.Seen)
	w.waits(t, none)
	if _, err := io.WriteString(keyboard, "\r"); err != nil {
		t.Fatal(err)
	}
	if got := ends(t, status); got != 3 {
		t.Errorf("want the status of the agent, got %d", got)
	}
}

func TestScreen_LetsTheKeyboardAndTheEndThrough(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	keyboard, seen, status := w.terminal(t, `printf 'name? '; read a; printf '\033[31mhello %s\033[0m\n' "$a"; sleep 30 & exit 3`)
	w.waits(t, one)
	if _, err := io.WriteString(keyboard, "سلام\r"); err != nil {
		t.Fatal(err)
	}
	if got := ends(t, status); got != 3 || !seen.shows("\x1b[31mhello سلام\x1b[0m") {
		t.Errorf("want status 3 and every byte of the agent, got %d, %q", got, seen)
	}
	w.waits(t, none)
}

func TestScreen_OfASessionThatHasStartedCountsOnlyWithAQuestion(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	keyboard, _, _ := w.terminal(t, `echo $$; read a; printf 'Which model?\n> One\n\nEnter to confirm · Esc to cancel'; read a`)
	x := w.waits(t, one)[0]
	pid, err := strconv.Atoi(x.Text)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.core.StartSession(t.Context(), core.Session{ID: "s1", RoleID: w.api.ID, Agent: core.Claude, PID: pid}); err != nil {
		t.Fatal(err)
	}
	w.waits(t, none)
	if _, err := w.server.Press(t.Context(), x.ID, x.Seen, "enter"); err == nil {
		t.Error("want no key for a session that stands at its prompt")
	}
	if _, err := io.WriteString(keyboard, "\r"); err != nil {
		t.Fatal(err)
	}
	if got := w.waits(t, one)[0]; !strings.Contains(got.Text, "Which model?") {
		t.Errorf("want the question, got %q", got.Text)
	}
}

func TestScreen_GoesOnWhenTheAgentStopsItself(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	_, seen, status := w.terminal(t, `kill -STOP $$; echo back; exit 3`)
	if got := ends(t, status); got != 3 || !seen.shows("back") {
		t.Errorf("want ctrl-Z to leave no dead window, got %d, %q", got, seen)
	}
}
