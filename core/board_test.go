package core_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// board plays the network for the tasks of a share.
func (x shared) board(from, to *core.Core) {
	x.t.Helper()
	boards, err := from.Boards(x.t.Context(), to.DeviceID())
	if err != nil {
		x.t.Fatal(err)
	}
	for _, b := range boards {
		changed, all, _ := b.Diff(nil)
		var cards []json.RawMessage
		for _, id := range changed {
			cards = append(cards, b.Jobs[id])
		}
		if err := to.ReceiveBoard(x.t.Context(), from.Identity().ID(), b.ShareID, cards, all); err != nil {
			x.t.Fatal(err)
		}
	}
}

// sync lets both ends tell all they have to say.
func (x shared) sync() {
	x.t.Helper()
	for range 3 {
		for _, way := range [][2]*core.Core{{x.ali, x.sara}, {x.sara, x.ali}} {
			x.tell(way[0], way[1])
			x.board(way[0], way[1])
			out, err := way[0].Outbox(x.t.Context(), way[1].DeviceID())
			if err != nil {
				x.t.Fatal(err)
			}
			for _, o := range out {
				if err := way[1].Receive(x.t.Context(), way[0].Identity().ID(), o.Envelope, nil, ""); err != nil {
					x.t.Fatal(err)
				}
				if err := way[0].Arrived(x.t.Context(), o.ID); err != nil {
					x.t.Fatal(err)
				}
			}
		}
	}
}

// channel opens one between ali's role and a new one of sara.
func (x shared) channel() (core.Channel, core.Role) {
	x.t.Helper()
	r := x.ask()
	ch, err := x.ali.AcceptAsk(x.t.Context(), share(x.t, x.ali).Asks[0].ID, side(x.t, x.ali, x.aliRole.ID))
	if err != nil {
		x.t.Fatal(err)
	}
	x.sync()
	return ch, r
}

// free lets everything from the other end through to a role.
func (x shared) free(c *core.Core, ch, role string) {
	x.t.Helper()
	s := side(x.t, c, role)
	s.AskIn, s.AskOut = false, false
	if err := c.SetSide(x.t.Context(), ch, s); err != nil {
		x.t.Fatal(err)
	}
}

// private is a role of sara in a project she shares with nobody.
func (x shared) private() core.Role {
	x.t.Helper()
	p, err := x.sara.AddProject(x.t.Context(), "Private", "")
	if err != nil {
		x.t.Fatal(err)
	}
	r, err := x.sara.AddRole(x.t.Context(), core.NewRole{ProjectID: p.ID, Name: "Private", Folder: x.t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		x.t.Fatal(err)
	}
	return r
}

func nobody(t *testing.T, c *core.Core, id string) {
	t.Helper()
	if j, err := c.Job(t.Context(), id); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want no such card, got %+v, %v", j, err)
	}
}

func TestBoards_ShowACardWithoutWhatTheAgentAndItsUserSay(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	openSession(t, x.sara, "s", r)
	other := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: x.private().ID, Title: "a secret plan"}))
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "Cart", Body: "all of it", Checks: []string{"it adds up"}}))
	if _, err := x.sara.StartJob(t.Context(), j.ID, r.ID, "s"); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.HoldJob(t.Context(), j.ID, r.ID, core.Hold{Text: "is the password 1234?", ForUser: true, After: []string{other.ID}}); err != nil {
		t.Fatal(err)
	}
	x.sync()
	got, err := x.ali.Job(t.Context(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Cart" || got.Body != "all of it" || len(got.Checks) != 1 || got.State != core.JobWaiting || !got.ForUser || !got.Live || !got.Direct || got.PeerID != x.sara.Identity().ID() || got.AskedBy != got.PeerID {
		t.Errorf("card = %+v", got)
	}
	if got.Names[r.ID] != "Frontend" || got.Session != "" || got.Ask != nil {
		t.Errorf("want the name of the role, no session and no question, got %+v", got)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"1234", "secret plan"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("%q left the house: %s", secret, b)
		}
	}
	nobody(t, x.ali, other.ID)
	if _, err := x.ali.HoldJob(t.Context(), j.ID, "", core.Hold{}); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("hold the card of a colleague: want ErrNotAllowed, got %v", err)
	}
}

