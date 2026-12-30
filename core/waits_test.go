package core_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// working returns a job of api that a session works on.
func (p pair) working(t *testing.T, title, session string) core.Job {
	t.Helper()
	p.session(t, p.api, session)
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: title}))
	return done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, session))
}

func (p pair) endSession(t *testing.T, id string) {
	t.Helper()
	if err := p.c.EndSession(t.Context(), id); err != nil {
		t.Fatal(err)
	}
}

// claims lists the kinds of everything a session gets now.
func (p pair) claims(t *testing.T, session string) []core.Kind {
	t.Helper()
	var got []core.Kind
	for {
		m, err := p.c.Claim(t.Context(), session)
		if errors.Is(err, core.ErrNotFound) {
			return got
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, m.Kind)
	}
}

func (p pair) finish(t *testing.T, id string) {
	t.Helper()
	done(t)(p.c.FinishJob(t.Context(), id, p.api.ID, "", "It works."))
}

func TestHold_GoesOnInItsSessionOnceEverythingIsOver(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	j := p.working(t, "pay", "s")
	other := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "other"}))
	q := p.send(t, p.api, core.Question, "Which currency?", "", "s")
	j = done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Text: "two things", After: []string{other.ID}, Replies: []string{q.ID}}))
	if j.State != core.JobWaiting || len(j.Waits) != 2 {
		t.Fatalf("want it to wait for two things, got %s, %+v", j.State, j.Waits)
	}
	if _, err := p.c.StartJob(t.Context(), j.ID, p.api.ID, "s"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("start too early: want ErrNotAllowed, got %v", err)
	}
	p.finish(t, other.ID)
	if j = wantState(t, p.c, j.ID, core.JobWaiting); j.Waits[0].Over != core.WaitOK || j.Waits[1].Over != "" {
		t.Errorf("want one of the two over, got %+v", j.Waits)
	}
	p.send(t, p.web, core.Answer, "Euro", q.ID, "")
	if got, want := p.claims(t, "s"), []core.Kind{core.Answer, core.FromBoard}; !slices.Equal(got, want) {
		t.Errorf("want the answer and then the card, got %q", got)
	}
	wantState(t, p.c, j.ID, core.JobDoing)
}

func TestHold_LeavesTheCardReadyWhenItsSessionIsGone(t *testing.T) {
	t.Parallel()
	for name, closeFirst := range map[string]bool{"before": true, "after": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			j := p.working(t, "pay", "s")
			p.session(t, p.api, "s2")
			other := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "other"}))
			done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{After: []string{other.ID}}))
			if closeFirst {
				p.endSession(t, "s")
			}
			p.finish(t, other.ID)
			if !closeFirst {
				if got := p.claims(t, "s2"); len(got) > 0 {
					t.Errorf("want nothing for another session, got %q", got)
				}
				p.endSession(t, "s")
			}
			if j = wantState(t, p.c, j.ID, core.JobReady); j.Asked {
				t.Error("want it to wait for a start, but it is on its way to another session")
			}
		})
	}
}

func TestHold_WaitsForAReplyThatIsAllowed(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn, s.AutoKinds = true, nil })
	j := p.working(t, "pay", "s")
	q := p.send(t, p.api, core.Question, "Which currency?", "", "s")
	done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Replies: []string{q.ID}}))
	a := p.send(t, p.web, core.Answer, "Euro", q.ID, "")
	wantState(t, p.c, j.ID, core.JobWaiting)
	if _, err := p.c.Approve(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, p.c, j.ID, core.JobReady)
}

func TestHold_TellsTheAgentWhatWillNotCome(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	other := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "other"}))
	done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{After: []string{other.ID}}))
	done(t)(p.c.MoveJob(t.Context(), other.ID, "", core.JobDropped, ""))
	if j = wantState(t, p.c, j.ID, core.JobWaiting); j.ForUser {
		t.Error("want the agent to decide while its session is open, not the user")
	}
	m, err := p.c.Claim(t.Context(), "s")
	if err != nil || m.Kind != core.FromNote || m.Title != "lost" || m.Body != "#2 other" {
		t.Errorf("want the session to hear of it, got %+v, %v", m, err)
	}
	p.endSession(t, "s")
	if j = wantState(t, p.c, j.ID, core.JobWaiting); !j.ForUser || j.Reason != core.ReasonLost {
		t.Errorf("want the user to decide without a session, got for user %v, %q", j.ForUser, j.Reason)
	}
}

