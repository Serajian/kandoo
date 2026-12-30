package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// done fails the test on an error, and returns the job otherwise.
func done(t *testing.T) func(core.Job, error) core.Job {
	return func(j core.Job, err error) core.Job {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
}

// ask sends a task from web to api and returns its card.
func (p pair) ask(t *testing.T, title string) core.Job {
	t.Helper()
	m, err := p.c.Send(t.Context(), core.NewMessage{ChannelID: p.ch.ID, FromRole: p.web.ID, Kind: core.Task, Title: title, Body: "Now it is slow.", Checks: []string{"it is fast", "tests pass"}, Session: "s-web"})
	if err != nil {
		t.Fatal(err)
	}
	return cardOf(t, p.c, m.ID)
}

func cardOf(t *testing.T, c *core.Core, messageID string) core.Job {
	t.Helper()
	all, err := c.Jobs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range all {
		if j.MessageID == messageID {
			return j
		}
	}
	t.Fatalf("message %s has no card in %+v", messageID, all)
	return core.Job{}
}

func wantState(t *testing.T, c *core.Core, id string, want core.JobState) core.Job {
	t.Helper()
	j := done(t)(c.Job(t.Context(), id))
	if j.State != want {
		t.Errorf("task %q: want %s, got %s", j.Title, want, j.State)
	}
	return j
}

func TestTask_BetweenOwnRolesLiesReadyUntilTheUserStartsIt(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s-api")
	j := p.ask(t, "Make it fast")
	if j.State != core.JobReady || j.Num != 1 || j.FromRole != p.web.ID || j.RoleID != p.api.ID || len(j.Checks) != 2 {
		t.Fatalf("want card 1, ready, from web to api, with two conditions, got %+v", j)
	}
	if m, err := p.c.Claim(t.Context(), "s-api"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want nothing handed over before the start, got %q, %v", m.Title, err)
	}
	done(t)(p.c.AskJob(t.Context(), j.ID))
	m, err := p.c.Claim(t.Context(), "s-api")
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != core.FromBoard || m.Job == nil || m.Job.ID != j.ID {
		t.Errorf("want the card handed over, got %+v", m)
	}
	if j = wantState(t, p.c, j.ID, core.JobDoing); j.Session != "s-api" {
		t.Errorf("want the session on the card, got %q", j.Session)
	}
	if got := p.status(t, j.MessageID); got != core.Delivered {
		t.Errorf("want its message delivered, got %s", got)
	}
}

func TestSend_RefusesATaskOfAnAgentWithoutConditions(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	for _, checks := range [][]string{nil, {}, {"  ", "\n"}} {
		_, err := p.c.Send(t.Context(), core.NewMessage{ChannelID: p.ch.ID, FromRole: p.web.ID, Kind: core.Task, Title: "Do it", Checks: checks})
		if !errors.Is(err, core.ErrInvalid) {
			t.Errorf("conditions %q: want ErrInvalid, got %v", checks, err)
		}
	}
}

func TestReview_BelongsToTheRoleThatAsked(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s-api")
	p.session(t, p.web, "s-web")
	j := p.ask(t, "Make it fast")
	done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s-api"))
	if _, err := p.c.MoveJob(t.Context(), j.ID, p.api.ID, core.JobDone, ""); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("the doer moves it to done: want ErrNotAllowed, got %v", err)
	}
	done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", "An index was missing."))
	wantState(t, p.c, j.ID, core.JobReview)
	if _, err := p.c.ReviewJob(t.Context(), j.ID, p.api.ID, true, "", nil); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("the doer passes its own work: want ErrNotAllowed, got %v", err)
	}
	m, err := p.c.Claim(t.Context(), "s-web")
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != core.Result || m.Job == nil || m.Job.ID != j.ID || m.Body != "An index was missing." {
		t.Errorf("want the result with its card handed to the one who asked, got %+v", m)
	}
	done(t)(p.c.ReviewJob(t.Context(), j.ID, p.web.ID, true, "", nil))
	j = wantState(t, p.c, j.ID, core.JobDone)
	if !j.Checks[0].Done || !j.Checks[1].Done || j.DoneAt.IsZero() {
		t.Errorf("want the conditions met and an end, got %+v, %v", j.Checks, j.DoneAt)
	}
}