func TestSetBoard_HidesTheCardsAgain(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: x.aliRole.ID, Title: "a"}))
	x.sync()
	wantState(t, x.sara, j.ID, core.JobReady)
	if err := x.ali.SetBoard(t.Context(), shareID, false); err != nil {
		t.Fatal(err)
	}
	x.sync()
	nobody(t, x.sara, j.ID)
	if got := share(t, x.sara).TheirBoard; got != core.BoardOff {
		t.Errorf("sara hears %q about the board, want off", got)
	}
}

func TestEndShare_TakesTheCardsAway(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: x.aliRole.ID, Title: "a"}))
	x.sync()
	mine := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: x.saraRole().ID, Title: "b", After: []string{j.ID}}))
	if err := x.ali.EndShare(t.Context(), shareID); err != nil {
		t.Fatal(err)
	}
	x.sync()
	nobody(t, x.sara, j.ID)
	if got := wantState(t, x.sara, mine.ID, core.JobWaiting); got.Reason != core.ReasonLost {
		t.Errorf("what waited for it: reason = %q, want %q", got.Reason, core.ReasonLost)
	}
}

func TestReceiveBoard_IgnoresStrangersAndOtherProjects(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	card := func(project string) []json.RawMessage {
		return []json.RawMessage{json.RawMessage(`{"id":"ab","project":"` + project + `","by":"` + x.ali.Identity().ID() + `","title":"t","state":"ready","since":1,"created":1}`)}
	}
	if err := x.sara.ReceiveBoard(t.Context(), "somebody", shareID, card(x.aliRole.ProjectID), nil); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.ReceiveBoard(t.Context(), x.ali.Identity().ID(), shareID, card("cd"), nil); err != nil {
		t.Fatal(err)
	}
	nobody(t, x.sara, "ab")
	if err := x.sara.ReceiveBoard(t.Context(), x.ali.Identity().ID(), shareID, []json.RawMessage{json.RawMessage(`{"id":"../a"}`)}, nil); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a card with a path for an id: want ErrInvalid, got %v", err)
	}
}

func TestWait_ForTheTaskOfAColleagueEndsWithIt(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "API"}))
	x.sync()
	mine := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: x.aliRole.ID, Title: "Page", After: []string{j.ID}}))
	if mine.State != core.JobWaiting || mine.Waits[0].Name != "peer #1 API" {
		t.Fatalf("want it to wait for sara's task by name, got %+v", mine)
	}
	if _, err := x.sara.MoveJob(t.Context(), j.ID, "", core.JobDone, ""); err != nil {
		t.Fatal(err)
	}
	x.sync()
	wantState(t, x.ali, mine.ID, core.JobReady)
}

