package core_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

func start(t *testing.T, at, with *core.Core, name, from string) {
	t.Helper()
	if err := at.StartTopic(t.Context(), core.NewChatTopic{PeerID: with.Identity().ID(), Name: name, From: from}); err != nil {
		t.Fatal(err)
	}
}

// outline is the topics of a chat in one line: name(first..last), and + for the open one.
func outline(t *testing.T, at, with *core.Core) string {
	t.Helper()
	ts, err := at.Topics(t.Context(), with.Identity().ID())
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]string{}
	for _, m := range talk(t, at, with) {
		body[m.ID] = m.Body
	}
	var out []string
	for _, x := range ts {
		s := x.Name + "(" + body[x.First] + ".." + body[x.Last] + ")"
		if x.Open {
			s += "+"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (x two) same(t *testing.T, want string) {
	t.Helper()
	x.carry(t, x.sara, x.ali)
	x.carry(t, x.ali, x.sara)
	if got := outline(t, x.sara, x.ali); got != want {
		t.Errorf("sara: want %q, got %q", want, got)
	}
	if got := outline(t, x.ali, x.sara); got != want {
		t.Errorf("ali: want %q, got %q", want, got)
	}
}

// lines writes from both sides in turn, each a moment after the one before.
func (x two) lines(t *testing.T, bodies ...string) (ids []string) {
	t.Helper()
	for i, b := range bodies {
		from, to := x.sara, x.ali
		if i%2 == 1 {
			from, to = x.ali, x.sara
		}
		ids = append(ids, say(t, from, to, core.NewChat{Body: b}).ID)
		x.carry(t, from, to)
		time.Sleep(2 * time.Millisecond)
	}
	return ids
}

func topicID(t *testing.T, at, with *core.Core, name string) string {
	t.Helper()
	ts, err := at.Topics(t.Context(), with.Identity().ID())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range ts {
		if x.Name == name {
			return x.ID
		}
	}
	t.Fatalf("no topic %q in %+v", name, ts)
	return ""
}

func TestTopics_AreTheSameForBothFromStartToEnd(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	x.lines(t, "a", "b")
	start(t, x.sara, x.ali, "one", "")
	x.same(t, "one(..)+")
	x.lines(t, "c", "d")
	x.same(t, "one(c..d)+")
	start(t, x.ali, x.sara, "two", "") // ends the one before
	x.lines(t, "e", "f")
	x.same(t, "one(c..d) two(e..f)+")
	if err := x.sara.EndTopic(t.Context(), topicID(t, x.sara, x.ali, "two"), ""); err != nil {
		t.Fatal(err)
	}
	x.lines(t, "g")
	x.same(t, "one(c..d) two(e..f)")
	if err := x.ali.DropTopic(t.Context(), topicID(t, x.ali, x.sara, "one")); err != nil {
		t.Fatal(err)
	}
	x.same(t, "two(e..f)")
}

func TestStartTopic_FromAnOldMessageStopsWhereTheNextTopicStarts(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	ids := x.lines(t, "a", "b", "c", "d", "e")
	start(t, x.sara, x.ali, "late", ids[3])
	start(t, x.sara, x.ali, "early", ids[0])
	x.same(t, "early(a..c) late(d..e)+")
	if err := x.ali.EndTopic(t.Context(), topicID(t, x.ali, x.sara, "early"), ids[1]); err != nil {
		t.Fatal(err)
	}
	x.same(t, "early(a..b) late(d..e)+")
	if err := x.ali.EndTopic(t.Context(), topicID(t, x.ali, x.sara, "late"), ids[0]); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("an end outside the topic: want ErrNotFound, got %v", err)
	}
}

func TestEndTopic_LetsTheEarlierEndWinWhenBothEndIt(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	ids := x.lines(t, "a", "b", "c")
	start(t, x.sara, x.ali, "one", ids[0])
	x.same(t, "one(a..c)+")
	id := topicID(t, x.sara, x.ali, "one")
	if err := x.sara.EndTopic(t.Context(), id, ids[2]); err != nil {
		t.Fatal(err)
	}
	if err := x.ali.EndTopic(t.Context(), id, ids[1]); err != nil {
		t.Fatal(err)
	}
	x.same(t, "one(a..b)")
}

func TestEndTopic_TakesATopicAwayThatHasNoMessage(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	x.lines(t, "a")
	start(t, x.sara, x.ali, "one", "")
	x.same(t, "one(..)+")
	if err := x.ali.EndTopic(t.Context(), topicID(t, x.ali, x.sara, "one"), ""); err != nil {
		t.Fatal(err)
	}
	x.lines(t, "b")
	x.same(t, "")
}

func TestStartTopic_RefusesWhatIsNoTopic(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	x.lines(t, "a")
	peer := x.ali.Identity().ID()
	for name, c := range map[string]struct {
		n    core.NewChatTopic
		want error
	}{
		"no name":         {core.NewChatTopic{PeerID: peer, Name: " "}, core.ErrInvalid},
		"a long name":     {core.NewChatTopic{PeerID: peer, Name: strings.Repeat("ن", 101)}, core.ErrInvalid},
		"no such message": {core.NewChatTopic{PeerID: peer, Name: "x", From: "m"}, core.ErrNotFound},
		"no such channel": {core.NewChatTopic{PeerID: peer, Name: "x", ChannelID: "c"}, core.ErrNotFound},
		"a stranger":      {core.NewChatTopic{PeerID: "p", Name: "x"}, core.ErrClosed},
	} {
		if err := x.sara.StartTopic(t.Context(), c.n); !errors.Is(err, c.want) {
			t.Errorf("%s: want %v, got %v", name, c.want, err)
		}
	}
	if got := outline(t, x.sara, x.ali); got != "" {
		t.Errorf("want no topic, got %q", got)
	}
}

func TestTopics_WaitForAPeerWhoseKandooOnlyKnowsTheChat(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	if err := x.sara.SawDevice(t.Context(), x.ali.DeviceID(), "old", core.ProtocolChat, ""); err != nil {
		t.Fatal(err)
	}
	start(t, x.sara, x.ali, "one", "")
	x.lines(t, "a")
	if got := outline(t, x.ali, x.sara); got != "" || len(talk(t, x.ali, x.sara)) != 1 {
		t.Errorf("want the message without the topic, got %q", got)
	}
	if r := room(t, x.sara); r.Topics || r.Old {
		t.Errorf("want the user to see that only topics wait, got %+v", r)
	}
	if err := x.sara.SawDevice(t.Context(), x.ali.DeviceID(), "new", core.ProtocolTopics, ""); err != nil {
		t.Fatal(err)
	}
	x.same(t, "one(a..a)+")
}

func TestWipeChats_ForgetsTopicsWithTheirMessagesOnlyHere(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	ids := x.lines(t, "a", "b")
	start(t, x.sara, x.ali, "old", ids[0])
	x.same(t, "old(a..b)+")
	cut := time.Now()
	time.Sleep(2 * time.Millisecond)
	start(t, x.sara, x.ali, "new", "")
	x.lines(t, "c")
	x.same(t, "old(a..b) new(c..c)+")
	if _, err := x.sara.WipeChats(t.Context(), core.ChatWipe{Before: cut}); err != nil {
		t.Fatal(err)
	}
	if got := outline(t, x.sara, x.ali); got != "new(c..c)+" {
		t.Errorf("want only the new topic, got %q", got)
	}
	if got := outline(t, x.ali, x.sara); got != "old(a..b) new(c..c)+" {
		t.Errorf("the peer: want both topics, got %q", got)
	}
}

func TestHandOverTopic_GivesItsMessagesAndItsName(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	ids := x.lines(t, "a", "b", "c", "d")
	start(t, x.sara, x.ali, "one", ids[1])
	id := topicID(t, x.sara, x.ali, "one")
	if err := x.sara.EndTopic(t.Context(), id, ids[2]); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.HandOverTopic(t.Context(), x.saraRole.ID, "", id); err != nil {
		t.Fatal(err)
	}
	if h := x.claimed(t); h.Topic != "one" || len(h.Lines) != 2 || h.Lines[0].Body != "b" || h.Lines[1].Body != "c" {
		t.Errorf("want b and c of the topic one, got %+v", h)
	}
}

func TestHandOverAll_GivesOnlyWhatIsNewToTheSameRole(t *testing.T) {
	t.Parallel()
	x := chatting(t)
	peer := x.ali.Identity().ID()
	x.lines(t, "a", "b")
	if err := x.sara.HandOverAll(t.Context(), x.saraRole.ID, "", peer, false); err != nil {
		t.Fatal(err)
	}
	if h := x.claimed(t); len(h.Lines) != 2 {
		t.Fatalf("want both, got %+v", h)
	}
	if err := x.sara.HandOverAll(t.Context(), x.saraRole.ID, "", peer, true); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("nothing new: want ErrInvalid, got %v", err)
	}
	for _, body := range []string{"c", "d"} { // the second time goes on from the first
		x.lines(t, body)
		if err := x.sara.HandOverAll(t.Context(), x.saraRole.ID, "", peer, true); err != nil {
			t.Fatal(err)
		}
		if h := x.claimed(t); len(h.Lines) != 1 || h.Lines[0].Body != body {
			t.Errorf("want only %s, got %+v", body, h)
		}
	}
}

// claimed is what the agent of Sara gets next.
func (x two) claimed(t *testing.T) core.Handover {
	t.Helper()
	if err := x.sara.StartSession(t.Context(), core.Session{ID: "s", RoleID: x.saraRole.ID, Agent: core.Claude}); err != nil {
		t.Fatal(err)
	}
	m, err := x.sara.Claim(t.Context(), "s")
	if err != nil {
		t.Fatal(err)
	}
	return *m.Chat
}
