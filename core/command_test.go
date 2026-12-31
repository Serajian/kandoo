package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestCommandNames_FindsEveryCommandThatWouldRun(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{
		"/devflow:task":                         {"/devflow:task"},
		"  /devflow:task  export; rm -rf $(x) ": {"/devflow:task"},
		"/one /two hello":                       {"/one", "/two"},
		"/one hello /two":                       {"/one"}, // Claude Code takes that one for words
		"/task خروجی اکسل و می\u200cشود":        {"/task"},
	} {
		if got, err := core.CommandNames(text); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: want %q, got %q, %v", text, want, got, err)
		}
	}
}

func TestCommandNames_RefusesWhatTheUserCouldNotSeeOrDidNotMean(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"nothing": "", "no command": "do it", "an option of claude": "--dangerously-skip-permissions", "a second line": "/one\n/two",
		"a line separator": "/one \u2028/two", "a space without width": "/one \ufeff/two", "a turned direction": "/one \u202eowt/",
		"an escape": "/one \x1b[2K", "too long": "/one " + strings.Repeat("x", core.MaxCommand),
	} {
		if got, err := core.CommandNames(text); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %q, %v", name, got, err)
		}
	}
}

func TestRunJob_AnswersTheQuestionAndGivesTheTaskToTheNewSession(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "old")
	j = done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Text: "What now?", ForUser: true, Options: []core.Option{{Label: "Merge", Command: " /flow:merge "}, {Label: "Wait"}}}))
	if o := j.Ask.Questions[0].Options; o[0].Command != "/flow:merge" || o[1].Command != "" {
		t.Fatalf("want the command with its answer, got %+v", o)
	}
	p.session(t, p.api, "new")
	j = done(t)(p.c.RunJob(t.Context(), j.ID, p.api.ID, "new", "/flow:merge"))
	if j.State != core.JobDoing || j.Session != "new" || j.Ask != nil {
		t.Errorf("want it in work in the new session without its question, got %s, %q, %+v", j.State, j.Session, j.Ask)
	}
	if !slices.ContainsFunc(j.Log, func(e core.JobEntry) bool { return e.Kind == "run" && e.Who == "" && e.Text == "/flow:merge" }) {
		t.Errorf("want the command in the history, got %+v", j.Log)
	}
	if got := p.claims(t, "old"); len(got) != 0 {
		t.Errorf("want nothing for the session before, got %v", got)
	}
}

func TestHoldJob_RefusesAnAnswerWithABrokenCommand(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	_, err := p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Text: "?", ForUser: true, Options: []core.Option{{Label: "Yes", Command: "rm -rf ~"}}})
	if !errors.Is(err, core.ErrInvalid) {
		t.Errorf("want ErrInvalid, got %v", err)
	}
}

func TestCanRun_RefusesATaskThatAnotherSessionHas(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	if err := p.c.CanRun(t.Context(), j.ID, p.api.ID); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("want ErrNotAllowed, got %v", err)
	}
}
