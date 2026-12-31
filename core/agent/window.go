package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
)

// Claude Code asks its user in windows of its own: a question, or the
// permission for a tool. The hook that runs beside such a window can answer it.
// Here that hook waits for the user's answer on the board.

const askTool = "AskUserQuestion"

// maxAsk is how much a tool may be about to do and still be shown in full.
// Anything longer is for the terminal alone.
const maxAsk = 64 << 10

type pending struct {
	session, tool, input string
	over                 context.CancelFunc
}

// ask holds the hook until the user answers in Kandoo, and returns what Claude
// Code wants to read then. It returns "" when Kandoo has nothing to say: it
// does not know the session, or the window got its answer in the terminal.
func (s *Server) ask(ctx context.Context, role core.Role, r Request) (string, error) {
	a, ok := readAsk(r)
	if !ok {
		return "", nil
	}
	if r.Cwd != role.Folder {
		a.Folder = r.Cwd
	}
	ctx, over := context.WithCancel(ctx)
	defer over()
	if r.Tool == core.PlanTool { // a session shows one plan at a time
		s.asksOver(r.Session, r.Tool, nil)
	}
	me := &pending{session: r.Session, tool: r.Tool, input: plain(r.Input), over: over}
	s.mu.Lock()
	s.asks = append(s.asks, me)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asks = slices.DeleteFunc(s.asks, func(p *pending) bool { return p == me })
	}()

	select {
	case <-ctx.Done():
		return "", nil
	case <-time.After(s.AskDelay): // a user who sits there is faster than that
	}
	var shown []core.Picture
	if r.Tool == askTool {
		shown = s.takeShown(r.Session)
	}
	changed, done := s.core.Watch()
	defer done()
	var job, id string
	for {
		var err error
		if job, id, err = s.core.PutAsk(ctx, a, shown...); err == nil {
			break
		}
		switch {
		case ctx.Err() != nil || errors.Is(err, core.ErrNotFound):
			return "", nil
		case !errors.Is(err, core.ErrWrongStatus): // the task shows another question first
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", nil
		case <-changed:
		}
	}
	text, err := s.answer(ctx, r, job, id, changed)
	return text, errors.Join(err, s.core.EndAsk(context.WithoutCancel(ctx), job, id))
}

func (s *Server) answer(ctx context.Context, r Request, job, id string, changed <-chan struct{}) (string, error) {
	for {
		j, err := s.core.Job(ctx, job)
		switch {
		case ctx.Err() != nil:
			return "", nil
		case err != nil:
			return "", err
		case j.Ask == nil || j.Ask.ID != id: // the user put the task elsewhere
			return "", nil
		case j.Ask.Answer != nil:
			return decision(r, *j.Ask)
		}
		select {
		case <-ctx.Done():
			return "", nil
		case <-changed:
		}
	}
}

// Pictures that an agent shows its user are only in the window of the agent,
// and the question about them can be answered at the board or on the phone. So
// they are kept until the turn is over, for the question that follows.

func (s *Server) keepShown(session string, pics []core.Picture) {
	pics = slices.DeleteFunc(pics, func(p core.Picture) bool { return !p.Shows() })
	if len(pics) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := append(s.shown[session], pics...)
	s.shown[session] = slices.Clone(all[max(0, len(all)-core.MaxPictures):])
}

func (s *Server) takeShown(session string) []core.Picture {
	s.mu.Lock()
	defer s.mu.Unlock()
	pics := s.shown[session]
	delete(s.shown, session)
	return pics
}

// drawnWord tells an agent that a drawing in its window is only there.
func drawnWord(tool string) string {
	if !strings.HasSuffix(tool, "__show_widget") {
		return ""
	}
	return "Kandoo: what you just drew is only in this window, and your user may read your question at the board or on the phone. Before you ask about it, show a screenshot of it with SendUserFile, then Kandoo puts it with the question. When you work on a task you can also ask with move_task and give it as pictures."
}

