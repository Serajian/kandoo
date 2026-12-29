package core_test

import (
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// checking is a pair whose user wants to see all finished work.
func checking(t *testing.T) pair {
	t.Helper()
	p := newPair(t)
	if err := p.c.SetSetting(t.Context(), core.SettingJobCheck, "1"); err != nil {
		t.Fatal(err)
	}
	p.session(t, p.api, "s-api")
	return p
}

func TestFinishJob_LeavesWorkForTheUserWhoWantsToSeeIt(t *testing.T) {
	t.Parallel()
	p := checking(t)
	next := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "first"}))
	after := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "second", After: []string{next.ID}}))
	own := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, FromRole: p.api.ID, Title: "its own"}))
	for _, id := range []string{next.ID, own.ID} {
		done(t)(p.c.StartJob(t.Context(), id, p.api.ID, "s-api"))
		done(t)(p.c.FinishJob(t.Context(), id, p.api.ID, "s-api", "All done."))
		if j := wantState(t, p.c, id, core.JobReview); !j.ForUser {
			t.Errorf("%s: want it to wait for the user", j.Title)
		}
		if _, err := p.c.ReviewJob(t.Context(), id, p.api.ID, true, "", nil); !errors.Is(err, core.ErrNotAllowed) {
			t.Errorf("the doer passes its own work: want ErrNotAllowed, got %v", err)
		}
	}
	wantState(t, p.c, after.ID, core.JobWaiting)
	done(t)(p.c.ReviewJob(t.Context(), next.ID, "", true, "", nil))
	if j := wantState(t, p.c, next.ID, core.JobDone); j.ForUser {
		t.Error("want a done job to wait for nobody")
	}
	wantState(t, p.c, after.ID, core.JobReady)
}

func TestReviewJob_BringsWorkTheUserSendsBackToTheSameSession(t *testing.T) {
	t.Parallel()
	p := checking(t)
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a"}))
	done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s-api"))
	for round := 1; round <= 4; round++ { // a person may ask as often as they like
		done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", "Done."))
		j = done(t)(p.c.ReviewJob(t.Context(), j.ID, "", false, "Not yet.", nil))
		if j.State != core.JobReady || !j.Asked || j.ForUser || j.Rounds != round {
			t.Fatalf("round %d: want it ready and on its way, got %s, asked %v, for the user %v, round %d", round, j.State, j.Asked, j.ForUser, j.Rounds)
		}
		m, err := p.c.Claim(t.Context(), "s-api")
		if err != nil || m.Job == nil || m.Job.ID != j.ID {
			t.Fatalf("round %d: want the session to get it again, got %+v, %v", round, m, err)
		}
	}
}

func TestReviewJob_LetsTheRoleThatAskedLookBeforeTheUser(t *testing.T) {
	t.Parallel()
	p := checking(t)
	j := p.ask(t, "Make it fast")
	done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s-api"))
	done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", "An index was missing."))
	if j = wantState(t, p.c, j.ID, core.JobReview); j.ForUser {
		t.Error("want the role that asked to look first")
	}
	done(t)(p.c.ReviewJob(t.Context(), j.ID, p.web.ID, true, "", nil))
	if j = wantState(t, p.c, j.ID, core.JobReview); !j.ForUser {
		t.Error("want it to wait for the user once the role passed it")
	}
	if _, err := p.c.ReviewJob(t.Context(), j.ID, p.web.ID, true, "", nil); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("the role passes it for the user: want ErrNotAllowed, got %v", err)
	}
	done(t)(p.c.ReviewJob(t.Context(), j.ID, "", true, "", nil))
	wantState(t, p.c, j.ID, core.JobDone)
}

func TestFinishJob_EndsWorkThatAColleagueAskedForWithoutTheUser(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	if err := x.sara.SetSetting(t.Context(), core.SettingJobCheck, "1"); err != nil {
		t.Fatal(err)
	}
	r := x.saraRole()
	x.sync()
	id := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "Fix the cart"})).ID
	x.sync()
	done(t)(x.sara.MoveJob(t.Context(), id, "", core.JobReady, ""))
	openSession(t, x.sara, "s", r)
	done(t)(x.sara.StartJob(t.Context(), id, r.ID, "s"))
	done(t)(x.sara.FinishJob(t.Context(), id, r.ID, "s", "Fixed."))
	wantState(t, x.sara, id, core.JobDone)
}
