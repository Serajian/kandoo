package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

// runner is a desk with a role of Claude Code and a phone that is in. What the
// phone starts is written down instead of opened.
type runner struct {
	*desk
	phone *handset
	role  core.Role
	runs  chan agent.Run
}

func newRunner(t *testing.T, allowed string) runner {
	t.Helper()
	d, h := withPhone(t)
	h.letIn()
	_, role, _ := d.twoRoles()
	x := runner{d, h, role, make(chan agent.Run, 10)}
	role.DefaultAgent = core.Claude
	must[any](d, "role.set", role)
	d.app.OpenCommand = func(_ context.Context, _ string, _ core.Role, run agent.Run) error { x.runs <- run; return nil }
	must[any](d, "setting", obj{"Key": "commands", "Value": allowed})
	return x
}

func (x runner) opened() (out []string) {
	for len(x.runs) > 0 {
		out = append(out, (<-x.runs).Command)
	}
	return out
}

// press is the button on the phone. It gives the state, or the code of an error.
func (x runner) press(id, command string, more obj) string {
	x.t.Helper()
	args := obj{"ID": id, "RoleID": x.role.ID, "Command": command}
	for k, v := range more {
		args[k] = v
	}
	got := x.phone.call("command.run", args)
	if v, ok := got.Value.(map[string]any); ok {
		return v["State"].(string)
	}
	return got.Code
}

func (x runner) hook(session, event, run string) string {
	x.t.Helper()
	text, err := agent.NewClient(x.app.core.Dir()).Do(x.t.Context(), "hook", agent.Request{Folder: x.role.Folder, Session: session, Agent: "claude", Event: event, Prompt: "work", Run: run})
	if err != nil {
		x.t.Fatal(err)
	}
	return text
}

func TestRun_OpensOnlyWhatIsOnTheListOfTheUser(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	for _, command := range []string{"/flow:push", "/flow:task /flow:push now", "/flow:taskx", "/FLOW:TASK", "/task"} {
		if got := x.press("a", command, nil); got != "not_allowed" {
			t.Errorf("%s: want not_allowed, got %q", command, got)
		}
	}
	if got := x.press("a", "flow it", nil); got != "invalid" {
		t.Errorf("words: want invalid, got %q", got)
	}
	if got := x.opened(); len(got) != 0 {
		t.Fatalf("want nothing opened, got %q", got)
	}
	if got := x.press("a", "/flow:task an export", nil); got != runOpen {
		t.Errorf("want it opened, got %q", got)
	}
	if got := x.opened(); !slices.Equal(got, []string{"/flow:task an export"}) {
		t.Errorf("want the whole command, got %q", got)
	}
}

func TestRun_StartsNothingUnlessTheUserAllowedSomething(t *testing.T) {
	x := newRunner(t, "")
	if got := x.press("a", "/flow:task", nil); got != "not_allowed" {
		t.Errorf("want not_allowed, got %q", got)
	}
}

func TestRun_AsksTwiceForWhatLeavesTheMacWhateverTheListSays(t *testing.T) {
	x := newRunner(t, `{"/flow:merge":false,"/flow:task":false,"/flow:push":true}`)
	for _, command := range []string{"/flow:merge", "/flow:push", "/flow:task /flow:merge"} {
		if got := x.press("a", command, nil); got != runSure {
			t.Errorf("%s: want a second question, got %q", command, got)
		}
	}
	if got := x.opened(); len(got) != 0 {
		t.Fatalf("want nothing opened before the second yes, got %q", got)
	}
	if got := x.press("a", "/flow:merge", obj{"Sure": true}); got != runOpen {
		t.Errorf("want it opened after the second yes, got %q", got)
	}
}

func TestRun_OpensOneSessionForEachPress(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	answers := make(chan string, 8)
	for range cap(answers) {
		go func() { answers <- x.press("one", "/flow:task", nil) }()
	}
	for range cap(answers) {
		if got := <-answers; got != runOpen {
			t.Errorf("want the same answer for the same press, got %q", got)
		}
	}
	if got := x.opened(); len(got) != 1 {
		t.Fatalf("want one session, got %q", got)
	}
	if got := x.press("two", "/flow:task", nil); got != runBusy {
		t.Errorf("while that one opens: want busy, got %q", got)
	}
	x.hook("s", "SessionStart", "one")
	x.hook("s", "UserPromptSubmit", "")
	if got := x.phone.call("command.run", obj{"ID": "three", "RoleID": x.role.ID, "Command": "/flow:task"}); got.Value.(map[string]any)["Session"].(map[string]any)["ID"] != "s" {
		t.Errorf("want to hear who works there, got %+v", got)
	}
	x.hook("s", "Stop", "")
	if got := x.press("three", "/flow:task", nil); got != runOpen {
		t.Errorf("once it is idle: want it opened, got %q", got)
	}
}