func TestReview_SendsWorkBackTwiceAndThenAsksAPerson(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s-api")
	j := p.ask(t, "Make it fast")
	for round := 1; round <= 3; round++ {
		done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s-api"))
		done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", "Try again."))
		if _, err := p.c.ReviewJob(t.Context(), j.ID, p.web.ID, false, " ", []int{2}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("back without a reason: want ErrInvalid, got %v", err)
		}
		j = done(t)(p.c.ReviewJob(t.Context(), j.ID, p.web.ID, false, "Tests fail.", []int{2}))
		want := core.JobReady
		if round == 3 {
			want = core.JobWaiting
		}
		if j.State != want || j.Rounds != round || !j.Checks[0].Done || j.Checks[1].Done {
			t.Fatalf("round %d: want %s with the second condition open, got %s, round %d, %+v", round, want, j.State, j.Rounds, j.Checks)
		}
	}
	if j.Reason != core.ReasonRounds || !j.ForUser {
		t.Errorf("want it to wait for the user because of the rounds, got %q, %v", j.Reason, j.ForUser)
	}
	if j = done(t)(p.c.AskJob(t.Context(), j.ID)); j.State != core.JobReady || j.Rounds != 0 || !j.Asked {
		t.Errorf("after the user goes on: want ready, asked and no rounds, got %+v", j)
	}
}

func TestMoveJob_TakesBackAStartThatNoAgentHasYet(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s1")
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a", Start: true}))
	if _, err := p.c.MoveJob(t.Context(), j.ID, p.api.ID, core.JobReady, ""); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("by an agent: want ErrWrongStatus, got %v", err)
	}
	if j = done(t)(p.c.MoveJob(t.Context(), j.ID, "", core.JobReady, "")); j.State != core.JobReady || j.Asked {
		t.Fatalf("want it ready and not started, got %s, asked %v", j.State, j.Asked)
	}
	if m, err := p.c.Claim(t.Context(), "s1"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing for the agent, got %q, %v", m.Title, err)
	}
	if _, err := p.c.MoveJob(t.Context(), j.ID, "", core.JobReady, ""); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("without a start: want ErrWrongStatus, got %v", err)
	}
	done(t)(p.c.AskJob(t.Context(), j.ID))
	if m, err := p.c.Claim(t.Context(), "s1"); err != nil || m.ID != j.ID {
		t.Errorf("want it handed over after another start, got %q, %v", m.Title, err)
	}
}

func TestAddJob_OfTheUserIsDoneWithoutACheck(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s-api")
	file := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(file, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "Look at it", Files: []string{file}, Start: true}))
	if !j.Manual || !j.Asked || len(j.Files) != 1 || j.Files[0].Name != "shot.png" {
		t.Fatalf("want a card of the user with its file, on its way, got %+v", j)
	}
	if m, err := p.c.Claim(t.Context(), "s-api"); err != nil || m.Job == nil {
		t.Fatalf("want the card, got %+v, %v", m, err)
	}
	if _, err := p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", " "); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("no report: want ErrInvalid, got %v", err)
	}
	done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s-api", "Fine."))
	j = wantState(t, p.c, j.ID, core.JobDone)
	if last := j.Log[len(j.Log)-1]; last.Kind != "result" || last.Text != "Fine." || last.Who != p.api.ID {
		t.Errorf("want the report in the history, got %+v", last)
	}
	if err := p.c.Close(); err != nil {
		t.Fatal(err)
	}
	c := open(t, p.c.Dir())
	if path, err := c.NamedFile(j.Files[0]); err != nil {
		t.Errorf("want the file of the card kept over a restart, got %q, %v", path, err)
	}
}

