// Package cli is the kandoo command: the way for agents and their hooks to
// reach the running app.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var usage = `kandoo lets the agent of this folder talk to other projects.

  kandoo channels                 who this folder can write to, with their role cards; read before you send
  kandoo check                    take new messages and see what is still open
  kandoo send -kind question -channel ID -title "…" [-body "…"] [-urgent] [-file PATH]…
  kandoo send -kind answer -reply-to MESSAGE -title "…" [-body "…"]
  kandoo read MESSAGE             the whole thread of a message
  kandoo remind MESSAGE           remind the other side of a message that waits
  kandoo card [TEXT]              show the role card of this folder, or propose a new one
  kandoo role [-name NAME] [-avatar AVATAR]   rename this role or change its avatar

Kinds: question, answer, task, result, status, notice, cancel.
Avatars: ` + strings.Join(core.Marks, ", ") + `, or auto.
With "-body -" the text is read from standard input. The Kandoo app must be open.
`

// Env is what the command needs from its surroundings.
type Env struct {
	Args           []string
	Dir            string // data folder of the app
	Folder         string // where the command runs
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// Main runs the command and returns its exit status.
func Main(ctx context.Context) int {
	dir, err := DataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "kandoo:", err)
		return 1
	}
	folder, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "kandoo:", err)
		return 1
	}
	return Run(ctx, Env{Args: os.Args[1:], Dir: dir, Folder: folder, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
}

// DataDir is where Kandoo keeps its data, KANDOO_DIR when that is set.
func DataDir() (string, error) {
	if dir := os.Getenv("KANDOO_DIR"); dir != "" {
		return dir, nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "Kandoo"), err
}

func Run(ctx context.Context, e Env) int {
	// Ahead of the command, because hooks and MCP entries carry the folder of
	// the mode they were installed in.
	if len(e.Args) > 1 && e.Args[0] == "-dir" {
		e.Dir, e.Args = e.Args[1], e.Args[2:]
	}
	if len(e.Args) == 0 || slices.Contains([]string{"help", "-h", "--help"}, e.Args[0]) {
		fmt.Fprint(e.Stdout, usage)
		return 0
	}
	client := agent.NewClient(e.Dir)
	name, args := e.Args[0], e.Args[1:]
	switch name {
	case "mcp":
		if err := serveMCP(ctx, client, e.Folder, &mcp.StdioTransport{}); err != nil && !errors.Is(err, io.EOF) {
			fmt.Fprintln(e.Stderr, "kandoo:", err)
			return 1
		}
		return 0
	case "hook":
		return hook(ctx, client, e, args)
	}
	op, req, err := parse(name, args, e)
	if err == nil {
		req.Folder = e.Folder
		var text string
		if text, err = client.Do(ctx, op, req); err == nil {
			fmt.Fprintln(e.Stdout, text)
			return 0
		}
	}
	fmt.Fprintln(e.Stderr, "kandoo:", err)
	return 1
}

func parse(name string, args []string, e Env) (op string, r agent.Request, err error) {
	switch name {
	case "channels", "check":
		return name, r, nil
	case "read", "remind":
		if len(args) != 1 {
			return "", r, fmt.Errorf("%s needs one message id", name)
		}
		r.Message = args[0]
		return name, r, nil
	case "card":
		r.Card = strings.Join(args, " ")
		return name, r, nil
	case "role":
		fs := flag.NewFlagSet("role", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&r.Name, "name", "", "")
		fs.StringVar(&r.Avatar, "avatar", "", "")
		if err := fs.Parse(args); err != nil {
			return "", r, err
		}
		if fs.NArg() > 0 {
			return "", r, fmt.Errorf("unexpected argument %q", fs.Arg(0))
		}
		return name, r, nil
	case "send":
		fs := flag.NewFlagSet("send", flag.ContinueOnError)
		fs.SetOutput(io.Discard) // the error is printed once, by the caller
		fs.StringVar(&r.Kind, "kind", "", "")
		fs.StringVar(&r.Channel, "channel", "", "")
		fs.StringVar(&r.Message, "reply-to", "", "")
		fs.StringVar(&r.Title, "title", "", "")
		fs.StringVar(&r.Body, "body", "", "")
		fs.StringVar(&r.Session, "session", "", "")
		fs.BoolVar(&r.Urgent, "urgent", false, "")
		fs.Func("file", "", func(p string) error { r.Files = append(r.Files, inFolder(e.Folder, p)); return nil })
		if err := fs.Parse(args); err != nil {
			return "", r, err
		}
		if fs.NArg() > 0 {
			return "", r, fmt.Errorf("unexpected argument %q", fs.Arg(0))
		}
		if r.Body == "-" {
			raw, err := io.ReadAll(e.Stdin)
			if err != nil {
				return "", r, err
			}
			r.Body = string(raw)
		}
		return name, r, nil
	}
	return "", r, fmt.Errorf("unknown command %q, see kandoo help", name)
}

// inFolder makes a path absolute. The app runs somewhere else, and the agent
// may have started below the role folder.
func inFolder(folder, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(folder, path)
}

// hookInput is what Claude Code and Codex both write to a hook.
type hookInput struct {
	SessionID string `json:"session_id"`
	Folder    string `json:"cwd"`
	Event     string `json:"hook_event_name"`
	Prompt    string `json:"prompt"`
	Source    string `json:"source"`
	Title     string `json:"session_title"` // only a name somebody gave it
}

// hook runs inside every turn of an agent, so nothing it meets may disturb the
// agent: it stays silent when Kandoo is closed or the folder is no role.
func hook(ctx context.Context, client *agent.Client, e Env, args []string) int {
	if len(args) == 0 {
		return 0
	}
	var in hookInput
	if err := json.NewDecoder(e.Stdin).Decode(&in); err != nil || in.SessionID == "" {
		return 0
	}
	// The project folder stays the same while the agent changes directories.
	folder := in.Folder
	if p := os.Getenv("CLAUDE_PROJECT_DIR"); p != "" {
		folder = p
	}
	r := agent.Request{Folder: folder, Session: in.SessionID, Agent: args[0], Home: agentHome(core.Agent(args[0])), Event: in.Event, Prompt: in.Prompt, Source: in.Source, Title: in.Title}
	if slices.Contains(args[1:], "wait") {
		return wait(ctx, client, e, r)
	}
	if in.Event == "SessionStart" {
		r.PID = agentPID(args[0])
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	text, err := client.Do(ctx, "hook", r)
	if err != nil || text == "" {
		return 0
	}
	json.NewEncoder(e.Stdout).Encode(map[string]any{
		"hookSpecificOutput": map[string]string{"hookEventName": in.Event, "additionalContext": text},
	})
	return 0
}

// agentHome names the config folder the agent runs with, "" for the usual one.
func agentHome(a core.Agent) string {
	dir := os.Getenv(a.HomeVar())
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(dir)
	if home, err := os.UserHomeDir(); err == nil && dir == filepath.Join(home, "."+string(a)) {
		return ""
	}
	return dir
}

// wait stays in the background of an idle Claude Code session. Status 2 wakes
// it up, with what is on standard error as the reason.
func wait(ctx context.Context, client *agent.Client, e Env, r agent.Request) int {
	if r.Event == "SessionStart" && r.Source == "compact" {
		return 0 // in the middle of a turn, its Stop brings the next wait
	}
	parent := os.Getppid()
	told := r.Event != "Stop"
	for os.Getppid() == parent { // an agent that is gone leaves its hooks behind
		if !told {
			_, err := client.Do(ctx, "hook", r)
			told = err == nil
		}
		text, err := client.Do(ctx, "wait", r)
		if text != "" {
			fmt.Fprintln(e.Stderr, text)
			return 2
		}
		if err == nil {
			return 0
		}
		if ctx.Err() != nil {
			return 0
		}
		// Kandoo is closed or was restarted: try again, it may come back.
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(5 * time.Second):
		}
	}
	return 0
}

// agentPID walks up to the process of the agent, so that Kandoo notices a
// session that died without a word. 0 means unknown.
func agentPID(name string) int {
	pid := os.Getppid()
	for range 6 {
		out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			return 0
		}
		parent, comm, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
		if strings.Contains(filepath.Base(strings.TrimSpace(comm)), name) {
			return pid
		}
		if pid, err = strconv.Atoi(parent); err != nil || pid <= 1 {
			return 0
		}
	}
	return 0
}