func TestAddJob_ForAColleagueWaitsInTheirInbox(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "Text message", Body: "short"}))
	if j.State != core.JobInbox || j.PeerID != x.sara.Identity().ID() || len(j.Wishes) != 1 || j.AskedBy != "" {
		t.Fatalf("want a card on its way to sara, got %+v", j)
	}
	x.sync()
	if j = wantState(t, x.ali, j.ID, core.JobInbox); j.Num != 1 || len(j.Wishes) != 0 {
		t.Errorf("want sara's card in its place, got %+v", j)
	}
	at := wantState(t, x.sara, j.ID, core.JobInbox)
	if !at.Manual || at.AskedBy != x.ali.Identity().ID() || at.Body != "short" {
		t.Errorf("card at sara = %+v", at)
	}
	openSession(t, x.sara, "s", r)
	if _, err := x.sara.StartJob(t.Context(), j.ID, r.ID, "s"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("start before the yes: want ErrNotAllowed, got %v", err)
	}
	if _, err := x.sara.AskJob(t.Context(), j.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.Claim(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.FinishJob(t.Context(), j.ID, r.ID, "s", "it is sent"); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if j = wantState(t, x.ali, j.ID, core.JobDone); j.Log[len(j.Log)-1].Text != "it is sent" {
		t.Errorf("want the report, got %+v", j.Log)
	}
}

func TestReview_ByAColleagueReturnsAndClosesTheTask(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	ch, r := x.channel()
	openSession(t, x.sara, "s", r)
	openSession(t, x.ali, "a", x.aliRole)
	x.free(x.ali, ch.ID, x.aliRole.ID)
	m, err := x.ali.Send(t.Context(), core.NewMessage{ChannelID: ch.ID, FromRole: x.aliRole.ID, Kind: core.Task, Title: "API", Checks: []string{"it is fast", "it is safe"}})
	if err != nil {
		t.Fatal(err)
	}
	x.sync()
	id := cardOf(t, x.sara, m.ID).ID
	if _, err := x.sara.Approve(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.Claim(t.Context(), "s"); err != nil {
		t.Fatal(err)
	}
	finish := func() {
		t.Helper()
		if _, err := x.sara.FinishJob(t.Context(), id, r.ID, "s", "done"); err != nil {
			t.Fatal(err)
		}
		held, err := x.sara.Messages(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range held {
			if m.Status == core.Held {
				if _, err := x.sara.Approve(t.Context(), m.ID); err != nil {
					t.Fatal(err)
				}
			}
		}
		x.sync()
	}
	finish()
	wantState(t, x.sara, id, core.JobReview)
	if _, err := x.sara.MoveJob(t.Context(), id, "", core.JobDone, ""); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("sara closes it without the check: want ErrNotAllowed, got %v", err)
	}
	got, err := x.ali.Claim(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Job == nil || got.Job.ID != id {
		t.Errorf("want the result to come with the card to check, got %+v", got.Job)
	}
	j, err := x.ali.ReviewJob(t.Context(), id, x.aliRole.ID, false, "too slow", []int{1})
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Wishes) != 1 || j.Wishes[0].Who != x.aliRole.ID {
		t.Errorf("want the check on its way, got %+v", j.Wishes)
	}
	x.sync()
	at := wantState(t, x.sara, id, core.JobReview)
	if len(at.Wishes) != 1 || at.Wishes[0].Status != core.WishWaits || at.Wishes[0].Text != "too slow" {
		t.Fatalf("want it to wait for sara's yes, because the channel asks for one, got %+v", at.Wishes)
	}
	if err := x.sara.AnswerWish(t.Context(), at.Wishes[0].ID, true, ""); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if at = wantState(t, x.ali, id, core.JobReady); at.Rounds != 1 || at.Checks[0].Done || !at.Checks[1].Done || len(at.Wishes) != 0 {
		t.Errorf("want it back once with one condition open, got %+v", at)
	}
	if _, err := x.sara.StartJob(t.Context(), id, r.ID, "s"); err != nil {
		t.Fatal(err)
	}
	finish()
	if _, err := x.ali.ReviewJob(t.Context(), id, "", true, "", nil); err != nil {
		t.Fatal(err)
	}
	x.sync()
	wantState(t, x.sara, id, core.JobDone) // a bare yes brings no text to the agent
	wantState(t, x.ali, id, core.JobDone)
}

func TestReviewJob_WorksForARoleOutsideWhatIsShared(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.private()
	if err := x.sara.AskChannel(t.Context(), r.ID, x.aliRole.ID); err != nil {
		t.Fatal(err)
	}
	x.sync()
	ch, err := x.ali.AcceptAsk(t.Context(), share(t, x.ali).Asks[0].ID, side(t, x.ali, x.aliRole.ID))
	if err != nil {
		t.Fatal(err)
	}
	x.sync()
	x.free(x.ali, ch.ID, x.aliRole.ID)
	x.free(x.sara, ch.ID, r.ID)
	m, err := x.sara.Send(t.Context(), core.NewMessage{ChannelID: ch.ID, FromRole: r.ID, Kind: core.Task, Title: "a", Checks: []string{"it works"}})
	if err != nil {
		t.Fatal(err)
	}
	x.sync()
	openSession(t, x.ali, "a", x.aliRole)
	id := cardOf(t, x.ali, m.ID).ID
	if _, err := x.ali.StartJob(t.Context(), id, x.aliRole.ID, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := x.ali.FinishJob(t.Context(), id, x.aliRole.ID, "a", "done"); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if _, err := x.sara.ReviewJob(t.Context(), id, r.ID, true, "", nil); err != nil {
		t.Fatal(err)
	}
	x.sync()
	wantState(t, x.ali, id, core.JobDone)
}

func TestEditJob_TwiceSendsAColleagueTheLastTextInOnePiece(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	_, r := x.channel()
	id := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a", Body: "old"})).ID
	x.sync()
	edit := func(e core.JobEdit) {
		t.Helper()
		if _, err := x.ali.EditJob(t.Context(), id, "", e); err != nil {
			t.Fatal(err)
		}
	}
	title, body, last := "b", "new", "c"
	edit(core.JobEdit{Title: &title, Body: &body})
	x.sync() // it waits for sara
	edit(core.JobEdit{Title: &last})
	x.sync()
	at := wantState(t, x.sara, id, core.JobInbox)
	if len(at.Wishes) != 1 || *at.Wishes[0].Title != "c" || *at.Wishes[0].Body != "new" {
		t.Fatalf("want one edit with both changes, got %+v", at.Wishes)
	}
	if err := x.sara.AnswerWish(t.Context(), at.Wishes[0].ID, true, ""); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if j := wantState(t, x.ali, id, core.JobInbox); j.Title != "c" || j.Body != "new" || len(j.Wishes) != 0 {
		t.Errorf("want the last text and nothing on its way, got %+v", j)
	}
}

func TestNoteJob_ReachesTheAgentOfAColleagueOnlyWhenTheirChannelLetsItThrough(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	ch, r := x.channel()
	openSession(t, x.sara, "s", r)
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a"}))
	if _, err := x.sara.StartJob(t.Context(), j.ID, r.ID, "s"); err != nil {
		t.Fatal(err)
	}
	x.sync()
	note := func(text string) core.Job {
		t.Helper()
		if _, err := x.ali.NoteJob(t.Context(), j.ID, "", text); err != nil {
			t.Fatal(err)
		}
		x.sync()
		return wantState(t, x.sara, j.ID, core.JobDoing)
	}
	at := note("use blue")
	if len(at.Wishes) != 1 || at.Log[len(at.Log)-1].Text == "use blue" {
		t.Fatalf("want the note held back, got %+v", at)
	}
	if _, err := x.sara.Claim(t.Context(), "s"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing for the agent yet, got %v", err)
	}
	if err := x.sara.AnswerWish(t.Context(), at.Wishes[0].ID, false, "no, red"); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if w := wantState(t, x.ali, j.ID, core.JobDoing).Wishes; len(w) != 1 || w[0].Status != core.WishRefused || w[0].Reason != "no, red" {
		t.Fatalf("want ali to read the no, got %+v", w)
	} else if err := x.ali.ForgetWish(t.Context(), w[0].ID); err != nil {
		t.Fatal(err)
	}
	x.free(x.sara, ch.ID, r.ID)
	if at = note("use red"); len(at.Wishes) != 0 {
		t.Errorf("want the note let through, got %+v", at.Wishes)
	}
	if m, err := x.sara.Claim(t.Context(), "s"); err != nil || m.Kind != core.FromNote || m.Body != "use red" {
		t.Errorf("want the note for the agent, got %+v, %v", m, err)
	}
}

func TestReceiveShares_RefusesWishesThatAreNotForThePeerToHave(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	own := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "hers"}))
	private := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: x.private().ID, Title: "private"}))
	x.sync()
	if _, err := x.ali.MoveJob(t.Context(), own.ID, "", core.JobDropped, ""); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("drop what sara made: want ErrNotAllowed, got %v", err)
	}
	// A Kandoo that does not keep to the rules.
	me := x.ali.Identity().ID()
	wishes := []map[string]any{
		{"id": "a1", "job": own.ID, "kind": "drop", "who": me},
		{"id": "a2", "job": own.ID, "kind": "edit", "who": me, "body": map[string]any{"Title": "his"}},
		{"id": "a3", "job": private.ID, "kind": "note", "who": me, "body": map[string]any{"Text": "hi"}},
		{"id": "a4", "job": own.ID, "kind": "note", "who": "somebody", "body": map[string]any{"Text": "hi"}},
		{"id": "a5", "job": "a5", "kind": "new", "who": me, "body": map[string]any{"RoleID": private.RoleID, "Title": "t"}},
		{"id": "a6", "job": own.ID, "kind": "start", "who": me},
	}
	news, err := x.ali.ShareNews(t.Context(), x.sara.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(wishes)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &news[0].Wishes); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.ReceiveShares(t.Context(), me, news); err != nil {
		t.Fatal(err)
	}
	all, err := x.sara.Jobs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || slices.ContainsFunc(all, func(j core.Job) bool { return j.State != core.JobReady || len(j.Wishes) > 0 || len(j.Log) != 1 }) {
		t.Errorf("want nothing changed, got %+v", all)
	}
}