func TestRun_CanBePressedAgainWhenTheWindowDidNotOpen(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	works := x.app.OpenCommand
	x.app.OpenCommand = func(context.Context, string, core.Role, agent.Run) error { return errors.New("no window") }
	if got := x.press("a", "/flow:task", nil); got != "other" {
		t.Errorf("want the error, got %q", got)
	}
	x.app.OpenCommand = works
	if got := x.press("a", "/flow:task", nil); got != runOpen {
		t.Errorf("want it opened now, got %q", got)
	}
}

func TestRun_GivesTheTaskToTheFirstSessionOfThePress(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	j := must[core.Job](x.desk, "job.add", obj{"ProjectID": x.role.ProjectID, "RoleID": x.role.ID, "Title": "Export the orders"})
	if got := x.press("a", "/flow:task export", obj{"JobID": j.ID}); got != runOpen {
		t.Fatalf("want it opened, got %q", got)
	}
	if text := x.hook("other", "SessionStart", ""); strings.Contains(text, "Export the orders") {
		t.Error("a session that has nothing to do with it got the task")
	}
	if text := x.hook("mine", "SessionStart", "a"); !strings.Contains(text, "Export the orders") {
		t.Errorf("want the new session told its task, got %q", text)
	}
	if text := x.hook("child", "SessionStart", "a"); strings.Contains(text, "Export the orders") {
		t.Error("a second session of the same press got the task too")
	}
	if got := x.state().Jobs[0]; got.State != core.JobDoing || got.Session != "mine" {
		t.Errorf("want the task in work in the new session, got %s, %q", got.State, got.Session)
	}
	if got := x.press("b", "/flow:task", obj{"JobID": j.ID}); got != "not_allowed" {
		t.Errorf("for a task that is in work: want not_allowed, got %q", got)
	}
}

// Claude Code can stand at a question of its own before the first hook.
func TestRun_TellsThePhoneWhenTheSessionDoesNotStart(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	late := func() (out []string) {
		for _, r := range x.state().Late {
			out = append(out, r.ID)
		}
		return out
	}
	x.app.server.StartDelay = time.Millisecond
	x.press("a", "/flow:task", nil)
	eventually(t, "the first is late", func() bool { return slices.Equal(late(), []string{"a"}) })
	j := must[core.Job](x.desk, "job.add", obj{"ProjectID": x.role.ProjectID, "RoleID": x.role.ID, "Title": "Export the orders"})
	x.press("b", "/flow:task", obj{"JobID": j.ID})
	eventually(t, "a notice", func() bool { return x.shell.noted("late:b") })
	if got := late(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("want only the newest of the role, got %q", got)
	}
	if text := x.hook("s", "SessionStart", "b"); !strings.Contains(text, "Export the orders") {
		t.Errorf("answered at last: want the session told its task, got %q", text)
	}
	if got := late(); len(got) != 0 {
		t.Errorf("once it started: want nothing, got %q", got)
	}
	eventually(t, "the notice goes", func() bool {
		x.shell.mu.Lock()
		defer x.shell.mu.Unlock()
		return slices.Contains(x.shell.withdrawn, "late:b")
	})
}

func TestRun_StaysQuietAboutASessionTheUserPutAside(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	x.app.server.StartDelay = time.Millisecond
	x.press("a", "/flow:task", nil)
	eventually(t, "it is late", func() bool { return len(x.state().Late) == 1 })
	if got := x.phone.call("command.told", obj{"ID": "a"}); got.Code != "" {
		t.Fatalf("put aside: %+v", got)
	}
	if got := x.state().Late; len(got) != 0 {
		t.Errorf("want nothing, got %+v", got)
	}
}

func TestRun_KnowsWhoIsNotAtTheMac(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	must[any](x.desk, "command.run", obj{"ID": "a", "RoleID": x.role.ID, "Command": "/flow:task"})
	x.app.server.Forget("a")
	x.press("b", "/flow:task", nil)
	if got := x.phone.call("role.open", obj{"ID": x.role.ID}); got.Code != "" {
		t.Fatalf("open the agent: %+v", got)
	}
	mac, phone, role := <-x.runs, <-x.runs, <-x.runs
	if mac.Phone || !phone.Phone || !role.Phone || role.Command != "" {
		t.Errorf("want only the last two from the phone, got %+v, %+v, %+v", mac, phone, role)
	}
	if got := x.state().Late; len(got) != 0 {
		t.Errorf("in the first minute: want nothing late, got %+v", got)
	}
}