func TestAddJob_RefusesWhatIsNoCard(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	for name, tc := range map[string]struct {
		in   core.NewJob
		want error
	}{
		"no title":                {core.NewJob{RoleID: p.api.ID, Title: " "}, core.ErrInvalid},
		"two lines":               {core.NewJob{RoleID: p.api.ID, Title: "a\nb"}, core.ErrInvalid},
		"no project":              {core.NewJob{Title: "a"}, core.ErrNotFound},
		"unknown role":            {core.NewJob{RoleID: "none", Title: "a"}, core.ErrNotFound},
		"unknown file":            {core.NewJob{RoleID: p.api.ID, Title: "a", Files: []string{"/none"}}, os.ErrNotExist},
		"after nothing":           {core.NewJob{RoleID: p.api.ID, Title: "a", After: []string{"none"}}, core.ErrNotFound},
		"agent for another role":  {core.NewJob{FromRole: p.web.ID, RoleID: p.api.ID, Title: "a"}, core.ErrNotAllowed},
		"agent with a loose file": {core.NewJob{FromRole: p.web.ID, RoleID: p.web.ID, Title: "a", Files: []string{"/etc/hosts"}}, core.ErrNotAllowed},
	} {
		if _, err := p.c.AddJob(t.Context(), tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: want %v, got %v", name, tc.want, err)
		}
	}
	if all, err := p.c.Jobs(t.Context()); err != nil || len(all) > 0 {
		t.Errorf("want no card left behind, got %+v, %v", all, err)
	}
}

func TestStartJob_GivesACardToOneSessionAndASessionOneCard(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s1")
	p.session(t, p.api, "s2")
	a := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a"}))
	b := done(t)(p.c.AddJob(t.Context(), core.NewJob{ProjectID: p.api.ProjectID, Title: "b"}))
	done(t)(p.c.StartJob(t.Context(), a.ID, p.api.ID, "s1"))
	for name, try := range map[string]func() (core.Job, error){
		"a taken card":       func() (core.Job, error) { return p.c.StartJob(t.Context(), a.ID, p.api.ID, "s2") },
		"a second card":      func() (core.Job, error) { return p.c.StartJob(t.Context(), b.ID, p.api.ID, "s1") },
		"another role":       func() (core.Job, error) { return p.c.StartJob(t.Context(), a.ID, p.web.ID, "s3") },
		"of another project": func() (core.Job, error) { return p.c.StartJob(t.Context(), b.ID, p.web.ID, "s3") },
	} {
		if _, err := try(); !errors.Is(err, core.ErrNotAllowed) {
			t.Errorf("%s: want ErrNotAllowed, got %v", name, err)
		}
	}
	if b = done(t)(p.c.StartJob(t.Context(), b.ID, p.api.ID, "s2")); b.RoleID != p.api.ID {
		t.Errorf("want a card without a role to go to the one who starts it, got %q", b.RoleID)
	}
	if err := p.c.EndSession(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	wantState(t, p.c, a.ID, core.JobDoing)
	done(t)(p.c.MoveJob(t.Context(), b.ID, p.api.ID, core.JobWaiting, "The server is down."))
	if a = done(t)(p.c.StartJob(t.Context(), a.ID, p.api.ID, "s2")); a.Session != "s2" {
		t.Errorf("want the next session to go on with a card left behind, got %q", a.Session)
	}
}

func TestAfter_HoldsACardUntilTheOtherEnds(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s")
	first := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "first"}))
	then := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "then", After: []string{first.ID}, Start: true}))
	if then.State != core.JobWaiting || then.Asked {
		t.Fatalf("want it to wait and not to start, got %+v", then)
	}
	if _, err := p.c.StartJob(t.Context(), then.ID, p.api.ID, "s"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("start too early: want ErrNotAllowed, got %v", err)
	}
	if _, err := p.c.EditJob(t.Context(), first.ID, "", core.JobEdit{After: &[]string{then.ID}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a circle: want ErrInvalid, got %v", err)
	}
	done(t)(p.c.StartJob(t.Context(), first.ID, p.api.ID, "s"))
	done(t)(p.c.FinishJob(t.Context(), first.ID, p.api.ID, "s", "It works."))
	if then = wantState(t, p.c, then.ID, core.JobReady); then.Asked {
		t.Error("want a card nobody has started to stay ready, but it is on its way to a session")
	}
}