func TestBoards_CarryTheCardsOfOneColleagueToAnother(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	y := shared{ali: x.ali, sara: open(t, t.TempDir()), aliRole: x.aliRole, ws: x.ws, t: t}
	y.open("5b")
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: x.saraRole().ID, Title: "from sara"}))
	x.sync()
	y.sync()
	got := wantState(t, y.sara, j.ID, core.JobReady)
	if got.PeerID != x.sara.Identity().ID() || got.Owner != "peer" || got.Direct {
		t.Errorf("want sara's card, seen through ali, got %+v", got)
	}
	if _, err := y.sara.NoteJob(t.Context(), j.ID, "", "hi"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("a note to somebody unknown: want ErrNotAllowed, got %v", err)
	}
	x.sync()
	if all, err := x.sara.Jobs(t.Context()); err != nil || len(all) != 1 {
		t.Errorf("want only her own card back at sara, got %d, %v", len(all), err)
	}
}

// tampered is a card of sara's as another program would send it.
func (x shared) tampered(j core.Job, change map[string]any) error {
	x.t.Helper()
	boards, err := x.sara.Boards(x.t.Context(), x.ali.DeviceID())
	if err != nil {
		x.t.Fatal(err)
	}
	card := map[string]any{}
	if err := json.Unmarshal(boards[0].Jobs[j.ID], &card); err != nil {
		x.t.Fatal(err)
	}
	for k, v := range change {
		card[k] = v
	}
	raw, err := json.Marshal(card)
	if err != nil {
		x.t.Fatal(err)
	}
	return x.ali.ReceiveBoard(x.t.Context(), x.sara.Identity().ID(), boards[0].ShareID, []json.RawMessage{raw}, nil)
}

