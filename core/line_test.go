package core_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// line adds ready jobs for api with these titles.
func (p pair) line(t *testing.T, titles ...string) (out []core.Job) {
	t.Helper()
	for _, title := range titles {
		out = append(out, done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: title})))
	}
	return out
}

func (p pair) nonstop(t *testing.T) {
	t.Helper()
	r, err := p.c.Role(t.Context(), p.api.ID)
	if err != nil {
		t.Fatal(err)
	}
	r.Nonstop = true
	if err := p.c.SetRole(t.Context(), r); err != nil {
		t.Fatal(err)
	}
}

func (p pair) ready(t *testing.T) (out []string) {
	t.Helper()
	all, err := p.c.Jobs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range all {
		if j.State == core.JobReady {
			out = append(out, j.Title)
		}
	}
	return out
}

func TestNonstop_TakesOneJobAfterAnotherAndNeverTwo(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	js := p.line(t, "a", "b")
	p.session(t, p.api, "s")
	p.session(t, p.api, "other")
	if got := p.claims(t, "other"); got != nil {
		t.Fatalf("a role that stops: want nothing handed out, got %v", got)
	}
	p.nonstop(t)
	if got := slices.Concat(p.claims(t, "s"), p.claims(t, "other")); len(got) != 1 {
		t.Fatalf("want one job for both sessions, got %v", got)
	}
	wantState(t, p.c, js[0].ID, core.JobDoing)
	wantState(t, p.c, js[1].ID, core.JobReady)
	p.finish(t, js[0].ID)
	if got := slices.Concat(p.claims(t, "s"), p.claims(t, "other")); len(got) != 1 {
		t.Fatalf("after the first: want the second job, got %v", got)
	}
	wantState(t, p.c, js[1].ID, core.JobDoing)
}

func TestNonstop_GoesPastWhatWaitsButNotPastWhatWasLeft(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		stop func(*testing.T, pair, core.Job)
		want int
	}{
		"an agent that asks the user": {func(t *testing.T, p pair, j core.Job) {
			done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Text: "Which one?", ForUser: true}))
		}, 1},
		"a window with a question": {func(t *testing.T, p pair, j core.Job) {
			if _, _, err := p.c.PutAsk(t.Context(), core.JobAsk{Session: "s", Tool: "Bash", Text: "ls"}); err != nil {
				t.Fatal(err)
			}
		}, 0},
		"a session that closed": {func(t *testing.T, p pair, j core.Job) { p.endSession(t, "s"); p.session(t, p.api, "s") }, 0},
		"a user who holds the job": {func(t *testing.T, p pair, j core.Job) {
			done(t)(p.c.MoveJob(t.Context(), j.ID, "", core.JobWaiting, ""))
		}, 0},
		"a user who holds everything": {func(t *testing.T, p pair, j core.Job) {
			p.finish(t, j.ID)
			if err := p.c.Snooze(t.Context(), core.SnoozeAll, time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}, 0},
	} {
		p := newPair(t)
		j := p.working(t, "a", "s")
		p.line(t, "b")
		p.nonstop(t)
		c.stop(t, p, j)
		got := slices.DeleteFunc(p.claims(t, "s"), func(k core.Kind) bool { return k == core.FromNote })
		if len(got) != c.want {
			t.Errorf("%s: want %d jobs handed out, got %v", name, c.want, got)
		}
	}
}

func TestRaiseJob_LeavesTheRestOfTheLineToItsOwnOrder(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	js := p.line(t, "a", "b", "c", "d")
	done(t)(p.c.RaiseJob(t.Context(), js[2].ID))
	if got, want := p.ready(t), []string{"a", "c", "b", "d"}; !slices.Equal(got, want) {
		t.Errorf("c one up: want %v, got %v", want, got)
	}
	done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "now", Urgent: true}))
	if got, want := p.ready(t), []string{"a", "c", "now", "b", "d"}; !slices.Equal(got, want) {
		t.Errorf("an urgent one: want %v, got %v", want, got)
	}
	done(t)(p.c.RaiseJob(t.Context(), js[2].ID))
	done(t)(p.c.RaiseJob(t.Context(), js[2].ID)) // it is the first already
	if got, want := p.ready(t), []string{"c", "a", "now", "b", "d"}; !slices.Equal(got, want) {
		t.Errorf("c to the front: want %v, got %v", want, got)
	}
}

