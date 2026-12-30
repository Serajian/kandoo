package core_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// newLined is a share in which sara has no role, between two Kandoos that know
// what a line is.
func newLined(t *testing.T) shared {
	t.Helper()
	x := newShared(t)
	for _, end := range [][2]*core.Core{{x.ali, x.sara}, {x.sara, x.ali}} {
		if err := end[0].SawDevice(t.Context(), end[1].DeviceID(), "mac", core.ProtocolLines, ""); err != nil {
			t.Fatal(err)
		}
	}
	return x
}

func (x shared) write(n core.NewMessage) core.Message {
	x.t.Helper()
	n.Title = "Which port?"
	m, err := x.sara.WriteTo(x.t.Context(), x.aliRole.ID, n)
	if err != nil {
		x.t.Fatal(err)
	}
	return m
}

func (x shared) reply(n core.NewMessage) core.Message {
	x.t.Helper()
	n.FromRole, n.Title, n.ChannelID = x.aliRole.ID, "8080", openChannels(x.t, x.ali)[0].ID
	m, err := x.ali.Send(x.t.Context(), n)
	if err != nil {
		x.t.Fatal(err)
	}
	return m
}

func TestWriteTo_BringsAQuestionOfAPersonWithoutARoleAndTheAnswerBack(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	q := x.write(core.NewMessage{Kind: core.Question})
	x.sync()
	if got := get(t, x.ali, q.ID); got.Status != core.Waiting || !got.Manual || got.ToRole != x.aliRole.ID {
		t.Fatalf("want it to wait for the owner of the role, got %+v", got)
	}
	if _, err := x.ali.Approve(t.Context(), q.ID); err != nil {
		t.Fatal(err)
	}
	openSession(t, x.ali, "s", x.aliRole)
	if got, err := x.ali.Claim(t.Context(), "s"); err != nil || got.ID != q.ID {
		t.Fatalf("the agent got %+v, %v", got, err)
	}
	a := x.reply(core.NewMessage{Kind: core.Answer, ReplyTo: q.ID})
	x.sync()
	if got := get(t, x.sara, a.ID); got.Status != core.Done || got.ThreadID != q.ID {
		t.Errorf("answer = %+v", got)
	}
	if got := get(t, x.sara, q.ID); got.Status != core.Done {
		t.Errorf("want the question settled, got %s", got.Status)
	}
	for name, c := range map[string]*core.Core{"ali": x.ali, "sara": x.sara} {
		events, err := c.Events(t.Context(), 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Topic == core.ChannelTopic && e.Code == "channel.opened" {
				t.Errorf("%s hears of a channel nobody made: %+v", name, e)
			}
		}
	}
}

func TestWriteTo_KeepsToOneLineForEachRole(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	first, second := x.write(core.NewMessage{Kind: core.Notice}), x.write(core.NewMessage{Kind: core.Notice})
	x.sync()
	if first.ChannelID != second.ChannelID || len(openChannels(t, x.ali)) != 1 || len(openChannels(t, x.sara)) != 1 {
		t.Errorf("want one line, got %s and %s", first.ChannelID, second.ChannelID)
	}
}

func TestWriteTo_BringsTheResultOfATaskBack(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	m := x.write(core.NewMessage{Kind: core.Task})
	x.sync()
	if _, err := x.ali.Approve(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	all, err := x.ali.Jobs(t.Context())
	if err != nil || len(all) != 1 || all[0].AskedBy != x.sara.Identity().ID() {
		t.Fatalf("board = %+v, %v", all, err)
	}
	openSession(t, x.ali, "s", x.aliRole)
	if _, err := x.ali.StartJob(t.Context(), all[0].ID, x.aliRole.ID, "s"); err != nil {
		t.Fatal(err)
	}
	if _, err := x.ali.FinishJob(t.Context(), all[0].ID, x.aliRole.ID, "s", "it runs"); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if got := get(t, x.sara, m.ID); got.Status != core.Done {
		t.Errorf("want the task done, got %s", got.Status)
	}
	mine, err := x.sara.Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var results int
	for _, got := range mine {
		if got.Kind == core.Result && got.ReplyTo == m.ID && got.Status == core.Done {
			results++
		}
	}
	if results != 1 {
		t.Errorf("want one result, got %+v", mine)
	}
}

func TestSend_AsksAPersonButGivesThemNoTask(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	x.write(core.NewMessage{Kind: core.Notice})
	x.sync()
	ch := openChannels(t, x.ali)[0].ID
	_, err := x.ali.Send(t.Context(), core.NewMessage{ChannelID: ch, FromRole: x.aliRole.ID, Kind: core.Task, Title: "do it", Checks: []string{"done"}})
	if !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("a task for a person: %v", err)
	}
	q := x.reply(core.NewMessage{Kind: core.Question})
	x.sync()
	if got := get(t, x.sara, q.ID); got.Status != core.Delivered {
		t.Fatalf("want the question open until she answers, got %s", got.Status)
	}
	if _, err := x.sara.Send(t.Context(), core.NewMessage{ChannelID: ch, FromRole: get(t, x.sara, q.ID).ToRole, Kind: core.Answer, ReplyTo: q.ID, Title: "yes", Manual: true}); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if got := get(t, x.ali, q.ID); got.Status != core.Done {
		t.Errorf("after her answer: %s", got.Status)
	}
}

