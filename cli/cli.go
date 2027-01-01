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
  kandoo tasks [-state STATE] [-search WORDS]   the board of this project, with -search the archive too
  kandoo task show N              read a task in full
  kandoo task new -title "…" [-body "…"] [-if "condition"]… [-urgent] [-after N]… [-open] [-start]
  kandoo task edit N [-step "…"]… [-done-step "…"]… [-report "…"] [-note "…"] [-title "…"] [-body "…"] [-if "…"]…
  kandoo task start N             take a task, when your user says so
  kandoo task wait N -reason "…"                       something outside Kandoo holds it up
  kandoo task wait N -after N… -for-reply MESSAGE…      goes on when those tasks are done and the replies there
  kandoo task wait N -for-user -reason "question" [-picture PATH]… -option "answer | what it means" [-picture PATH]… [-command "/command words"]
  kandoo task wait N -for-user -reason "question" -own-words   when there is nothing to choose from
  kandoo task ready N [-reason "…"]
  kandoo task drop N [-reason "…"]
  kandoo task finish N -report "…"
  kandoo task ok N                the result of a task you asked for is good
  kandoo task back N -reason "…" [-failed NUMBER]…
  kandoo role [-name NAME] [-avatar AVATAR | -photo PATH]   rename this role, change its avatar, or give it a picture of its own
  kandoo role -project [-avatar AVATAR | -photo PATH]       the same for the project of this role

Kinds: question, answer, task, result, status, notice, cancel.
A task needs at least one -if "condition": what must be true when it is done.
States: inbox, ready, doing, waiting, review, done, dropped.
Avatars: ` + strings.Join(core.Marks, ", ") + `, or auto.
A picture is a PNG, JPEG, GIF, WebP or SVG file. After an -option it shows that answer, before them the question.
A -command after an -option is one that only your user can start: choosing that answer opens a new session with it, which takes the task over.
A photo is a PNG or JPEG file inside this folder. Kandoo cuts a square out of its middle.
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
	case "screen":
		return screen(ctx, client, e, args)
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
		fs.Func("photo", "", func(p string) error { r.Photo = inFolder(e.Folder, p); return nil })
		fs.BoolVar(&r.Project, "project", false, "")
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
		fs.Func("if", "", func(s string) error { r.Checks = append(r.Checks, s); return nil })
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
	case "tasks":
		r.Job = &agent.Task{}
		fs := flag.NewFlagSet("tasks", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&r.Job.State, "state", "", "")
		fs.StringVar(&r.Job.Search, "search", "", "")
		if err := fs.Parse(args); err != nil {
			return "", r, err
		}
		if fs.NArg() > 0 {
			return "", r, fmt.Errorf("unexpected argument %q", fs.Arg(0))
		}
		return name, r, nil
	case "task":
		return parseTask(e.Folder, args)
	}
	return "", r, fmt.Errorf("unknown command %q, see kandoo help", name)
}

// taskOps are the words after "kandoo task", with the operation and the state
// each one stands for.
var taskOps = map[string][2]string{
	"show": {"task"}, "new": {"task_new"}, "edit": {"task_edit"}, "finish": {"task_finish"}, "ok": {"task_review"}, "back": {"task_review"},
	"start": {"task_move", "start"}, "wait": {"task_move", "waiting"}, "ready": {"task_move", "ready"}, "drop": {"task_move", "drop"},
}