// What an agent offers, and what is written on a task, is only shown.
func TestRun_NeverStartsByItself(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	x.hook("s", "SessionStart", "")
	j := must[core.Job](x.desk, "job.add", obj{"ProjectID": x.role.ProjectID, "RoleID": x.role.ID, "Title": "/flow:task", "Body": "/flow:task now", "Start": true})
	c := agent.NewClient(x.app.core.Dir())
	ask := func(op string, r agent.Request) {
		t.Helper()
		r.Folder, r.Session = x.role.Folder, "s"
		if _, err := c.Do(t.Context(), op, r); err != nil {
			t.Fatal(err)
		}
	}
	ask("task_move", agent.Request{Job: &agent.Task{Task: "1", State: "start"}})
	ask("task_move", agent.Request{Job: &agent.Task{Task: "1", State: "waiting", ForUser: true, Text: "Now?", Options: []core.Option{{Label: "Yes", Command: "/flow:task"}, {Label: "No"}}}})
	got := x.phone.call("job.answer", obj{"ID": j.ID, "Ask": x.state().Jobs[0].Ask.ID, "Texts": []string{"Yes"}})
	if got.Code != "" {
		t.Fatalf("answer: %+v", got)
	}
	for _, op := range []string{"command.run", "command_run", "run"} {
		if _, err := c.Do(t.Context(), op, agent.Request{Folder: x.role.Folder, Session: "s", Body: "/flow:task"}); err == nil {
			t.Errorf("an agent could call %s", op)
		}
	}
	if m := methods["command.run"]; m.any || m.about != "" {
		t.Error("another device could start a command here")
	}
	if got := x.opened(); len(got) != 0 {
		t.Errorf("want nothing opened, got %q", got)
	}
}

func TestRun_LeavesTheListToTheMac(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	if got := x.phone.call("setting", obj{"Key": "commands", "Value": `{"/flow:merge":false}`}); got.Code != "not_allowed" {
		t.Errorf("want not_allowed, got %+v", got)
	}
	if got := x.phone.call("command.list", obj{}); got.Code != "not_allowed" {
		t.Errorf("the whole list: want not_allowed, got %+v", got)
	}
}

func TestCommands_ShowsThePhoneOnlyWhatIsAllowed(t *testing.T) {
	x := newRunner(t, `{"/task":false,"/gone":false}`)
	for _, name := range []string{"task", "merge"} {
		dir := filepath.Join(x.app.Home, ".claude", "skills", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\ndisable-model-invocation: true\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := must[[]agent.Command](x.desk, "command.list", obj{}); len(got) != 2 {
		t.Errorf("on the Mac: want both, got %+v", got)
	}
	got := x.phone.call("command.list", obj{"RoleID": x.role.ID}).Value.([]any)
	if len(got) != 1 || got[0].(map[string]any)["Name"] != "/task" {
		t.Errorf("on the phone: want the one allowed, got %+v", got)
	}
}

// stuck is a session that stands at a question of its own in the terminal. It
// gives the keys that come for it.
func (x runner) stuck(text string) <-chan string {
	key := make(chan string, 1)
	go func() {
		got, err := agent.NewClient(x.app.core.Dir()).Do(x.t.Context(), "screen", agent.Request{Folder: x.role.Folder, Name: "t1", Run: "a", PID: os.Getpid(), Body: text})
		if err == nil {
			key <- got
		}
	}()
	return key
}

func TestScreen_IsAnsweredFromThePhone(t *testing.T) {
	x := newRunner(t, `{"/flow:task":false}`)
	x.app.server.StartDelay, x.app.server.ScreenDelay = time.Millisecond, 0
	x.press("a", "/flow:task", nil)
	key := x.stuck("Trust it?")
	eventually(t, "a notice", func() bool { return x.shell.noted("screen:t1") })
	s := x.state()
	if len(s.Screens) != 1 || s.Screens[0].Text != "Trust it?" || s.Screens[0].RoleID != x.role.ID || len(s.Late) != 0 {
		t.Fatalf("want the question itself instead of news about it, got %+v, late %+v", s.Screens, s.Late)
	}
	seen := s.Screens[0].Seen
	for name, bad := range map[string]obj{
		"another text": {"ID": "t1", "Seen": "x", "Key": "enter"},
		"other words":  {"ID": "t1", "Seen": seen, "Key": "rm -rf ~\r"},
		"another one":  {"ID": "t2", "Seen": seen, "Key": "enter"},
	} {
		if got := x.phone.call("screen.press", bad); got.Code != "not_found" && got.Code != "not_allowed" {
			t.Errorf("%s: want no key pressed, got %+v", name, got)
		}
	}
	if got := x.phone.call("screen.press", obj{"ID": "t1", "Seen": seen, "Key": "down"}); got.Code != "" {
		t.Errorf("want the key pressed, got %+v", got)
	}
	if got := <-key; got != "down" {
		t.Errorf("want the arrow in the terminal, got %q", got)
	}
	eventually(t, "the notice goes", func() bool {
		x.shell.mu.Lock()
		defer x.shell.mu.Unlock()
		return slices.Contains(x.shell.withdrawn, "screen:t1")
	})
}

func TestScreen_StaysAsideUntilItChanges(t *testing.T) {
	x := newRunner(t, `{}`)
	x.app.server.ScreenDelay = 0
	x.stuck("Trust it?")
	eventually(t, "the question", func() bool { return len(x.state().Screens) == 1 })
	if got := x.phone.call("screen.aside", obj{"ID": "t1", "Seen": x.state().Screens[0].Seen}); got.Code != "" || len(x.state().Screens) != 0 {
		t.Errorf("want it out of sight, got %+v, %+v", got, x.state().Screens)
	}
	x.stuck("And this one?")
	eventually(t, "the next question", func() bool { return len(x.state().Screens) == 1 })
}