// asksOver ends the questions of a session that got their answer in the
// terminal. tool names the one that ran; "" stands for all.
func (s *Server) asksOver(session, tool string, input json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.asks {
		if p.session == session && (tool == "" || p.tool == tool && (tool == askTool || tool == core.PlanTool || p.input == plain(input))) {
			p.over()
		}
	}
}

// plain writes JSON in one form, whatever the order of its keys was.
func plain(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// readAsk turns what Claude Code tells the hook into what the user sees.
func readAsk(r Request) (a core.JobAsk, ok bool) {
	if r.Session == "" || r.Tool == "" || len(r.Input) == 0 || len(r.Input) > maxAsk {
		return a, false
	}
	a = core.JobAsk{Session: r.Session}
	if r.Tool == askTool {
		var in struct {
			Questions []struct {
				Question    string
				MultiSelect bool
				Options     []struct{ Label, Description string }
			}
		}
		if json.Unmarshal(r.Input, &in) != nil {
			return a, false
		}
		for _, q := range in.Questions {
			x := core.AskQuestion{Text: q.Question, Multi: q.MultiSelect}
			for _, o := range q.Options {
				x.Options = append(x.Options, core.Option{Label: o.Label, Note: o.Description})
			}
			a.Questions = append(a.Questions, x)
		}
		return a, len(a.Questions) > 0
	}
	a.Tool = r.Tool
	if r.Tool == core.PlanTool {
		var in struct{ Plan string }
		if json.Unmarshal(r.Input, &in) != nil {
			return a, false
		}
		a.Text = strings.TrimSpace(in.Plan)
		return a, a.Text != ""
	}
	var shell struct{ Command string }
	if r.Tool == "Bash" && json.Unmarshal(r.Input, &shell) == nil && shell.Command != "" {
		a.Text = shell.Command
		var all map[string]any // a key that is not a word about the command changes what it does
		if json.Unmarshal(r.Input, &all) == nil {
			delete(all, "command")
			delete(all, "description")
			if len(all) > 0 {
				b, _ := marshal(all)
				a.Text += "\n\n" + strings.TrimSpace(string(b))
			}
		}
		return a, true
	}
	var b bytes.Buffer
	if json.Indent(&b, r.Input, "", "  ") != nil {
		return a, false
	}
	a.Text = b.String()
	return a, true
}

// decision is the answer in the words of Claude Code.
func decision(r Request, a core.JobAsk) (string, error) {
	d := map[string]any{"behavior": "allow"}
	switch {
	case len(a.Questions) > 0:
		in := map[string]any{}
		if err := json.Unmarshal(r.Input, &in); err != nil {
			return "", err
		}
		answers := map[string]string{}
		for i, q := range a.Questions {
			answers[q.Text] = a.Answer.Texts[i]
		}
		in["answers"] = answers
		d["updatedInput"] = in
	case a.Tool == core.PlanTool && a.Answer.OK:
		mode := "default" // it asks before each edit
		if a.Answer.Edits {
			mode = "acceptEdits"
		}
		// Without its input Claude Code goes on asking in the terminal.
		d["updatedInput"] = r.Input
		d["updatedPermissions"] = []any{map[string]string{"type": "setMode", "mode": mode, "destination": "session"}}
	case a.Tool == core.PlanTool:
		d["behavior"], d["message"] = "deny", "Your user read this plan in Kandoo and did not approve it."
		if a.Answer.Note != "" {
			d["message"] = "Your user read this plan in Kandoo and wants it changed: " + a.Answer.Note + "\nChange the plan and ask again."
		}
	case !a.Answer.OK:
		d["behavior"], d["message"] = "deny", "Your user said no to this in Kandoo."
		if a.Answer.Note != "" {
			d["message"] = "Your user said no to this in Kandoo: " + a.Answer.Note
		}
	}
	b, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PermissionRequest", "decision": d}})
	return string(b), err
}
