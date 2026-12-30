package core_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

type pair struct {
	c        *core.Core
	ch       core.Channel
	web, api core.Role
}

func newPair(t *testing.T) pair {
	t.Helper()
	c := open(t, t.TempDir())
	p := pair{c: c, web: addRole(t, c, "Frontend"), api: addRole(t, c, "Backend")}
	ch, err := c.OpenInternal(t.Context(), p.web.ID, p.api.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.ch = ch
	return p
}

func (p pair) set(t *testing.T, role core.Role, change func(*core.Side)) {
	t.Helper()
	ch, err := p.c.Channel(t.Context(), p.ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ch.Sides {
		if s.RoleID == role.ID {
			change(&s)
			if err := p.c.SetSide(t.Context(), ch.ID, s); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (p pair) send(t *testing.T, from core.Role, kind core.Kind, title, replyTo, session string) core.Message {
	t.Helper()
	m, err := p.c.Send(t.Context(), core.NewMessage{ChannelID: p.ch.ID, FromRole: from.ID, Kind: kind, Title: title, ReplyTo: replyTo, Session: session})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (p pair) session(t *testing.T, role core.Role, id string) {
	t.Helper()
	if err := p.c.StartSession(t.Context(), core.Session{ID: id, RoleID: role.ID, Agent: core.Claude}); err != nil {
		t.Fatal(err)
	}
}

func (p pair) status(t *testing.T, id string) core.Status {
	t.Helper()
	m, err := p.c.Message(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return m.Status
}

func TestSend_RefusesAMessageWithoutAnOpenChannel(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	other := addRole(t, p.c, "Stranger")
	msg := core.NewMessage{ChannelID: "none", FromRole: p.web.ID, Kind: core.Notice, Title: "hi"}
	if _, err := p.c.Send(t.Context(), msg); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown channel: want ErrNotFound, got %v", err)
	}
	msg.ChannelID, msg.FromRole = p.ch.ID, other.ID
	if _, err := p.c.Send(t.Context(), msg); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("role outside the channel: want ErrNotAllowed, got %v", err)
	}
	if err := p.c.CloseChannel(t.Context(), p.ch.ID, false); err != nil {
		t.Fatal(err)
	}
	msg.FromRole = p.web.ID
	if _, err := p.c.Send(t.Context(), msg); !errors.Is(err, core.ErrClosed) {
		t.Errorf("closed channel: want ErrClosed, got %v", err)
	}
}

func TestMessage_ReachesNoAgentBeforeTheUserApproves(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s-api")
	m := p.send(t, p.web, core.Question, "Which path?", "", "s-web")
	if m.Status != core.Waiting {
		t.Fatalf("want waiting, got %s", m.Status)
	}
	if _, err := p.c.Claim(t.Context(), "s-api"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want nothing to claim before approval, got %v", err)
	}
	if _, err := p.c.Approve(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	got, err := p.c.Claim(t.Context(), "s-api")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != m.ID || p.status(t, m.ID) != core.Delivered {
		t.Errorf("want message %s delivered, got %s with status %s", m.ID, got.ID, p.status(t, m.ID))
	}
	if _, err := p.c.Claim(t.Context(), "s-api"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want each message handed over once, got %v", err)
	}
}

func TestApproval_FollowsEachSidesOwnSettings(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.web, func(s *core.Side) { s.AskOut = true })
	p.set(t, p.api, func(s *core.Side) { s.AutoKinds = []core.Kind{core.Notice} })

	notice := p.send(t, p.web, core.Notice, "API moved", "", "")
	if notice.Status != core.Held {
		t.Fatalf("want the sender's user asked first, got %s", notice.Status)
	}
	if _, err := p.c.Approve(t.Context(), notice.ID); err != nil {
		t.Fatal(err)
	}
	if got := p.status(t, notice.ID); got != core.Approved {
		t.Errorf("notice skips the receiver: want approved, got %s", got)
	}
	question := p.send(t, p.web, core.Question, "Fix it?", "", "")
	if _, err := p.c.Approve(t.Context(), question.ID); err != nil {
		t.Fatal(err)
	}
	if got := p.status(t, question.ID); got != core.Waiting {
		t.Errorf("question still asks the receiver: want waiting, got %s", got)
	}
}

func TestReject_StopsTheMessageAndKeepsTheReason(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	m := p.send(t, p.web, core.Question, "Drop the table?", "", "")
	if _, err := p.c.Reject(t.Context(), m.ID, " not on production "); err != nil {
		t.Fatal(err)
	}
	got, err := p.c.Message(t.Context(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != core.Rejected || got.Reason != "not on production" {
		t.Errorf("want rejected with its reason, got %s %q", got.Status, got.Reason)
	}
	if _, err := p.c.Approve(t.Context(), m.ID); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("want a rejected message to stay rejected, got %v", err)
	}
}

func TestAnswer_GoesBackToTheSessionThatAskedAndClosesTheQuestion(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	direct := func(s *core.Side) { s.AskIn = false }
	p.set(t, p.web, direct)
	p.set(t, p.api, direct)
	p.session(t, p.web, "asker")
	p.session(t, p.api, "s-api")
	q := p.send(t, p.web, core.Question, "Which path?", "", "asker")
	if _, err := p.c.Claim(t.Context(), "s-api"); err != nil {
		t.Fatal(err)
	}
	p.session(t, p.web, "newer") // now the last active one
	a := p.send(t, p.api, core.Answer, "v2/orders", q.ID, "s-api")
	if got := p.status(t, q.ID); got != core.Done {
		t.Errorf("want the question done, got %s", got)
	}
	if _, err := p.c.Claim(t.Context(), "newer"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing for the other session, got %v", err)
	}
	got, err := p.c.Claim(t.Context(), "asker")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != a.ID || got.ThreadID != q.ID {
		t.Errorf("want answer %s in thread %s, got %+v", a.ID, q.ID, got)
	}
}

func TestClaim_GivesUrgentMessagesFirstOnlyWhenTheReceiverAcceptsUrgency(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		accept bool
		want   string
	}{"accepted": {true, "second"}, "ignored": {false, "first"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			p.set(t, p.api, func(s *core.Side) { s.AskIn, s.AcceptUrgent = false, tc.accept })
			p.session(t, p.api, "s")
			p.send(t, p.web, core.Notice, "first", "", "")
			if _, err := p.c.Send(t.Context(), core.NewMessage{ChannelID: p.ch.ID, FromRole: p.web.ID, Kind: core.Notice, Title: "second", Urgent: true}); err != nil {
				t.Fatal(err)
			}
			got, err := p.c.Claim(t.Context(), "s")
			if err != nil {
				t.Fatal(err)
			}
			if got.Title != tc.want {
				t.Errorf("want %q first, got %q", tc.want, got.Title)
			}
		})
	}
}

func TestMessage_StaysInTheMailboxUntilASessionOpens(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	m := p.send(t, p.web, core.Notice, "hello", "", "")
	if got := p.status(t, m.ID); got != core.Approved {
		t.Fatalf("want approved and waiting for a session, got %s", got)
	}
	p.session(t, p.api, "late")
	if got, err := p.c.Claim(t.Context(), "late"); err != nil || got.ID != m.ID {
		t.Errorf("want message %s for the new session, got %s, %v", m.ID, got.ID, err)
	}
}

func TestRemind_StopsAtTheCap(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.web, func(s *core.Side) { s.RemindOut = 1 })
	p.set(t, p.api, func(s *core.Side) { s.RemindIn = 2 })
	m := p.send(t, p.web, core.Question, "Which path?", "", "")
	if err := p.c.Remind(t.Context(), m.ID, p.web.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := p.c.Remind(t.Context(), m.ID, p.web.ID, false); !errors.Is(err, core.ErrReminderCap) {
		t.Errorf("agent past its cap: want ErrReminderCap, got %v", err)
	}
	if err := p.c.Remind(t.Context(), m.ID, p.web.ID, true); err != nil {
		t.Errorf("the user may still remind, got %v", err)
	}
	if err := p.c.Remind(t.Context(), m.ID, p.web.ID, true); !errors.Is(err, core.ErrReminderCap) {
		t.Errorf("past the receiver's cap: want ErrReminderCap, got %v", err)
	}
	if err := p.c.Remind(t.Context(), m.ID, p.api.ID, true); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("receiver reminding itself: want ErrNotAllowed, got %v", err)
	}
}

func TestSend_RefusesRepliesThatDoNotFit(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	q := p.send(t, p.web, core.Question, "Which path?", "", "")
	for name, n := range map[string]core.NewMessage{
		"answer to nothing":          {FromRole: p.api.ID, Kind: core.Answer, Title: "x"},
		"answer to the own question": {FromRole: p.web.ID, Kind: core.Answer, Title: "x", ReplyTo: q.ID},
		"result for a question":      {FromRole: p.api.ID, Kind: core.Result, Title: "x", ReplyTo: q.ID},
		"cancel by the receiver":     {FromRole: p.api.ID, Kind: core.Cancel, Title: "x", ReplyTo: q.ID},
		"no title":                   {FromRole: p.web.ID, Kind: core.Notice, Title: "  "},
		"unknown kind":               {FromRole: p.web.ID, Kind: "poke", Title: "x"},
	} {
		n.ChannelID = p.ch.ID
		if _, err := p.c.Send(t.Context(), n); err == nil {
			t.Errorf("%s: want an error, got nil", name)
		}
	}
}

func TestCloseChannel_DropsUndeliveredMessagesOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	for _, drop := range []bool{true, false} {
		p := newPair(t)
		m := p.send(t, p.web, core.Notice, "hello", "", "")
		if err := p.c.CloseChannel(t.Context(), p.ch.ID, drop); err != nil {
			t.Fatal(err)
		}
		_, err := p.c.Message(t.Context(), m.ID)
		if gone := errors.Is(err, core.ErrNotFound); gone != drop {
			t.Errorf("drop %v: want gone %v, got error %v", drop, drop, err)
		}
	}
}

func TestSnooze_HoldsMessagesBackFromTheAgent(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	p.session(t, p.api, "s")
	p.send(t, p.web, core.Notice, "hello", "", "")
	scope := core.SnoozeProject(p.api.ProjectID)
	if err := p.c.Snooze(t.Context(), scope, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.Claim(t.Context(), "s"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("while held: want ErrNotFound, got %v", err)
	}
	if err := p.c.Snooze(t.Context(), scope, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.Claim(t.Context(), "s"); err != nil {
		t.Errorf("after the hold: want the message, got %v", err)
	}
}

func TestSessionIdle_EndsMessagesThatWantNoReplyAndTellsOwnWorkApart(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	p.session(t, p.api, "s")
	events := func() int {
		all, err := p.c.Events(t.Context(), 100)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range all {
			if e.Code == "session.done" {
				n++
			}
		}
		return n
	}
	notice := p.send(t, p.web, core.Notice, "hello", "", "")
	if _, err := p.c.Claim(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if err := p.c.SessionIdle(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if got := p.status(t, notice.ID); got != core.Done {
		t.Errorf("notice: want done, got %s", got)
	}
	if n := events(); n != 0 {
		t.Errorf("work from a message: want no own-work event, got %d", n)
	}
	if err := p.c.SessionBusy(t.Context(), "s", "fix the header"); err != nil {
		t.Fatal(err)
	}
	if err := p.c.SessionIdle(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if n := events(); n != 1 {
		t.Errorf("own work: want one event, got %d", n)
	}
}

// ownDone are the turns the user is told of, by what they were about.
func ownDone(t *testing.T, c *core.Core) (all []string) {
	t.Helper()
	events, err := c.Events(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Code == "session.done" {
			all = append(all, e.Args[0])
		}
	}
	return all
}

func TestSessionIdle_TellsTheTurnOfTheUserAlsoWhenANoteCameIntoIt(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s")
	if err := p.c.SessionBusy(t.Context(), "s", "fix the header"); err != nil {
		t.Fatal(err)
	}
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a"}))
	done(t)(p.c.StartJob(t.Context(), j.ID, p.api.ID, "s"))
	done(t)(p.c.NoteJob(t.Context(), j.ID, "", "Mind the cache."))
	if _, err := p.c.Claim(t.Context(), "s", core.FromNote); err != nil {
		t.Fatal(err)
	}
	if err := p.c.SessionIdle(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if got := ownDone(t, p.c); len(got) != 1 || got[0] != "fix the header" {
		t.Errorf("told %q, want the turn of the user", got)
	}
}

func TestSessionIdle_TellsWhenAnAgentLeavesATaskOfTheBoardOpen(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.session(t, p.api, "s")
	for _, finish := range []bool{true, false} {
		j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "left", Start: true}))
		if _, err := p.c.Claim(t.Context(), "s"); err != nil {
			t.Fatal(err)
		}
		if finish {
			done(t)(p.c.FinishJob(t.Context(), j.ID, p.api.ID, "s", "It works."))
		}
		if err := p.c.SessionIdle(t.Context(), "s"); err != nil {
			t.Fatal(err)
		}
		if got := ownDone(t, p.c); finish && len(got) != 0 || !finish && (len(got) != 1 || got[0] != "left") {
			t.Errorf("finished %v: told %q", finish, got)
		}
	}
}

func TestWipeClosedThreads_WaitsAWeekAfterTheWholeThreadIsClosed(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	direct := func(s *core.Side) { s.AskIn = false }
	p.set(t, p.web, direct)
	p.set(t, p.api, direct)
	p.session(t, p.web, "asker")
	if err := p.c.SetSetting(t.Context(), core.SettingAutoDelete, "1"); err != nil {
		t.Fatal(err)
	}
	q := p.send(t, p.web, core.Question, "Which path?", "", "asker")
	p.send(t, p.api, core.Answer, "v2", q.ID, "")
	wiped := func() bool {
		if err := p.c.WipeClosedThreads(t.Context()); err != nil {
			t.Fatal(err)
		}
		return get(t, p.c, q.ID).Wiped
	}
	later := func(d time.Duration) { p.c.SetNow(func() time.Time { return time.Now().Add(d) }) }
	later(30 * 24 * time.Hour)
	if wiped() {
		t.Fatal("the answer was not read yet: want the question kept, however old")
	}
	later(0)
	if _, err := p.c.Claim(t.Context(), "asker"); err != nil {
		t.Fatal(err)
	}
	if err := p.c.SessionIdle(t.Context(), "asker"); err != nil {
		t.Fatal(err)
	}
	if wiped() {
		t.Error("the thread closed just now: want it kept for the user to see")
	}
	later(6 * 24 * time.Hour)
	if wiped() {
		t.Error("six days after the thread closed: want it kept")
	}
	later(8 * 24 * time.Hour)
	if !wiped() {
		t.Error("a week after the thread closed: want it cleared")
	}
}

func TestMoveProjects_KeepsOrClosesChannelsThatLoseTheirWorkspace(t *testing.T) {
	t.Parallel()
	for _, keep := range []bool{true, false} {
		p := newPair(t)
		if err := p.c.MoveProjects(t.Context(), []string{p.api.ProjectID}, "", keep); err != nil {
			t.Fatal(err)
		}
		ch, err := p.c.Channel(t.Context(), p.ch.ID)
		if err != nil {
			t.Fatal(err)
		}
		if ch.Open != keep || ch.Legacy != keep {
			t.Errorf("keep %v: got open %v, legacy %v", keep, ch.Open, ch.Legacy)
		}
		if _, err := p.c.OpenInternal(t.Context(), addRole(t, p.c, "Other").ID, p.api.ID); !errors.Is(err, core.ErrNotAllowed) {
			t.Errorf("no shared workspace: want ErrNotAllowed, got %v", err)
		}
	}
}

func TestProposeCard_WaitsForTheUserUnlessTheRoleSaysOtherwise(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	out, err := p.c.ProposeCard(t.Context(), p.web.ID, "I build the shop pages")
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.c.Role(t.Context(), p.web.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out || r.Card != "" || r.CardNew == "" {
		t.Fatalf("want the card to wait, got published %v, %+v", out, r)
	}
	r.CardDirect = true
	if err := p.c.SetRole(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if out, err = p.c.ProposeCard(t.Context(), p.web.ID, "I build the shop"); err != nil || !out {
		t.Errorf("want the card published, got %v, %v", out, err)
	}
}

func TestWipe_LeavesNothingToReadAndTheMessageDoesNotReachAnAgent(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	first := p.send(t, p.web, core.Notice, "Secret plan", "", "")
	second := p.send(t, p.web, core.Notice, "More of it", first.ID, "")
	if _, err := p.c.Wipe(t.Context(), []string{first.ID}); err != nil {
		t.Fatal(err)
	}
	if got := get(t, p.c, first.ID).Title; got != "Secret plan" {
		t.Errorf("the thread goes on: want its title kept, got %q", got)
	}
	if _, err := p.c.Wipe(t.Context(), []string{second.ID}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first.ID, second.ID} {
		if got := get(t, p.c, id); got.Title != "" || got.Body != "" || !got.Wiped {
			t.Errorf("want nothing left to read, got title %q, body %q, wiped %v", got.Title, got.Body, got.Wiped)
		}
	}
	p.session(t, p.api, "s")
	if got, err := p.c.Claim(t.Context(), "s"); got.ID != "" {
		t.Errorf("want no cleared message for the agent, got %+v, %v", got, err)
	}
}

func TestWipe_KeepsAMessageThatWaitsForTheUserHereAndClearsTheRest(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	m := p.send(t, p.web, core.Notice, "Decide first", "", "")
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	free := p.send(t, p.web, core.Notice, "No question", "", "")
	if n, err := p.c.Wipe(t.Context(), []string{m.ID, free.ID}); err != nil || n != 1 {
		t.Errorf("want one message cleared, got %d, %v", n, err)
	}
	if got := get(t, p.c, m.ID); got.Wiped || got.Title != "Decide first" {
		t.Errorf("want the message as it was, got %+v", got)
	}
	if !get(t, p.c, free.ID).Wiped {
		t.Error("want the message without a question cleared")
	}
}
