package cli_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/cli"
	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const askInput = `{"questions":[{"question":"Which gateway?","header":"Gateway","multiSelect":false,"options":[{"label":"One","description":"the old one"},{"label":"Two","description":""}]}]}`

const planInput = `{"plan":"# Pay\n1. One\n2. Two","planFilePath":"/plans/pay.md"}`

// tool runs a hook that is about a tool.
func (w world) tool(t *testing.T, session, event, tool, input string) string {
	t.Helper()
	in := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":%q,"tool_name":%q,"tool_input":%s}`, session, w.api.Folder, event, tool, input)
	status, out, errOut := w.run(t, w.api, in, "hook", "claude")
	if status != 0 || errOut != "" {
		t.Errorf("%s: want a hook that never disturbs, got %d, %q", event, status, errOut)
	}
	return out
}

// window opens one beside the session and returns where its answer comes out.
func (w world) window(t *testing.T, session, tool, input string) <-chan string {
	out := make(chan string, 1)
	go func() { out <- w.tool(t, session, "PermissionRequest", tool, input) }()
	return out
}

// until waits for a state of a card.
func (w world) until(t *testing.T, id string, ok func(core.Job) bool) core.Job {
	t.Helper()
	for range 300 {
		j, err := w.core.Job(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if ok(j) {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the card does not get there")
	return core.Job{}
}

func asks(j core.Job) bool    { return j.State == core.JobWaiting && j.Ask != nil }
func working(j core.Job) bool { return j.State == core.JobDoing && j.Ask == nil }

func (w world) working(t *testing.T, session string) core.Job {
	t.Helper()
	w.hook(t, w.api, session, "SessionStart", "")
	j, err := w.core.AddJob(t.Context(), core.NewJob{RoleID: w.api.ID, Title: "Pay"})
	if err != nil {
		t.Fatal(err)
	}
	if j, err = w.core.StartJob(t.Context(), j.ID, w.api.ID, session); err != nil {
		t.Fatal(err)
	}
	return j
}

func read(t *testing.T, out <-chan string) string {
	t.Helper()
	select {
	case s := <-out:
		return strings.TrimSpace(s)
	case <-time.After(5 * time.Second):
		t.Fatal("the hook does not end")
		return ""
	}
}

func TestWindow_GetsTheAnswerTheUserGivesInKandoo(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		tool, input string
		answer      core.AskAnswer
		want        string
	}{
		"question": {"AskUserQuestion", askInput, core.AskAnswer{Texts: []string{"Two"}},
			`{"behavior":"allow","updatedInput":{"answers":{"Which gateway?":"Two"},"questions":[{"header":"Gateway","multiSelect":false,"options":[{"description":"the old one","label":"One"},{"description":"","label":"Two"}],"question":"Which gateway?"}]}}`},
		"yes": {"Bash", `{"command":"make","description":"Build it"}`, core.AskAnswer{OK: true}, `{"behavior":"allow"}`},
		"no":  {"Bash", `{"command":"make"}`, core.AskAnswer{Note: "Later."}, `{"behavior":"deny","message":"Your user said no to this in Kandoo: Later."}`},
		"yes to a plan": {"ExitPlanMode", planInput, core.AskAnswer{OK: true},
			`{"behavior":"allow","updatedInput":` + planInput + `,"updatedPermissions":[{"destination":"session","mode":"default","type":"setMode"}]}`},
		"yes to a plan and its edits": {"ExitPlanMode", planInput, core.AskAnswer{OK: true, Edits: true},
			`{"behavior":"allow","updatedInput":` + planInput + `,"updatedPermissions":[{"destination":"session","mode":"acceptEdits","type":"setMode"}]}`},
		"another plan": {"ExitPlanMode", planInput, core.AskAnswer{Note: "No step 2."},
			`{"behavior":"deny","message":"Your user read this plan in Kandoo and wants it changed: No step 2.\nChange the plan and ask again."}`},
		"a yes to edits that is no yes to a plan": {"Bash", `{"command":"make"}`, core.AskAnswer{OK: true, Edits: true}, `{"behavior":"allow"}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			j := w.working(t, "s")
			out := w.window(t, "s", tt.tool, tt.input)
			j = w.until(t, j.ID, asks)
			if _, err := w.core.AnswerJob(t.Context(), j.ID, j.Ask.ID, tt.answer); err != nil {
				t.Fatal(err)
			}
			if got, want := read(t, out), `{"hookSpecificOutput":{"decision":`+tt.want+`,"hookEventName":"PermissionRequest"}}`; got != want {
				t.Errorf("want %s\ngot  %s", want, got)
			}
			w.until(t, j.ID, working)
		})
	}
}

func TestWindow_ShowsAllOfWhatAToolWillDo(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	j := w.working(t, "s")
	for _, tt := range []struct{ tool, input, want string }{
		{"Bash", `{"command":"make\nmake install","description":"Build it"}`, "make\nmake install"},
		{"Bash", `{"command":"make","dangerouslyDisableSandbox":true}`, "make\n\n{\n  \"dangerouslyDisableSandbox\": true\n}"},
		{"Write", `{"file_path":"/x","content":"<b>"}`, "{\n  \"file_path\": \"/x\",\n  \"content\": \"<b>\"\n}"},
	} {
		out := w.window(t, "s", tt.tool, tt.input)
		got := w.until(t, j.ID, asks)
		if got.Ask.Tool != tt.tool || got.Ask.Text != tt.want {
			t.Errorf("want %s with %q, got %s with %q", tt.tool, tt.want, got.Ask.Tool, got.Ask.Text)
		}
		w.tool(t, "s", "PostToolUse", tt.tool, tt.input)
		read(t, out)
		w.until(t, j.ID, working)
	}
}

func TestWindow_LeavesTheBoardOnceItIsAnsweredInTheTerminal(t *testing.T) {
	t.Parallel()
	const build = `{"command":"make","description":"Build it"}`
	for name, tt := range map[string]struct{ event, tool, input string }{
		"the tool ran":     {"PostToolUse", "Bash", `{"description":"Build it","command":"make"}`},
		"the tool failed":  {"PostToolUseFailure", "Bash", build},
		"the turn is over": {"UserPromptSubmit", "", `null`},
		"the session too":  {"SessionEnd", "", `null`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			j := w.working(t, "s")
			out := w.window(t, "s", "Bash", build)
			w.until(t, j.ID, asks)
			w.tool(t, "s", "PostToolUse", "Bash", `{"command":"ls"}`) // another one beside it
			if j := w.until(t, j.ID, asks); j.Ask.Text != "make" {
				t.Errorf("want the question to stay, got %+v", j.Ask)
			}
			w.tool(t, "s", tt.event, tt.tool, tt.input)
			if got := read(t, out); got != "" {
				t.Errorf("want no answer to a window that is gone, got %q", got)
			}
			w.until(t, j.ID, working)
		})
	}
}

func TestWindow_ShowsOnlyTheLastPlanAndLeavesOnceItIsApprovedInTheTerminal(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	j := w.working(t, "s")
	old := w.window(t, "s", "ExitPlanMode", planInput)
	if j := w.until(t, j.ID, asks); j.Ask.Text != "# Pay\n1. One\n2. Two" {
		t.Errorf("want the plan alone, got %q", j.Ask.Text)
	}
	last := w.window(t, "s", "ExitPlanMode", `{"plan":"Another"}`) // the first was turned down in the terminal
	if got := read(t, old); got != "" {
		t.Errorf("want no answer to a plan that is gone, got %q", got)
	}
	w.until(t, j.ID, func(j core.Job) bool { return asks(j) && j.Ask.Text == "Another" })
	w.tool(t, "s", "PostToolUse", "ExitPlanMode", `{}`)
	if got := read(t, last); got != "" {
		t.Errorf("want no answer to a window that is gone, got %q", got)
	}
	for _, l := range w.until(t, j.ID, working).Log {
		if strings.Contains(l.Text, "Pay") || strings.Contains(l.Text, "Another") {
			t.Errorf("want no plan in the history, got %+v", l)
		}
	}
}

func TestWindow_WaitsItsTurnBehindAnother(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	j := w.working(t, "s")
	first := w.window(t, "s", "Bash", `{"command":"one"}`)
	w.until(t, j.ID, asks)
	second := w.window(t, "s", "Bash", `{"command":"two"}`)
	for i, out := range []<-chan string{first, second} {
		want := []string{"one", "two"}[i]
		got := w.until(t, j.ID, func(j core.Job) bool { return asks(j) && j.Ask.Text == want })
		if _, err := w.core.AnswerJob(t.Context(), j.ID, got.Ask.ID, core.AskAnswer{OK: true}); err != nil {
			t.Fatal(err)
		}
		if s := read(t, out); !strings.Contains(s, "allow") {
			t.Errorf("%s: want a yes, got %q", want, s)
		}
	}
	w.until(t, j.ID, working)
}

// asked waits until so many sessions without a task ask something.
func (w world) asked(t *testing.T, n int) []core.Job {
	t.Helper()
	for range 300 {
		all, err := w.core.Asks(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(all) == n {
			return all
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("there are never %d questions", n)
	return nil
}

func TestWindow_OfASessionWithoutATaskIsAnsweredInKandooAndLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := os.WriteFile(filepath.Join(w.api.Folder, "one.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	w.hook(t, w.api, "s", "SessionStart", "")
	w.hook(t, w.api, "s", "UserPromptSubmit", "Choose a gateway")
	w.shows(t, "s", "one.svg")
	out := w.window(t, "s", "AskUserQuestion", askInput)
	j := w.asked(t, 1)[0]
	if j.Title != "Choose a gateway" || j.RoleID != w.api.ID || j.ProjectID != w.api.ProjectID || !j.ForUser || j.State != core.JobWaiting || j.Num != 0 {
		t.Errorf("want the session as what waits for the user, got %+v", j)
	}
	pics := j.Ask.Pictures()
	if len(pics) != 1 || !pics[0].Here {
		t.Fatalf("want the picture that was shown, got %+v", pics)
	}
	for name, a := range map[string]core.AskAnswer{"no answer": {}, "an empty one": {Texts: []string{" "}}} {
		if _, err := w.core.AnswerJob(t.Context(), j.ID, j.Ask.ID, a); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	if _, err := w.core.AnswerJob(t.Context(), j.ID, j.Ask.ID, core.AskAnswer{Texts: []string{"Two"}}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, out); !strings.Contains(got, `"Which gateway?":"Two"`) {
		t.Errorf("want the answer in the window, got %s", got)
	}
	w.asked(t, 0)
	if _, err := os.Stat(w.core.FilePath(pics[0].ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("want its picture gone too, got %v", err)
	}
	if all, err := w.core.Jobs(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("want no task made of it, got %+v, %v", all, err)
	}
}

func TestWindow_OfASessionWithoutATaskLeavesOnceItIsAnsweredInTheTerminal(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.hook(t, w.api, "s", "SessionStart", "")
	w.hook(t, w.api, "other", "SessionStart", "")
	first := w.window(t, "s", "Bash", `{"command":"make"}`)
	w.asked(t, 1)
	second := w.window(t, "s", "Bash", `{"command":"ls"}`) // it has to wait for the first
	third := w.window(t, "other", "Bash", `{"command":"pwd"}`)
	w.asked(t, 2)
	w.tool(t, "s", "PostToolUse", "Bash", `{"command":"make"}`)
	if got := read(t, first); got != "" {
		t.Errorf("want no answer to a window that is gone, got %q", got)
	}
	text := func() (out []string) {
		for _, j := range w.asked(t, 2) {
			out = append(out, j.Ask.Text)
		}
		slices.Sort(out)
		return out
	}
	for range 300 {
		if slices.Equal(text(), []string{"ls", "pwd"}) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := text(); !slices.Equal(got, []string{"ls", "pwd"}) {
		t.Errorf("want the next command and that of the other session, got %q", got)
	}
	w.tool(t, "s", "SessionEnd", "", "null")
	w.tool(t, "other", "SessionEnd", "", "null")
	read(t, second)
	read(t, third)
	w.asked(t, 0)
}

func TestTaskWait_AsksTheUserAndComesBackWithTheAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	j := w.working(t, "s")
	status, out, errOut := w.run(t, w.api, "", "task", "wait", "1", "-for-user", "-reason", "Which gateway?", "-option", "One | the old one", "-option", "Two")
	if status != 0 || !strings.Contains(out, "answer in Kandoo") {
		t.Fatalf("want it to wait for the user, got %d, %q, %q", status, out, errOut)
	}
	j = w.until(t, j.ID, asks)
	if o := j.Ask.Questions[0].Options; len(o) != 2 || o[0] != (core.Option{Label: "One", Note: "the old one"}) {
		t.Errorf("want two options, got %+v", o)
	}
	w.hook(t, w.api, "s", "Stop", "")
	if _, err := w.core.AnswerJob(t.Context(), j.ID, j.Ask.ID, core.AskAnswer{Texts: []string{"Two"}}); err != nil {
		t.Fatal(err)
	}
	status, _, told := w.hook(t, w.api, "s", "Stop", "", "wait")
	for _, want := range []string{"Go on with it now", "your user, answer: Two"} {
		if !strings.Contains(told, want) {
			t.Errorf("want the session woken with %q, got %d, %q", want, status, told)
		}
	}
	w.until(t, j.ID, working)
}

func TestTaskWait_ShowsThePicturesWhereTheyBelong(t *testing.T) {
	t.Parallel()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"/>`
	outside := filepath.Join(t.TempDir(), "two.svg") // an agent draws in a folder of its own
	w := newWorld(t)
	for _, path := range []string{outside, filepath.Join(w.api.Folder, "now.svg")} {
		if err := os.WriteFile(path, []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(j core.Job) {
		t.Helper()
		q := j.Ask.Questions[0]
		if len(q.Pictures) != 1 || q.Pictures[0].Name != "now.svg" || q.Options[0].Picture != nil || q.Options[1].Picture == nil || q.Options[1].Picture.Name != "two.svg" {
			t.Errorf("want now.svg at the question and two.svg at the second answer, got %+v", q)
		}
	}
	j := w.working(t, "s")
	status, _, errOut := w.run(t, w.api, "", "task", "wait", "1", "-for-user", "-reason", "Which one?", "-picture", "now.svg", "-option", "One", "-option", "Two", "-picture", outside)
	if status != 0 {
		t.Fatalf("want it to wait, got %d, %q", status, errOut)
	}
	check(w.until(t, j.ID, asks))
	if status, _, errOut = w.run(t, w.api, "", "task", "wait", "1", "-for-user", "-reason", "Which one?", "-picture", "gone.svg"); status == 0 || !strings.Contains(errOut, "gone.svg") {
		t.Errorf("a picture that is not there: want its name in the error, got %d, %q", status, errOut)
	}
	if _, err := w.core.StartJob(t.Context(), j.ID, w.api.ID, "s"); err != nil {
		t.Fatal(err)
	}
	here, there := mcp.NewInMemoryTransports()
	go cli.ServeMCP(t.Context(), agent.NewClient(w.dir), w.api.Folder, there)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "move_task", Arguments: map[string]any{"task": "1", "to": "waiting", "for_user": true, "reason": "Which one?",
		"pictures": []string{"now.svg"}, "options": []map[string]any{{"label": "One"}, {"label": "Two", "picture": outside}}}})
	if err != nil || res.IsError {
		t.Fatalf("want it to wait, got %+v, %v", res, err)
	}
	check(w.until(t, j.ID, asks))
}

func TestTaskWait_WantsAnswersToChooseFrom(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	j := w.working(t, "s")
	ask := []string{"task", "wait", "1", "-for-user", "-reason", "What is it called?"}
	if status, _, errOut := w.run(t, w.api, "", ask...); status == 0 || !strings.Contains(errOut, "-own-words") {
		t.Errorf("without options: want it refused with the way out, got %d, %q", status, errOut)
	}
	w.until(t, j.ID, working)
	if status, _, errOut := w.run(t, w.api, "", append(ask, "-own-words")...); status != 0 {
		t.Errorf("in their own words: want it to wait, got %d, %q", status, errOut)
	}
	w.until(t, j.ID, asks)
}

// shows runs the hook after the agent showed files to its user.
func (w world) shows(t *testing.T, session string, files ...string) {
	t.Helper()
	in, err := json.Marshal(map[string]any{"files": files, "status": "normal"})
	if err != nil {
		t.Fatal(err)
	}
	w.tool(t, session, "PostToolUse", "SendUserFile", string(in))
}

func TestTaskWait_PutsACommandWithTheAnswerBeforeIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.working(t, "s").ID
	status, out, errOut := w.run(t, w.api, "", "task", "wait", "1", "-for-user", "-reason", "Merge?", "-option", "Yes", "-command", "/flow:merge now", "-option", "No")
	if status != 0 || !strings.Contains(out, "new session") {
		t.Fatalf("want the agent told what the command does, got %d, %q, %q", status, out, errOut)
	}
	j := w.until(t, id, asks)
	if o := j.Ask.Questions[0].Options; o[0].Command != "/flow:merge now" || o[1].Command != "" {
		t.Errorf("want the command with its answer, got %+v", o)
	}
	if status, _, _ := w.run(t, w.api, "", "task", "wait", "1", "-for-user", "-reason", "Merge?", "-command", "/flow:merge"); status == 0 {
		t.Error("want a command without an answer refused")
	}
}

func TestQuestion_HasThePicturesTheAgentShowedInTheSameTurn(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg"/>`
	for name, text := range map[string]string{"one.svg": svg, "two.svg": svg, "notes.txt": "words", "broken.png": "no picture"} {
		if err := os.WriteFile(filepath.Join(w.api.Folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := func(j core.Job) (out []string) {
		for _, f := range j.Ask.Pictures() {
			out = append(out, f.Name)
		}
		return out
	}
	answer := func(j core.Job) {
		t.Helper()
		if _, err := w.core.AnswerJob(t.Context(), j.ID, j.Ask.ID, core.AskAnswer{Texts: []string{"Two"}}); err != nil {
			t.Fatal(err)
		}
	}
	card := w.working(t, "s")

	w.shows(t, "s", "one.svg", "notes.txt", "broken.png", "gone.png", filepath.Join(w.api.Folder, "two.svg"))
	out := w.window(t, "s", "AskUserQuestion", askInput)
	j := w.until(t, card.ID, asks)
	if got := names(j); !slices.Equal(got, []string{"one.svg", "two.svg"}) {
		t.Errorf("in a window: want the two pictures that were shown, got %q", got)
	}
	answer(j)
	if got := read(t, out); !strings.Contains(got, `"Which gateway?":"Two"`) || strings.Contains(got, "one.svg") {
		t.Errorf("want only the answer to go back, got %s", got)
	}
	w.until(t, card.ID, working)

	out = w.window(t, "s", "AskUserQuestion", askInput)
	j = w.until(t, card.ID, asks)
	if got := names(j); len(got) > 0 {
		t.Errorf("the next question: want no picture of the one before, got %q", got)
	}
	answer(j)
	read(t, out)
	w.until(t, card.ID, working)

	wait := []string{"task", "wait", "1", "-for-user", "-reason", "Like this?", "-option", "Yes", "-option", "No"}
	for _, tt := range []struct {
		name string
		step func()
		more []string
		want []string
	}{
		{"on the board", func() {}, nil, []string{"one.svg"}},
		{"with a picture of its own", func() {}, []string{"-picture", "two.svg"}, []string{"two.svg"}},
		{"after a question that was answered in the window", func() { w.tool(t, "s", "PostToolUse", "AskUserQuestion", askInput) }, nil, nil},
		{"after the user spoke again", func() { w.hook(t, w.api, "s", "UserPromptSubmit", "go on") }, nil, nil},
		{"after the turn", func() { w.hook(t, w.api, "s", "Stop", "") }, nil, nil},
	} {
		if _, err := w.core.StartJob(t.Context(), card.ID, w.api.ID, "s"); err != nil {
			t.Fatal(err)
		}
		w.shows(t, "s", "one.svg")
		w.shows(t, "another", "two.svg")
		tt.step()
		if status, _, errOut := w.run(t, w.api, "", append(slices.Clone(wait), tt.more...)...); status != 0 {
			t.Fatalf("%s: want it to wait, got %q", tt.name, errOut)
		}
		if got := names(w.until(t, card.ID, asks)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: want %q, got %q", tt.name, tt.want, got)
		}
	}
}

func TestDrawing_TellsTheAgentThatOnlyItsWindowShowsIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	draw := func() string { return w.tool(t, "s", "PostToolUse", "mcp__visualize__show_widget", `{"title":"x"}`) }
	w.hook(t, w.api, "s", "SessionStart", "")
	if got := draw(); !strings.Contains(got, "SendUserFile") {
		t.Errorf("want to hear how the picture gets to the question, got %q", got)
	}
	if got := w.tool(t, "s", "PostToolUse", "Bash", `{"command":"ls"}`); got != "" {
		t.Errorf("after another tool: want silence, got %q", got)
	}
}