func TestJob_InWorkTellsItsSessionWhatChanges(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s")
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a", Body: "old"}))
	body := "new"
	done(t)(p.c.EditJob(t.Context(), j.ID, "", core.JobEdit{Body: &body}))
	done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s"))
	done(t)(p.c.NoteJob(t.Context(), j.ID, "", "Mind the cache."))
	steps := []core.Check{{Text: "read", Done: true}, {Text: "write"}}
	done(t)(p.c.EditJob(t.Context(), j.ID, p.api.ID, core.JobEdit{Steps: &steps, Report: "Half way."}))
	body = "newer"
	done(t)(p.c.EditJob(t.Context(), j.ID, "", core.JobEdit{Body: &body}))
	done(t)(p.c.MoveJob(t.Context(), j.ID, "", core.JobWaiting, ""))
	var got []string
	for {
		m, err := p.c.Claim(t.Context(), "s", core.FromNote)
		if errors.Is(err, core.ErrNotFound) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, m.Title+" "+m.Body)
	}
	slices.Sort(got)
	if want := []string{"edit a\n\nnew", "move ", "note Mind the cache."}; !slices.Equal(got, want) {
		t.Errorf("want the session to hear %q, got %q", want, got)
	}
	if j = wantState(t, p.c, j.ID, core.JobWaiting); j.Reason != core.ReasonHeld || len(j.Steps) != 2 {
		t.Errorf("want it held with its steps, got %q, %+v", j.Reason, j.Steps)
	}
}

func TestUnclaim_PutsACardBackOnItsWay(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s")
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a", Start: true}))
	for range 2 {
		m, err := p.c.Claim(t.Context(), "s")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.c.Unclaim(t.Context(), m.ID); err != nil {
			t.Fatal(err)
		}
		if j = wantState(t, p.c, j.ID, core.JobReady); !j.Asked {
			t.Fatal("want it still asked for")
		}
		if s, err := p.c.Session(t.Context(), "s"); err != nil || s.Busy {
			t.Fatalf("want the session idle again, got %+v, %v", s, err)
		}
	}
}