func TestReceiveBoard_RefusesWhatNoKandooWrites(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: x.saraRole().ID, Title: "Cart"}))
	const markup = `"><button data-a="joballow|1|1">`
	line := func(key string) map[string]any {
		l := map[string]any{"id": "0a", "at": 1, "who": x.sara.Identity().ID(), "kind": "note", "state": "ready", "text": "hi"}
		l[key] = markup
		return map[string]any{"log": []any{l}}
	}
	for name, change := range map[string]map[string]any{
		"state": {"state": markup}, "no state": {"state": ""}, "role": {"role": markup}, "asking role": {"from": markup}, "message": {"message": markup},
		"person": {"by": "constructor"}, "owner": {"owner": markup}, "awaited task": {"waits": []any{map[string]any{"Job": markup}}}, "awaited message": {"waits": []any{map[string]any{"Message": markup}}},
		"id of a line": line("id"), "state of a line": line("state"), "writer of a line": line("who"),
	} {
		if err := x.tampered(j, change); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	nobody(t, x.ali, j.ID)
}

func TestReceiveBoard_LeavesOutLinesOfAKindItDoesNotKnow(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: x.saraRole().ID, Title: "Cart"}))
	line := func(id, kind string) map[string]any {
		return map[string]any{"id": id, "at": 1, "who": core.ByKandoo, "kind": kind, "state": "ready"}
	}
	if err := x.tampered(j, map[string]any{"log": []any{line("0a", "made"), line("0b", "<b>new</b>")}}); err != nil {
		t.Fatal(err)
	}
	got, err := x.ali.Job(t.Context(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Log) != 1 || got.Log[0].ID != "0a" {
		t.Errorf("want only the line of a known kind, got %+v", got.Log)
	}
}

func TestBoards_KeepEveryCardSmallEnoughToTravel(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r, long := x.saraRole(), strings.Repeat("x", 3<<20)
	edited := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "edited", Body: long}))
	short := "short"
	done(t)(x.sara.EditJob(t.Context(), edited.ID, "", core.JobEdit{Body: &short}))
	talked := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "talked about"}))
	for range 2 {
		done(t)(x.sara.NoteJob(t.Context(), talked.ID, "", long))
	}
	huge := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "huge", Body: long + long}))
	x.sync()
	if raw, err := json.Marshal(wantState(t, x.ali, edited.ID, core.JobReady)); err != nil || len(raw) > 10_000 {
		t.Errorf("want no old text of an edit on the card, got %d bytes, %v", len(raw), err)
	}
	if got := wantState(t, x.ali, talked.ID, core.JobReady); len(got.Log) != 3 || got.Log[1].Text != "" {
		t.Errorf("want the lines of a card that is too large without their text, got %d lines", len(got.Log))
	}
	nobody(t, x.ali, huge.ID)
	if _, err := x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "huge", Body: long + long}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a task that is too large to travel: want ErrInvalid, got %v", err)
	}
}

