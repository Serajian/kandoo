package core_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// after makes a core live later than it is.
func after(c *core.Core, d time.Duration) {
	c.SetNow(func() time.Time { return time.Now().Add(d) })
}

// finished makes a task of the user that is done.
func (p pair) finished(t *testing.T, n core.NewJob) core.Job {
	t.Helper()
	n.ProjectID, n.RoleID = p.api.ProjectID, p.api.ID
	j := done(t)(p.c.AddJob(t.Context(), n))
	return done(t)(p.c.MoveJob(t.Context(), j.ID, "", core.JobDone, ""))
}

func TestArchive_FindsWhatLeftTheBoardAndNothingElse(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	old := p.finished(t, core.NewJob{Title: "Login by code", Body: "Six digits"})
	dropped := done(t)(p.c.AddJob(t.Context(), core.NewJob{ProjectID: p.api.ProjectID, Title: "Winter header"}))
	done(t)(p.c.MoveJob(t.Context(), dropped.ID, "", core.JobDropped, "no time"))
	done(t)(p.c.AddJob(t.Context(), core.NewJob{ProjectID: p.api.ProjectID, Title: "Still open"}))
	find := func(q core.ArchiveQuery) (titles []string, all int) {
		t.Helper()
		if q.Limit == 0 {
			q.Limit = 50
		}
		got, err := p.c.Archive(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range got.Jobs {
			titles = append(titles, j.Title)
		}
		return titles, len(got.Ends)
	}
	if got, _ := find(core.ArchiveQuery{}); !slices.Equal(got, []string{"Winter header"}) {
		t.Errorf("in the first week: want only the dropped one, got %v", got)
	}
	after(p.c, 8*24*time.Hour)
	p.finished(t, core.NewJob{Title: "Fresh"})
	for _, c := range []struct {
		name string
		q    core.ArchiveQuery
		want []string
		all  int
	}{
		{"everything", core.ArchiveQuery{}, []string{"Winter header", "Login by code"}, 2},
		{"one at a time", core.ArchiveQuery{Limit: 1}, []string{"Winter header"}, 2},
		{"all words, in any case", core.ArchiveQuery{Text: "digits LOGIN"}, []string{"Login by code"}, 1},
		{"a word that is missing", core.ArchiveQuery{Text: "login email"}, nil, 0},
		{"the reason", core.ArchiveQuery{Text: "no time"}, []string{"Winter header"}, 1},
		{"the number in Persian", core.ArchiveQuery{Text: "#۱"}, []string{"Login by code"}, 1},
		{"done", core.ArchiveQuery{State: core.JobDone}, []string{"Login by code"}, 1},
		{"dropped", core.ArchiveQuery{State: core.JobDropped}, []string{"Winter header"}, 1},
		{"a role", core.ArchiveQuery{Roles: []string{p.api.ID}}, []string{"Login by code"}, 1},
		{"another project", core.ArchiveQuery{Projects: []string{p.web.ProjectID}}, nil, 0},
		{"without its project", core.ArchiveQuery{Without: []string{p.api.ProjectID}}, nil, 0},
		{"this Kandoo", core.ArchiveQuery{People: []string{""}}, []string{"Winter header", "Login by code"}, 2},
		{"a colleague", core.ArchiveQuery{People: []string{"sara"}}, nil, 0},
	} {
		if got, all := find(c.q); !slices.Equal(got, c.want) || all != c.all {
			t.Errorf("%s: want %v of %d, got %v of %d", c.name, c.want, c.all, got, all)
		}
	}
	got, err := p.c.Archive(t.Context(), core.ArchiveQuery{Text: "login", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if j := got.Jobs[0]; j.ID != old.ID || j.Body != "" || len(j.Log) != 0 || got.Ends[0] != old.DoneAt.UnixMilli() {
		t.Errorf("want a light line with its end, got %+v, %v", j, got.Ends)
	}
}

func TestAddJob_GoesOnFromAFinishedTaskOfItsProjectOnly(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	old := p.finished(t, core.NewJob{Title: "Login by code"})
	next := done(t)(p.c.AddJob(t.Context(), core.NewJob{ProjectID: p.api.ProjectID, RoleID: p.api.ID, Title: "Login by mail", Follows: old.ID}))
	if next.Follows == nil || *next.Follows != (core.JobRef{ID: old.ID, Num: old.Num, Title: "Login by code"}) {
		t.Errorf("want the way back to the first, got %+v", next.Follows)
	}
	if old = done(t)(p.c.Job(t.Context(), old.ID)); len(old.Next) != 1 || old.Next[0].ID != next.ID {
		t.Errorf("want the way on to the second, got %+v", old.Next)
	}
	for name, n := range map[string]core.NewJob{
		"an open task":    {ProjectID: p.api.ProjectID, Title: "x", Follows: next.ID},
		"another project": {ProjectID: p.web.ProjectID, Title: "x", Follows: old.ID},
	} {
		if _, err := p.c.AddJob(t.Context(), n); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestAddJob_ForAColleagueGoesOnFromTheirFinishedTask(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	old := done(t)(x.sara.AddJob(t.Context(), core.NewJob{ProjectID: r.ProjectID, RoleID: r.ID, Title: "Text message"}))
	done(t)(x.sara.MoveJob(t.Context(), old.ID, "", core.JobDone, ""))
	x.sync()
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "In two languages", Follows: old.ID}))
	x.sync()
	for name, c := range map[string]*core.Core{"sara": x.sara, "ali": x.ali} {
		if at := done(t)(c.Job(t.Context(), j.ID)); at.Follows == nil || at.Follows.ID != old.ID || at.Follows.Title != "Text message" {
			t.Errorf("at %s: want the way back to the first, got %+v", name, at.Follows)
		}
	}
}

func TestClaim_RemindsTheOneThatAskedOnceForEachResult(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s-api")
	p.session(t, p.web, "s-web")
	j := p.ask(t, "Make it fast")
	none := func(when string) {
		t.Helper()
		if m, err := p.c.Claim(t.Context(), "s-web"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("%s: want nothing for the one that asked, got %+v, %v", when, m, err)
		}
	}
	reminded := func(when string) core.Message {
		t.Helper()
		m, err := p.c.Claim(t.Context(), "s-web")
		if err != nil || m.Kind != core.FromCheck || m.Job == nil || m.Job.ID != j.ID {
			t.Fatalf("%s: want a word about the result, got %+v, %v", when, m, err)
		}
		return m
	}
	finish := func(at time.Duration) {
		t.Helper()
		done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s-api"))
		done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", "An index was missing."))
		if m, err := p.c.Claim(t.Context(), "s-web"); err != nil || m.Kind != core.Result {
			t.Fatalf("at %v: want the result itself, got %+v, %v", at, m, err)
		}
	}
	finish(0)
	none("at once")
	after(p.c, 59*time.Minute)
	none("before the hour is over")
	after(p.c, 61*time.Minute)
	if n, err := p.c.Ready(t.Context(), p.web.ID); err != nil || n != 0 {
		t.Errorf("a reminder opens no session: want 0, got %d, %v", n, err)
	}
	m := reminded("after an hour")
	none("a second time")
	if err := p.c.Unclaim(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	reminded("after it could not be handed over")
	done(t)(p.c.ReviewJob(t.Context(), j.ID, p.web.ID, false, "still slow", nil))
	after(p.c, 2*time.Hour)
	finish(2 * time.Hour)
	none("at once for the second result")
	after(p.c, 4*time.Hour)
	reminded("an hour after the second result")
	done(t)(p.c.ReviewJob(t.Context(), j.ID, p.web.ID, true, "", nil))
	after(p.c, 9*time.Hour)
	none("after the check")
}

func TestClaim_RemindsOfAResultThatAColleagueHas(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	ch, r := x.channel()
	openSession(t, x.sara, "s", r)
	openSession(t, x.ali, "a", x.aliRole)
	x.free(x.ali, ch.ID, x.aliRole.ID)
	x.free(x.sara, ch.ID, r.ID)
	m, err := x.ali.Send(t.Context(), core.NewMessage{ChannelID: ch.ID, FromRole: x.aliRole.ID, Kind: core.Task, Title: "API", Checks: []string{"it is fast"}})
	if err != nil {
		t.Fatal(err)
	}
	x.sync()
	id := cardOf(t, x.sara, m.ID).ID
	done(t)(x.sara.StartJob(t.Context(), id, r.ID, "s"))
	done(t)(x.sara.FinishJob(t.Context(), id, r.ID, "s", "done"))
	x.sync()
	if got, err := x.ali.Claim(t.Context(), "a"); err != nil || got.Kind != core.Result {
		t.Fatalf("want the result, got %+v, %v", got, err)
	}
	after(x.ali, 2*time.Hour)
	if got, err := x.ali.Claim(t.Context(), "a"); err != nil || got.Kind != core.FromCheck || got.Job.ID != id {
		t.Fatalf("want a word about the result, got %+v, %v", got, err)
	}
	after(x.sara, 2*time.Hour)
	if got, err := x.sara.Claim(t.Context(), "s"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing for the one that did it, got %+v, %v", got, err)
	}
}