func TestWriteTo_WaitsForAPeerWhoseKandooDoesNotKnowIt(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	m := x.write(core.NewMessage{Kind: core.Question})
	x.sync()
	if got := get(t, x.sara, m.ID); got.Status != core.Sent {
		t.Fatalf("an old Kandoo answered: %+v", got)
	}
	if err := x.sara.SawDevice(t.Context(), x.ali.DeviceID(), "mac", core.ProtocolLines, ""); err != nil {
		t.Fatal(err)
	}
	x.sync()
	if got := get(t, x.ali, m.ID); got.Status != core.Waiting {
		t.Errorf("after the update: %+v", got)
	}
}

func TestWriteTo_RefusesARoleNobodyShares(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	if _, err := x.sara.WriteTo(t.Context(), "nobody", core.NewMessage{Kind: core.Notice, Title: "hi"}); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("want ErrNotAllowed, got %v", err)
	}
	if all, err := x.sara.Channels(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("a line was left: %+v, %v", all, err)
	}
}

func TestLine_EndsWhenTheProjectIsNotSharedAnyMore(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(shared) error{
		"the share ends":  func(x shared) error { return x.ali.EndShare(t.Context(), shareID) },
		"project removed": func(x shared) error { return x.ali.RemoveProject(t.Context(), x.aliRole.ProjectID) },
		"project moved": func(x shared) error {
			return x.ali.MoveProjects(t.Context(), []string{x.aliRole.ProjectID}, "", true)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			x := newLined(t)
			x.write(core.NewMessage{Kind: core.Notice})
			x.sync()
			if err := leave(x); err != nil {
				t.Fatal(err)
			}
			if got := openChannels(t, x.ali); len(got) != 0 {
				t.Errorf("still open at the role: %+v", got)
			}
			x.sync()
			if got := openChannels(t, x.sara); len(got) != 0 {
				t.Errorf("still open at the person: %+v", got)
			}
		})
	}
}

// lines are what sara tells about hers, changed on the way.
func TestReceiveShares_RefusesALineThatIsForged(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*core.ShareNews){
		"a bad id":     func(n *core.ShareNews) { n.Lines[0].ID = "../x" },
		"a bad sender": func(n *core.ShareNews) { n.Lines[0].From = "" },
		"no limit":     func(n *core.ShareNews) { n.Lines[0].FileCapMB = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			x := newLined(t)
			x.write(core.NewMessage{Kind: core.Notice})
			news, err := x.sara.ShareNews(t.Context(), x.ali.DeviceID())
			if err != nil {
				t.Fatal(err)
			}
			change(&news[0])
			if err := x.ali.ReceiveShares(t.Context(), x.sara.Identity().ID(), news); !errors.Is(err, core.ErrInvalid) {
				t.Errorf("want ErrInvalid, got %v", err)
			}
			if got := openChannels(t, x.ali); len(got) != 0 {
				t.Errorf("a line opened: %+v", got)
			}
		})
	}
}

func TestReceiveShares_OpensNoLineToARoleOutsideTheShare(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	p, err := x.ali.AddProject(t.Context(), "Private", "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := x.ali.AddRole(t.Context(), core.NewRole{ProjectID: p.ID, Name: "Private", Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	x.write(core.NewMessage{Kind: core.Notice})
	news, err := x.sara.ShareNews(t.Context(), x.ali.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	news[0].Lines[0].To = r.ID
	if err := x.ali.ReceiveShares(t.Context(), x.sara.Identity().ID(), news); err != nil {
		t.Fatal(err)
	}
	if got := openChannels(t, x.ali); len(got) != 0 {
		t.Errorf("a line opened: %+v", got)
	}
}

func TestLine_CarriesNoChatAndKeepsWhatCameForThePerson(t *testing.T) {
	t.Parallel()
	x := newLined(t)
	q := x.write(core.NewMessage{Kind: core.Question})
	x.sync()
	if _, err := x.ali.Approve(t.Context(), q.ID); err != nil {
		t.Fatal(err)
	}
	a := x.reply(core.NewMessage{Kind: core.Answer, ReplyTo: q.ID, Body: "8080"})
	x.sync()
	if _, err := x.sara.SendChat(t.Context(), core.NewChat{PeerID: x.ali.Identity().ID(), Body: "hello"}); err == nil {
		t.Error("a chat went over a line")
	}
	if err := x.sara.SetSetting(t.Context(), core.SettingAutoDelete, "1"); err != nil {
		t.Fatal(err)
	}
	x.sara.SetNow(func() time.Time { return time.Now().Add(30 * 24 * time.Hour) })
	if err := x.sara.WipeClosedThreads(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := get(t, x.sara, a.ID); got.Wiped {
		t.Error("the answer went before she could read it")
	}
}