func TestHold_LosesTheReplyOfAClosedChannel(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	q := p.send(t, p.api, core.Question, "Which currency?", "", "s")
	done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Replies: []string{q.ID}}))
	if err := p.c.CloseChannel(t.Context(), p.ch.ID, false); err != nil {
		t.Fatal(err)
	}
	if j = wantState(t, p.c, j.ID, core.JobWaiting); j.Waits[0].Over != core.WaitLost {
		t.Errorf("want the reply lost, got %+v", j.Waits)
	}
}

func TestHold_RefusesWhatNeverEnds(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	then := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "then", After: []string{j.ID}}))
	over := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "over"}))
	p.finish(t, over.ID)
	notice := p.send(t, p.api, core.Notice, "By the way", "", "s")
	for name, h := range map[string]core.Hold{
		"no reason":             {},
		"a question of no text": {ForUser: true},
		"a circle":              {After: []string{then.ID}},
		"what is over":          {After: []string{over.ID}},
		"reply to a notice":     {Replies: []string{notice.ID}},
	} {
		if _, err := p.c.HoldJob(t.Context(), j.ID, p.api.ID, h); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	// The card of a task stands between the two here.
	m := p.ask(t, "from web")
	web := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.web.ID, Title: "web"}))
	done(t)(p.c.HoldJob(t.Context(), web.ID, p.web.ID, core.Hold{Replies: []string{m.MessageID}}))
	if _, err := p.c.HoldJob(t.Context(), m.ID, p.api.ID, core.Hold{After: []string{web.ID}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a circle over a message: want ErrInvalid, got %v", err)
	}
	wantState(t, p.c, j.ID, core.JobDoing)
}

func TestAnswerJob_GoesToTheSessionOrStaysOnTheCard(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		open bool
		want []core.Kind
	}{"open": {true, []core.Kind{core.FromBoard}}, "closed": {false, nil}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			j := p.working(t, "pay", "s")
			j = done(t)(p.c.HoldJob(t.Context(), j.ID, p.api.ID, core.Hold{Text: "Which gateway?", ForUser: true, Options: []core.Option{{Label: "One"}, {Label: "Two"}}}))
			if j.Ask == nil || !j.ForUser || len(j.Ask.Questions[0].Options) != 2 {
				t.Fatalf("want a question with two options to the user, got %+v", j.Ask)
			}
			if !tt.open {
				p.endSession(t, "s")
				p.session(t, p.api, "s2")
			}
			if _, err := p.c.AnswerJob(t.Context(), j.ID, "older", core.AskAnswer{Texts: []string{"Two"}}); !errors.Is(err, core.ErrWrongStatus) {
				t.Errorf("answer to an older question: want ErrWrongStatus, got %v", err)
			}
			j = done(t)(p.c.AnswerJob(t.Context(), j.ID, j.Ask.ID, core.AskAnswer{Texts: []string{"Two"}}))
			if !slices.ContainsFunc(j.Log, func(l core.JobEntry) bool { return l.Kind == "answer" && l.Text == "Two" && l.Who == "" }) {
				t.Errorf("want the answer on the card, got %+v", j.Log)
			}
			if j.State != core.JobReady || j.ForUser || j.Ask != nil {
				t.Errorf("want it ready and nothing asked, got %s, %v, %+v", j.State, j.ForUser, j.Ask)
			}
			session := map[bool]string{true: "s", false: "s2"}[tt.open]
			if got := p.claims(t, session); !slices.Equal(got, tt.want) {
				t.Errorf("want %q for the session, got %q", tt.want, got)
			}
		})
	}
}