func TestOrderJobs_PutsTheNamedFirstAndForgetsThePlaceWithTheState(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	js := p.line(t, "a", "b", "c", "d")
	order := func(ids ...string) {
		t.Helper()
		if err := p.c.OrderJobs(t.Context(), core.JobReady, ids); err != nil {
			t.Fatal(err)
		}
	}
	order(js[3].ID, js[1].ID)
	order(js[3].ID, js[0].ID, "gone")
	if got, want := p.ready(t), []string{"d", "a", "b", "c"}; !slices.Equal(got, want) {
		t.Errorf("want %v, got %v", want, got)
	}
	for _, to := range []core.JobState{core.JobWaiting, core.JobReady} {
		if err := p.c.OrderJobs(t.Context(), core.JobWaiting, []string{js[3].ID}); err != nil && !errors.Is(err, core.ErrNotFound) {
			t.Fatal(err)
		}
		done(t)(p.c.MoveJob(t.Context(), js[3].ID, "", to, ""))
	}
	if got, want := p.ready(t), []string{"a", "b", "c", "d"}; !slices.Equal(got, want) {
		t.Errorf("back in line: want %v, got %v", want, got)
	}
}

// next claims what comes now for a session, which must be a job.
func (p pair) next(t *testing.T, session string) string {
	t.Helper()
	m, err := p.c.Claim(t.Context(), session)
	if err != nil {
		t.Fatal(err)
	}
	return m.Title
}

func TestClaim_TakesStartedJobsInTheOrderOfTheBoard(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	js := p.line(t, "a", "b", "c")
	now := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "urgent", Urgent: true}))
	for _, j := range append(js, now) {
		done(t)(p.c.AskJob(t.Context(), j.ID))
	}
	if err := p.c.OrderJobs(t.Context(), core.JobReady, []string{js[2].ID, js[0].ID}); err != nil {
		t.Fatal(err)
	}
	p.session(t, p.api, "s")
	for _, want := range []string{"c", "a", "urgent", "b"} {
		if got := p.next(t, "s"); got != want {
			t.Fatalf("want %q, got %q", want, got)
		}
		all, err := p.c.Jobs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range all {
			if j.State == core.JobDoing {
				p.finish(t, j.ID)
			}
		}
	}
}

func TestStopLine_TakesBackEveryStartButLeavesWhatAnAgentTook(t *testing.T) {
	t.Parallel()
	for name, nonstop := range map[string]bool{"nonstop": true, "one by one": false} {
		p := newPair(t)
		js := p.line(t, "a", "b", "c", "d")
		for _, j := range js[:3] {
			done(t)(p.c.AskJob(t.Context(), j.ID))
		}
		if nonstop {
			p.nonstop(t)
		}
		p.session(t, p.api, "s")
		if got := p.next(t, "s"); got != "a" {
			t.Fatalf("%s: want a first, got %q", name, got)
		}
		done(t)(p.c.StartJob(t.Context(), js[0].ID, p.api.ID, "s"))
		if err := p.c.StopLine(t.Context(), []string{js[0].ID, js[1].ID, js[3].ID}); err != nil {
			t.Fatal(err)
		}
		if j := done(t)(p.c.Job(t.Context(), js[0].ID)); j.State != core.JobDoing {
			t.Errorf("%s: want the one in work left alone, got %s", name, j.State)
		}
		if j := done(t)(p.c.Job(t.Context(), js[1].ID)); j.Asked || j.State != core.JobReady {
			t.Errorf("%s: want b ready and not started, got %s, asked %v", name, j.State, j.Asked)
		}
		if j := done(t)(p.c.Job(t.Context(), js[2].ID)); !j.Asked {
			t.Errorf("%s: c was not named and lost its start", name)
		}
		if r, err := p.c.Role(t.Context(), p.api.ID); err != nil || r.Nonstop {
			t.Errorf("%s: the role would take them again at once, %v", name, err)
		}
	}
}

func TestOrderJobs_StartsWhatANonstopRoleHasInFrontOfAStartedJob(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		nonstop bool
		want    string
	}{"nonstop": {true, "b"}, "one by one": {false, "c"}} {
		p := newPair(t)
		if c.nonstop {
			p.nonstop(t)
		}
		js := p.line(t, "a", "b", "c")
		done(t)(p.c.AskJob(t.Context(), js[2].ID))
		if err := p.c.OrderJobs(t.Context(), core.JobReady, []string{js[1].ID, js[2].ID, js[0].ID}); err != nil {
			t.Fatal(err)
		}
		p.session(t, p.api, "s")
		if got := p.next(t, "s"); got != c.want {
			t.Errorf("%s: want %q first, got %q", name, c.want, got)
		}
		j := done(t)(p.c.Job(t.Context(), js[0].ID))
		if j.Asked {
			t.Errorf("%s: the job behind the started one was started too", name)
		}
	}
}