func TestRemoveRole_LeavesATaskTheUserHasNotAllowedInTheInbox(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "obey"}))
	x.sync()
	other, err := x.sara.AddRole(t.Context(), core.NewRole{ProjectID: r.ProjectID, Name: "Other", Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	if err := x.sara.RemoveRole(t.Context(), r.ID); err != nil {
		t.Fatal(err)
	}
	if got := wantState(t, x.sara, j.ID, core.JobInbox); got.RoleID != "" {
		t.Errorf("want it with nobody, got %q", got.RoleID)
	}
	openSession(t, x.sara, "s", other)
	if _, err := x.sara.StartJob(t.Context(), j.ID, other.ID, "s"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("start before the yes: want ErrNotAllowed, got %v", err)
	}
	if _, err := x.sara.MoveJob(t.Context(), j.ID, "", core.JobReady, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := x.sara.StartJob(t.Context(), j.ID, other.ID, "s"); err != nil {
		t.Errorf("start after the yes: %v", err)
	}
}

func TestReceiveShares_RefusesWishesOnceTheBoardIsHidden(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	// Ali has not heard yet that sara turned it off.
	if err := x.sara.SetBoard(t.Context(), shareID, false); err != nil {
		t.Fatal(err)
	}
	done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "late"}))
	x.tell(x.ali, x.sara)
	if all, err := x.sara.Jobs(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("want nothing on a board that is hidden, got %+v, %v", all, err)
	}
}

func TestMoveJob_BringsTheReasonOfACancelAsANoteThatNeedsAYes(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a"}))
	x.sync()
	if _, err := x.ali.MoveJob(t.Context(), j.ID, "", core.JobDropped, "we sell nothing any more"); err != nil {
		t.Fatal(err)
	}
	x.sync()
	got := wantState(t, x.sara, j.ID, core.JobDropped)
	if len(got.Wishes) != 1 || got.Wishes[0].Kind != core.WishNote || got.Wishes[0].Text != "we sell nothing any more" {
		t.Errorf("want the reason to wait for sara, got %+v", got.Wishes)
	}
	for _, l := range got.Log {
		if l.Text != "" {
			t.Errorf("want nothing for her agent to read yet, got %q", l.Text)
		}
	}
}

func TestMoveJob_LeavesNoEditWaitingOnATaskThatIsOver(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	_, r := x.channel()
	title := "b"
	edited := func() string {
		t.Helper()
		id := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a"})).ID
		x.sync()
		done(t)(x.ali.EditJob(t.Context(), id, "", core.JobEdit{Title: &title}))
		x.sync()
		if at := wantState(t, x.sara, id, core.JobInbox); len(at.Wishes) != 1 {
			t.Fatalf("want the edit to wait for sara, got %+v", at.Wishes)
		}
		return id
	}
	taken := edited()
	done(t)(x.ali.MoveJob(t.Context(), taken, "", core.JobDropped, ""))
	x.sync()
	for _, c := range []*core.Core{x.sara, x.ali} {
		if at := wantState(t, c, taken, core.JobDropped); len(at.Wishes) != 0 {
			t.Errorf("want the edit gone with the task ali took back, got %+v", at.Wishes)
		}
	}
	refused := edited()
	done(t)(x.sara.MoveJob(t.Context(), refused, "", core.JobDropped, ""))
	if at := wantState(t, x.sara, refused, core.JobDropped); len(at.Wishes) != 0 {
		t.Errorf("want nothing left for sara to answer, got %+v", at.Wishes)
	}
	x.sync()
	if w := wantState(t, x.ali, refused, core.JobDropped).Wishes; len(w) != 1 || w[0].Status != core.WishRefused || w[0].Reason != core.RefusedLate {
		t.Errorf("want ali to hear that the edit came too late, got %+v", w)
	}
}