func TestPutAsk_WaitsOnTheCardAndGoesBackToWork(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.web, "free")
	command := core.JobAsk{Session: "s", Tool: "Bash", Text: "rm x"}
	if _, _, err := p.c.PutAsk(t.Context(), core.JobAsk{Session: "free", Tool: "Bash", Text: "ls"}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a session without a card: want ErrNotFound, got %v", err)
	}
	j := p.working(t, "pay", "s")
	_, ask, err := p.c.PutAsk(t.Context(), command)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.c.PutAsk(t.Context(), command); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("a second question at once: want ErrWrongStatus, got %v", err)
	}
	if j = wantState(t, p.c, j.ID, core.JobWaiting); !j.ForUser || j.Ask.Text != "rm x" {
		t.Errorf("want the command shown to the user, got %v, %+v", j.ForUser, j.Ask)
	}
	for _, l := range j.Log {
		if l.Text != "" {
			t.Errorf("want no command in the history, got %q", l.Text)
		}
	}
	done(t)(p.c.AnswerJob(t.Context(), j.ID, ask, core.AskAnswer{OK: true}))
	if j = wantState(t, p.c, j.ID, core.JobDoing); j.Ask == nil || j.Ask.Answer == nil || !j.Ask.Answer.OK {
		t.Fatalf("want a yes on its way to the session, got %+v", j.Ask)
	}
	if err := p.c.EndAsk(t.Context(), j.ID, ask); err != nil {
		t.Fatal(err)
	}
	if j = wantState(t, p.c, j.ID, core.JobDoing); j.Ask != nil {
		t.Errorf("want nothing asked any more, got %+v", j.Ask)
	}
	// One that is answered in the terminal, and one of a Kandoo that stopped.
	for _, end := range []func() error{func() error { return p.c.EndAsk(t.Context(), j.ID, ask) }, func() error { return p.c.EndAsks(t.Context()) }} {
		if _, ask, err = p.c.PutAsk(t.Context(), command); err != nil {
			t.Fatal(err)
		}
		if err := end(); err != nil {
			t.Fatal(err)
		}
		wantState(t, p.c, j.ID, core.JobDoing)
	}
}

func TestEndSession_LeavesItsCardInWork(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	if _, _, err := p.c.PutAsk(t.Context(), core.JobAsk{Session: "s", Tool: "Bash", Text: "ls"}); err != nil {
		t.Fatal(err)
	}
	p.endSession(t, "s")
	if j = wantState(t, p.c, j.ID, core.JobDoing); j.Ask != nil || j.Log[len(j.Log)-1].Kind != "left" {
		t.Errorf("want the question gone and the card left behind, got %+v, %+v", j.Ask, j.Log)
	}
}

func TestRemoveRole_FreesTheTaskWhoseAgentAsksForPermission(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := p.working(t, "pay", "s")
	_, ask, err := p.c.PutAsk(t.Context(), core.JobAsk{Session: "s", Tool: "Bash", Text: "rm x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.c.RemoveRole(t.Context(), j.RoleID); err != nil {
		t.Fatal(err)
	}
	if err := p.c.EndAsk(t.Context(), j.ID, ask); err != nil { // the window closes with its session
		t.Fatal(err)
	}
	if got := wantState(t, p.c, j.ID, core.JobReady); got.Ask != nil || got.RoleID != "" {
		t.Errorf("want nobody on it and nothing asked, got %+v", got)
	}
}

func TestOpen_KnowsWhatIsOverOfTheOrderThatVersion108Kept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := open(t, dir)
	r := addRole(t, c, "api")
	add := func(title string) core.Job {
		t.Helper()
		return done(t)(c.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: title}))
	}
	over, still, free, held := add("over"), add("still"), add("free"), add("held")
	done(t)(c.MoveJob(t.Context(), over.ID, "", core.JobDone, ""))
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "kandoo.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `UPDATE job SET after_id = ?1 WHERE id = ?2; UPDATE job SET after_id = ?3, state = 'waiting' WHERE id = ?4;
		DROP TABLE far_job; DROP TABLE job_wish; DROP TABLE invite; DROP TABLE nudge; DROP INDEX job_follows; ALTER TABLE job DROP COLUMN follows; ALTER TABLE share DROP COLUMN board; ALTER TABLE share DROP COLUMN their_board; ALTER TABLE job DROP COLUMN from_peer;
		ALTER TABLE job DROP COLUMN rank; ALTER TABLE role DROP COLUMN nonstop; ALTER TABLE job DROP COLUMN waits; ALTER TABLE job DROP COLUMN ask; ALTER TABLE ask DROP COLUMN guest;
		ALTER TABLE role DROP COLUMN person; ALTER TABLE channel DROP COLUMN remote_person; PRAGMA user_version = 12`,
		over.ID, free.ID, still.ID, held.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	c = open(t, dir)
	openSession(t, c, "s", r)
	if _, err := c.StartJob(t.Context(), held.ID, r.ID, "s"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("a task behind an open one: want ErrNotAllowed, got %v", err)
	}
	if _, err := c.StartJob(t.Context(), free.ID, r.ID, "s"); err != nil {
		t.Errorf("a task behind one that is done: %v", err)
	}
}