func TestTask_OfAColleagueNeedsAYesAndEndsWithItsResult(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	openSession(t, x.ali, "s", x.aliRole)
	send := func(title string) (core.Message, core.Job) {
		t.Helper()
		m, err := x.sara.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.saraRole.ID, Kind: core.Task, Title: title, Checks: []string{"it is fast"}})
		if err != nil {
			t.Fatal(err)
		}
		x.carry(t, x.sara, x.ali)
		return m, cardOf(t, x.ali, m.ID)
	}
	m, j := send("Make it fast")
	if j.State != core.JobInbox || j.Body != "" || len(j.Checks) != 1 || j.Checks[0].Text != "it is fast" {
		t.Fatalf("want it in the inbox with its conditions once, got %+v", j)
	}
	if _, err := x.ali.StartJob(t.Context(), j.ID, x.aliRole.ID, "s"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("start before the yes: want ErrNotAllowed, got %v", err)
	}
	if _, err := x.ali.ApproveLater(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	if j = wantState(t, x.ali, j.ID, core.JobReady); j.Asked {
		t.Error("for later: want it not started")
	}
	if _, err := x.ali.MoveJob(t.Context(), j.ID, "", core.JobDone, ""); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("done by hand without a result: want ErrNotAllowed, got %v", err)
	}
	done(t)(x.ali.StartJob(t.Context(), j.ID, x.aliRole.ID, "s"))
	done(t)(x.ali.FinishJob(t.Context(), j.ID, x.aliRole.ID, "s", "Done."))
	wantState(t, x.ali, j.ID, core.JobDone)
	x.carry(t, x.ali, x.sara)
	if got := get(t, x.sara, m.ID).Status; got != core.Done {
		t.Errorf("at the sender: want done, got %s", got)
	}

	m, j = send("Drop it")
	if _, err := x.ali.Reject(t.Context(), m.ID, "No."); err != nil {
		t.Fatal(err)
	}
	if j = wantState(t, x.ali, j.ID, core.JobDropped); j.Reason != "No." {
		t.Errorf("want the reason on the card, got %q", j.Reason)
	}
	if _, err := x.ali.Reopen(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.ali.Approve(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	if j = wantState(t, x.ali, j.ID, core.JobReady); !j.Asked {
		t.Error("do it now: want it started")
	}
}

func TestCancel_DropsTheCard(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	p.session(t, p.api, "s")
	idle, busy := p.ask(t, "one"), p.ask(t, "two")
	done(t)(p.c.StartJob(t.Context(), busy.ID, p.api.ID, "s"))
	for _, j := range []core.Job{idle, busy} {
		p.send(t, p.web, core.Cancel, "Not needed", j.MessageID, "")
		wantState(t, p.c, j.ID, core.JobDropped)
	}
	m, err := p.c.Claim(t.Context(), "s")
	if err != nil || m.Kind != core.Cancel || m.ReplyTo != busy.MessageID {
		t.Errorf("want the session told about the card it works on, got %+v, %v", m, err)
	}
	if m, err := p.c.Claim(t.Context(), "s"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing about the card nobody had, got %+v, %v", m, err)
	}
}

func TestRemoveRole_LeavesItsOpenCardsToNobody(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	mine := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a"}))
	asked := p.ask(t, "b")
	if err := p.c.RemoveRole(t.Context(), p.api.ID); err != nil {
		t.Fatal(err)
	}
	if j := wantState(t, p.c, mine.ID, core.JobReady); j.RoleID != "" {
		t.Errorf("want nobody on it, got %q", j.RoleID)
	}
	wantState(t, p.c, asked.ID, core.JobDropped)
}

func TestSync_ShowsTheCardsOnTheOtherDevice(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Backend")
	j := done(t)(c.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a"}))
	other := open(t, t.TempDir())
	rows, err := c.SyncDiff(t.Context(), map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if err := other.SyncApply(t.Context(), c.DeviceID(), rows); err != nil {
		t.Fatal(err)
	}
	got := done(t)(other.Job(t.Context(), j.ID))
	if got.Title != "a" || got.DeviceID != c.DeviceID() || len(got.Log) != 1 {
		t.Errorf("want the card of the other device with its history, got %+v", got)
	}
	if _, err := other.NoteJob(t.Context(), j.ID, "", "hi"); !errors.Is(err, core.ErrElsewhere) {
		t.Errorf("a change from here: want ErrElsewhere, got %v", err)
	}
}

func TestTakeCompare_GivesOneTurnToEachRoleInEveryPeriod(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	now := time.Now()
	c.SetNow(func() time.Time { return now })
	web, api := addRole(t, c, "Web"), addRole(t, c, "API")
	for _, step := range []struct {
		when  string
		role  string
		later time.Duration
		want  bool
	}{
		{"the first time", web.ID, 0, true},
		{"right after", web.ID, time.Second, false},
		{"another role", api.ID, 0, true},
		{"an hour before the day is over", web.ID, 23 * time.Hour, false},
		{"a day later", web.ID, time.Hour, true},
		{"right after that", web.ID, time.Second, false},
	} {
		now = now.Add(step.later)
		if got, err := c.TakeCompare(t.Context(), step.role, 24*time.Hour); err != nil || got != step.want {
			t.Errorf("%s: want %v, got %v, %v", step.when, step.want, got, err)
		}
	}
}