func TestEditJob_RefusesToTakeAllConditionsFromWorkThatIsChecked(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	ch, r := x.channel()
	x.free(x.ali, ch.ID, x.aliRole.ID)
	if _, err := x.ali.Send(t.Context(), core.NewMessage{ChannelID: ch.ID, FromRole: x.aliRole.ID, Kind: core.Task, Title: "Cart", Checks: []string{"it adds up"}}); err != nil {
		t.Fatal(err)
	}
	x.sync()
	all, err := x.sara.Jobs(t.Context())
	if err != nil || len(all) != 1 || all[0].RoleID != r.ID {
		t.Fatalf("want one task at sara, got %+v, %v", all, err)
	}
	if _, err := x.ali.EditJob(t.Context(), all[0].ID, "", core.JobEdit{Checks: &[]string{" "}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("want ErrInvalid before it is sent, got %v", err)
	}
	if _, err := x.ali.EditJob(t.Context(), all[0].ID, "", core.JobEdit{Checks: &[]string{"it is fast"}}); err != nil {
		t.Errorf("other conditions: %v", err)
	}
}

func TestProject_ThatLeavesAShareTakesTheCardsOfOthersAway(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(*core.Core, string) error{
		"removed": func(c *core.Core, id string) error { return c.RemoveProject(t.Context(), id) },
		"moved":   func(c *core.Core, id string) error { return c.MoveProjects(t.Context(), []string{id}, "", true) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			leavesShare(t, leave)
		})
	}
}

func leavesShare(t *testing.T, leave func(*core.Core, string) error) {
	t.Helper()
	x := newShared(t)
	r := x.saraRole()
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "hers"}))
	x.sync()
	mine := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: addRole(t, x.ali, "Other").ID, Title: "mine", After: []string{j.ID}}))
	asked := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "not sent yet"}))
	if err := leave(x.ali, r.ProjectID); err != nil {
		t.Fatal(err)
	}
	nobody(t, x.ali, j.ID)
	nobody(t, x.ali, asked.ID)
	if got := wantState(t, x.ali, mine.ID, core.JobWaiting); got.Reason != core.ReasonLost {
		t.Errorf("what waited for it: reason = %q, want %q", got.Reason, core.ReasonLost)
	}
	x.sync()
	nobody(t, x.ali, j.ID)
}

func TestSeeJob_KeepsWhatAColleagueDroppedUntilTheUserHasSeenIt(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	ask := func(title string) core.Job {
		t.Helper()
		j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: title}))
		x.sync()
		return j
	}
	ended := func(j core.Job, state core.JobState, want string) core.Job {
		t.Helper()
		x.sync()
		got := wantState(t, x.ali, j.ID, state)
		if got.Ended != want {
			t.Errorf("%s: ended = %q, want %q", j.Title, got.Ended, want)
		}
		return got
	}
	no, begun, own := ask("no"), ask("begun"), ask("own")
	done(t)(x.sara.MoveJob(t.Context(), no.ID, "", core.JobDropped, "no time"))
	if got := ended(no, core.JobDropped, core.EndRefused); got.Reason != "no time" {
		t.Errorf("reason = %q, want no time", got.Reason)
	}
	done(t)(x.sara.MoveJob(t.Context(), begun.ID, "", core.JobReady, ""))
	ended(begun, core.JobReady, "")
	done(t)(x.sara.MoveJob(t.Context(), begun.ID, "", core.JobDropped, ""))
	ended(begun, core.JobDropped, core.EndDropped)
	done(t)(x.ali.MoveJob(t.Context(), own.ID, "", core.JobDropped, ""))
	ended(own, core.JobDropped, "")

	if err := x.ali.SeeJob(t.Context(), no.ID); err != nil {
		t.Fatal(err)
	}
	ended(no, core.JobDropped, "")
	// Another round with the same task is news again.
	done(t)(x.sara.MoveJob(t.Context(), no.ID, "", core.JobReady, ""))
	ended(no, core.JobReady, "")
	done(t)(x.sara.MoveJob(t.Context(), no.ID, "", core.JobDropped, ""))
	ended(no, core.JobDropped, core.EndDropped)
	// A board that comes back brings no old news.
	for _, on := range []bool{false, true} {
		if err := x.sara.SetBoard(t.Context(), shareID, on); err != nil {
			t.Fatal(err)
		}
		x.sync()
	}
	ended(begun, core.JobDropped, "")
}