func parseTask(folder string, args []string) (op string, r agent.Request, err error) {
	if len(args) == 0 {
		return "", r, errors.New("task needs a word: show, new, edit, start, wait, ready, drop, finish, ok or back")
	}
	verb, args := args[0], args[1:]
	what, ok := taskOps[verb]
	if !ok {
		return "", r, fmt.Errorf("unknown word %q after task, see kandoo help", verb)
	}
	t := &agent.Task{State: what[1], OK: verb == "ok"}
	r.Job = t
	if verb != "new" {
		if len(args) == 0 {
			return "", r, fmt.Errorf("task %s needs the number of a task", verb)
		}
		t.Task, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("task", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	text := func(name string, to **string) { fs.Func(name, "", func(s string) error { *to = &s; return nil }) }
	text("title", &t.Title)
	text("body", &t.Body)
	fs.Func("after", "", func(s string) error {
		if t.After == nil {
			t.After = &[]string{}
		}
		*t.After = append(*t.After, strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })...) // "" clears it
		return nil
	})
	fs.Func("for-reply", "", func(s string) error { t.Replies = append(t.Replies, s); return nil })
	fs.Func("option", "", func(s string) error {
		label, note, _ := strings.Cut(s, "|")
		t.Options = append(t.Options, core.Option{Label: strings.TrimSpace(label), Note: strings.TrimSpace(note)})
		return nil
	})
	fs.Func("command", "", func(s string) error {
		if len(t.Options) == 0 {
			return errors.New("it belongs to the -option before it")
		}
		t.Options[len(t.Options)-1].Command = s
		return nil
	})
	fs.Func("picture", "", func(p string) error { return addPicture(t, folder, p, len(t.Options)) }) // after an option it belongs to that
	fs.Func("if", "", func(s string) error {
		if t.Checks == nil {
			t.Checks = &[]string{}
		}
		*t.Checks = append(*t.Checks, s)
		return nil
	})
	step := func(done bool) func(string) error {
		return func(s string) error {
			if t.Steps == nil {
				t.Steps = &[]core.Check{}
			}
			*t.Steps = append(*t.Steps, core.Check{Text: s, Done: done})
			return nil
		}
	}
	fs.Func("step", "", step(false))
	fs.Func("done-step", "", step(true))
	fs.BoolFunc("urgent", "", func(s string) error {
		on, err := strconv.ParseBool(s)
		t.Urgent = &on
		return err
	})
	fs.BoolVar(&t.Open, "open", false, "")
	if verb == "new" {
		fs.BoolFunc("start", "", func(string) error { t.State = "start"; return nil })
	}
	fs.BoolVar(&t.ForUser, "for-user", false, "")
	fs.BoolVar(&t.OwnWords, "own-words", false, "")
	fs.StringVar(&t.Text, "reason", "", "")
	fs.StringVar(&t.Text, "report", "", "")
	fs.StringVar(&t.Note, "note", "", "")
	fs.StringVar(&r.Session, "session", "", "")
	fs.Func("failed", "", func(s string) error {
		n, err := strconv.Atoi(s)
		t.Failed = append(t.Failed, n)
		return err
	})
	if err := fs.Parse(args); err != nil {
		return "", r, err
	}
	if fs.NArg() > 0 {
		return "", r, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return what[0], r, nil
}

// addPicture reads a picture with the rights of the agent. It belongs to the
// answer with that number, or to the question for 0.
func addPicture(t *agent.Task, folder, path string, option int) error {
	path = inFolder(folder, path)
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a file", path)
	case info.Size() > core.MaxPictureMB<<20:
		return fmt.Errorf("%s is larger than %d MB", path, core.MaxPictureMB)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	t.Pictures = append(t.Pictures, core.Picture{Name: filepath.Base(path), Data: data, Option: option})
	return nil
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
	SessionID string          `json:"session_id"`
	Folder    string          `json:"cwd"`
	Event     string          `json:"hook_event_name"`
	Prompt    string          `json:"prompt"`
	Source    string          `json:"source"`
	Title     string          `json:"session_title"` // only a name somebody gave it
	Tool      string          `json:"tool_name"`
	Input     json.RawMessage `json:"tool_input"`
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
	r := agent.Request{Folder: folder, Session: in.SessionID, Agent: args[0], Home: agentHome(core.Agent(args[0])), Event: in.Event, Prompt: in.Prompt, Source: in.Source, Title: in.Title, Tool: in.Tool, Input: in.Input, Cwd: in.Folder}
	if in.Event == "PostToolUse" && in.Tool == "SendUserFile" {
		r.Job = shown(in)
	}
	if len(r.Input) > maxInput {
		r.Input = nil // Kandoo shows nothing that long
	}
	if slices.Contains(args[1:], "wait") {
		return wait(ctx, client, e, r)
	}
	if in.Event == "PermissionRequest" {
		return ask(ctx, client, e, r)
	}
	if in.Event == "SessionStart" {
		r.PID, r.Run = agentPID(args[0]), os.Getenv(agent.RunVar)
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

// shown are the pictures among the files that an agent just showed its user,
// for the question it may ask about them.
func shown(in hookInput) *agent.Task {
	var args struct{ Files []string }
	t := &agent.Task{}
	if json.Unmarshal(in.Input, &args) != nil {
		return t
	}
	for _, path := range args.Files[max(0, len(args.Files)-core.MaxPictures):] {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
			_ = addPicture(t, in.Folder, path, 0) // the question comes without it then
		}
	}
	return t
}

// maxInput is above what Kandoo takes for a question.
const maxInput = 1 << 20

// ask stays beside a window of the agent until the user answers it in Kandoo.
// Silence leaves the answer to the terminal.
func ask(ctx context.Context, client *agent.Client, e Env, r agent.Request) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { // an agent that is gone leaves its hooks behind
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for parent := os.Getppid(); os.Getppid() == parent; {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
		cancel()
	}()
	if text, err := client.Do(ctx, "ask", r); err == nil && text != "" {
		fmt.Fprintln(e.Stdout, text)
	}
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
