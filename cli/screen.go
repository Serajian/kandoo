package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"charm.land/cvt"
	"github.com/creack/pty"
	"golang.org/x/term"

	"github.com/Serajian/kandoo/core/agent"
)

// keyCodes are what a terminal sends for the keys that Kandoo may press.
var keyCodes = map[string]string{"enter": "\r", "up": "\x1b[A", "down": "\x1b[B", "esc": "\x1b"}

const (
	stillAfter = 2 * time.Second        // a spinner moves more often than that
	nextAfter  = 500 * time.Millisecond // after a key from Kandoo, when somebody waits for what comes
	lookEvery  = 250 * time.Millisecond
	askAgain   = 5 * time.Second // while Kandoo is closed
)

// screen runs an agent in the terminal of the user and lets Kandoo see what
// stands there once it no longer moves. The agent and the user notice nothing of
// it: every byte goes through as it is.
func screen(ctx context.Context, client *agent.Client, e Env, args []string) int {
	in, out, ok := tty(e)
	if len(args) == 0 {
		fmt.Fprintln(e.Stderr, "kandoo: screen needs a command to run")
		return 1
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = e.Folder
	if !ok {
		return alone(e, cmd)
	}
	size, err := pty.GetsizeFull(in)
	if err != nil {
		return alone(e, cmd)
	}
	inner, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return alone(e, cmd)
	}
	defer inner.Close()
	if before, err := term.MakeRaw(int(in.Fd())); err == nil {
		defer term.Restore(int(in.Fd()), before)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resized, stopped := make(chan os.Signal, 1), make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	defer signal.Stop(resized)
	signal.Notify(stopped, syscall.SIGCHLD)
	defer signal.Stop(stopped)
	w := &watcher{client: client, inner: inner, fed: make(chan []byte, 1024), sizes: make(chan *pty.Winsize, 1),
		about: agent.Request{Folder: e.Folder, Name: rand.Text(), Run: os.Getenv(agent.RunVar), PID: cmd.Process.Pid}}
	go w.watch(ctx, size)
	go io.Copy(inner, in) // ends with the process
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopped: // ctrl-Z has no shell to go back to here, and the window would answer to nothing
				syscall.Kill(-cmd.Process.Pid, syscall.SIGCONT)
			case <-resized:
				if size, err := pty.GetsizeFull(in); err == nil && pty.Setsize(inner, size) == nil {
					select { // only the newest counts, and nobody may be looking
					case <-w.sizes:
					default:
					}
					w.sizes <- size
				}
			}
		}
	}()
	drawn := make(chan struct{})
	go func() {
		defer close(drawn)
		w.copy(out)
	}()
	stop := context.AfterFunc(ctx, func() { cmd.Process.Signal(syscall.SIGTERM) })
	err = cmd.Wait()
	stop()
	select { // what the agent left running may hold the terminal open
	case <-drawn:
	case <-time.After(500 * time.Millisecond):
	}
	return status(e, err)
}

// tty gives the terminal of the user, when there is one.
func tty(e Env) (in, out *os.File, ok bool) {
	in, ok = e.Stdin.(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return nil, nil, false
	}
	out, ok = e.Stdout.(*os.File)
	return in, out, ok
}

// alone runs the agent without Kandoo in between.
func alone(e Env, was *exec.Cmd) int {
	cmd := exec.Command(was.Args[0], was.Args[1:]...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = was.Dir, e.Stdin, e.Stdout, e.Stderr
	return status(e, cmd.Run())
}

func status(e Env, err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return max(exit.ExitCode(), 1)
	}
	fmt.Fprintln(e.Stderr, "kandoo:", err)
	return 1
}

// watcher follows what the agent draws. Nothing it does may hold up the agent.
type watcher struct {
	client *agent.Client
	inner  io.Writer
	about  agent.Request
	fed    chan []byte
	sizes  chan *pty.Winsize
}

func (w *watcher) copy(out io.Writer) {
	blind := false
	r, buf := w.inner.(io.Reader), make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return
			}
			if !blind {
				select {
				case w.fed <- append([]byte(nil), buf[:n]...):
				default: // the picture has a hole now, so it is no longer shown
					blind = true
					close(w.fed)
				}
			}
		}
		if err != nil {
			return
		}
	}
}

type pressed struct{ key, text string }

// watch draws the terminal once more for itself. Each text that stands still is
// one request to Kandoo, which ends when the text changes or a key comes back.
func (w *watcher) watch(ctx context.Context, size *pty.Winsize) {
	defer func() { _ = recover() }() // the session goes on without being seen
	emu := cvt.NewEmulator(max(int(size.Cols), 1), max(int(size.Rows), 1))
	go io.Copy(io.Discard, emu) // the real terminal answers the agent
	defer emu.Close()
	keys := make(chan pressed)
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	text, since, wait, moved := "", time.Now(), stillAfter, false
	var drop context.CancelFunc // ends the request about text
	forget := func() {
		if drop != nil {
			drop()
			drop = nil
		}
	}
	defer forget()
	look := func() {
		if now := screenText(emu); now != text {
			forget()
			text, since = now, time.Now()
		}
		moved = false
	}
	for {
		select {
		case <-ctx.Done():
			return
		case b, ok := <-w.fed:
			if !ok {
				return
			}
			emu.Write(b)
			moved = true
		case s := <-w.sizes:
			emu.Resize(max(int(s.Cols), 1), max(int(s.Rows), 1))
			moved = true
		case p := <-keys:
			look()
			if p.text == text {
				io.WriteString(w.inner, keyCodes[p.key])
				forget()
				since, wait = time.Now(), nextAfter
			}
		case <-tick.C:
			if moved {
				look()
			}
			if drop == nil && text != "" && time.Since(since) >= wait {
				one, end := context.WithCancel(ctx)
				drop, wait = end, stillAfter
				go w.tell(one, text, keys)
			}
		}
	}
}

// tell shows Kandoo a text until ctx ends, and waits for a key.
func (w *watcher) tell(ctx context.Context, text string, keys chan<- pressed) {
	r := w.about
	r.Body = text
	for {
		key, err := w.client.Do(ctx, "screen", r)
		if err == nil && keyCodes[key] != "" {
			select {
			case keys <- pressed{key, text}:
			case <-ctx.Done():
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(askAgain):
		}
	}
}

// screenText is what can be read, without the space around it.
func screenText(emu *cvt.Emulator) string {
	lines := strings.Split(emu.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \r")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}
