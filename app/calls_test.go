package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// person is the other one as this desk knows them.
func (d *desk) person() string { return d.state().Peers[0].ID }

func (d *desk) lastCall() core.Chat {
	all := must[ChatTalk](d, "chat.list", obj{"ID": d.person()}).Messages
	if len(all) == 0 {
		return core.Chat{}
	}
	return all[len(all)-1]
}

func (d *desk) ring(video bool) string {
	d.t.Helper()
	return must[byID](d, "call.start", obj{"PeerID": d.person(), "Video": video}).ID
}

// callers is two people with a channel who are both there.
func callers(t *testing.T) (ali, sara *desk) {
	t.Helper()
	ali, sara = newDesk(t), newDesk(t)
	ws := must[core.Workspace](ali, "workspace.add", obj{"Name": "Work"})
	project := ali.project("Shop", ws.ID)
	role := func(d *desk, name string) core.Role {
		return must[[]core.Role](d, "roles.add", obj{"ProjectID": project, "Folders": []obj{{"Path": t.TempDir(), "Agents": []string{"claude"}, "Name": name}}})[0]
	}
	backend := role(ali, "backend")
	must[any](sara, "invite.accept", obj{"Link": must[struct{ Link string }](ali, "share.new", obj{"WorkspaceID": ws.ID, "Here": true}).Link})
	must[any](sara, "ask.new", obj{"RoleID": role(sara, "frontend").ID, "RemoteID": backend.ID})
	eventually(t, "the request", func() bool { s := ali.state().Shares; return len(s) == 1 && len(s[0].Asks) == 1 })
	side := must[struct{ Side core.Side }](ali, "channel.defaults", obj{"ID": backend.ID}).Side
	must[any](ali, "ask.accept", obj{"ID": ali.state().Shares[0].Asks[0].ID, "Side": side})
	for _, d := range []*desk{ali, sara} {
		eventually(t, "a line between them", func() bool {
			s := d.state()
			return len(s.Chats) == 1 && s.Chats[0].Open && s.Chats[0].Calls && len(d.app.hub.Lines(d.person())) == 1
		})
	}
	return ali, sara
}

func (d *desk) rung() bool {
	d.shell.mu.Lock()
	defer d.shell.mu.Unlock()
	return d.shell.rings
}

func TestCall_RingsCarriesThePacketsAndStaysInBothChats(t *testing.T) {
	ali, sara := callers(t)
	id := sara.ring(true)
	eventually(t, "it rings", func() bool { c := ali.state().Call; return c.rings() && c.ID == id && c.Video && ali.rung() })
	eventually(t, "a note outside of the window", func() bool { return ali.shell.noted("call:" + id) })
	eventually(t, "the caller hears that it rings", func() bool { return sara.state().Call.Reached })
	if _, err := call[any](sara, "call.start", obj{"PeerID": sara.person()}); codeOf(err) != "in_call" {
		t.Errorf("second call: want in_call, got %v", err)
	}
	if _, err := call[any](sara, "call.answer", obj{"ID": id}); err == nil {
		t.Error("want no answer from the one who calls")
	}
	must[any](ali, "call.answer", obj{"ID": id})
	if ali.rung() {
		t.Error("want silence after the answer")
	}
	eventually(t, "both have a way", func() bool { return sara.state().Call.Bridge != "" && ali.state().Call.Bridge != "" })

	page := map[*desk]net.Conn{}
	for _, d := range []*desk{ali, sara} {
		// A browser sends from every address of the Mac, also to this one.
		c, err := (&net.Dialer{LocalAddr: &net.UDPAddr{IP: anyAddress(t)}}).Dial("udp4", d.state().Call.Bridge)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		page[d] = c
	}
	eventually(t, "a packet from page to page", func() bool {
		page[ali].Write([]byte("here is ali"))
		page[sara].Write([]byte("salam"))
		page[ali].SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		b := make([]byte, 100)
		n, err := page[ali].Read(b)
		return err == nil && string(b[:n]) == "salam"
	})
	must[any](sara, "call.say", obj{"ID": id, "Text": "offer"})
	eventually(t, "the word of the other page", func() bool { s := ali.state().Call.Said; return len(s) == 1 && s[0] == "offer" })

	must[any](ali, "call.end", obj{"ID": id})
	eventually(t, "the end at the other one", func() bool { return sara.state().Call == nil })
	if got := sara.state().CallOver; got.ID != id || got.Why != whyEnded {
		t.Errorf("want the plain end of %s, got %+v", id, got)
	}
	for d, mine := range map[*desk]bool{ali: false, sara: true} {
		eventually(t, "the call in the chat", func() bool { m := d.lastCall(); return m.Call == core.VideoCall && m.CallSecs > 0 && m.Mine == mine })
		if got := d.state().Chats[0].Unread; got != 0 {
			t.Errorf("want nothing unread after a call, got %d", got)
		}
	}
}

func TestCall_ThatNobodyTookIsMissedOnlyWhereTheUserDoesNotKnow(t *testing.T) {
	ali, sara := callers(t)
	rings := func(id string) {
		t.Helper()
		eventually(t, "it rings", func() bool { return ali.state().Call.rings() && ali.state().Call.ID == id })
	}
	for _, c := range []struct {
		name   string
		end    func(id string)
		why    string // at the one who called
		unread int
	}{
		{"declined", func(id string) { must[any](ali, "call.end", obj{"ID": id}) }, whyDeclined, 0},
		{"given up", func(id string) { must[any](sara, "call.end", obj{"ID": id}) }, whyEnded, 1},
		{"no answer in time", func(id string) { sara.app.finish(id, whyNobody, true) }, whyNobody, 2},
	} {
		id := sara.ring(false)
		rings(id)
		c.end(id)
		for _, d := range []*desk{ali, sara} {
			eventually(t, c.name+": over", func() bool { return d.state().Call == nil && !d.rung() })
		}
		eventually(t, c.name+": noted", func() bool { return ali.state().Chats[0].Unread == c.unread })
		if got := sara.state().CallOver; got.Why != c.why {
			t.Errorf("%s: want why %q, got %q", c.name, c.why, got.Why)
		}
		if m := ali.lastCall(); m.Call != core.VoiceCall || m.CallSecs != 0 {
			t.Errorf("%s: want a call without a length, got %+v", c.name, m)
		}
	}
}

func TestCall_AtTheSameTimeLeavesTheSameOneAtBothEnds(t *testing.T) {
	ali, sara := callers(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		call[any](ali, "call.start", obj{"PeerID": ali.app.core.Identity().ID()}) // not a colleague
		call[byID](ali, "call.start", obj{"PeerID": ali.person()})
	}()
	call[byID](sara, "call.start", obj{"PeerID": sara.person()})
	<-done
	eventually(t, "one rings at the other", func() bool {
		a, s := ali.state().Call, sara.state().Call
		return a != nil && s != nil && a.ID == s.ID && a.Mine != s.Mine
	})
}

func TestCall_EndsWhenOneOfThemQuits(t *testing.T) {
	ali, sara := callers(t)
	id := sara.ring(false)
	eventually(t, "it rings", func() bool { return ali.state().Call.rings() })
	must[any](ali, "call.answer", obj{"ID": id})
	eventually(t, "both have a way", func() bool { return sara.state().Call.Bridge != "" })
	if err := ali.Stop(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the end at the other one", func() bool { return sara.state().Call == nil })
	if m := sara.lastCall(); m.CallSecs == 0 {
		t.Errorf("want the length of the call, got %+v", m)
	}
}

func TestCall_TellsOnlyTheUserWhoseMicrophoneWentAway(t *testing.T) {
	ali, sara := callers(t)
	id := sara.ring(false)
	eventually(t, "it rings", func() bool { return ali.state().Call.rings() })
	must[any](ali, "call.answer", obj{"ID": id})
	for name, bad := range map[string]obj{"another call": {"ID": "x", "Why": micNone}, "another reason": {"ID": id, "Why": "x"}} {
		if _, err := call[any](ali, "call.unheard", bad); err == nil {
			t.Errorf("%s: want it refused", name)
		}
	}
	must[any](ali, "call.unheard", obj{"ID": id, "Why": micHidden})
	eventually(t, "a note", func() bool { return ali.shell.noted("unheard:" + id) })
	if sara.shell.noted("unheard:" + id) {
		t.Error("want nothing at the other end")
	}
	must[any](ali, "call.end", obj{"ID": id})
	eventually(t, "the note is taken back", func() bool {
		ali.shell.mu.Lock()
		defer ali.shell.mu.Unlock()
		return slices.Contains(ali.shell.withdrawn, "unheard:"+id)
	})
}

func TestCallReport_IsRefusedWhenItIsMoreThanNumbers(t *testing.T) {
	d := newDesk(t)
	must[any](d, "call.report", obj{"Camera": true, "Trouble": "Camera NotAllowedError", "MicGone": 1, "MicQuiet": 5, "Lines": []obj{{"In": true, "Kind": "video", "Codec": "video/H264", "Packets": 3}}})
	for name, bad := range map[string]obj{
		"a long trouble": {"Trouble": strings.Repeat("x", 61)},
		"a long codec":   {"Lines": []obj{{"Codec": strings.Repeat("x", 61)}}},
		"many lines":     {"Lines": make([]obj, 13)},
	} {
		if _, err := call[any](d, "call.report", bad); err == nil {
			t.Errorf("%s: want it refused", name)
		}
	}
}

func TestCall_FromAPhoneGoesThroughTheMacAndEndsWithItsPage(t *testing.T) {
	ali, sara := callers(t)
	h := openDoor(ali)
	h.letIn()
	ali.app.phones.mu.Lock()
	ali.app.phones.away = 50 * time.Millisecond
	ali.app.phones.mu.Unlock()

	id := ali.ring(false)
	if h.state().Call != nil {
		t.Error("want no word on the phone of a call that the Mac has")
	}
	must[any](ali, "call.end", obj{"ID": id})

	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	h.do("GET", "/events", "", func(r *http.Request) { *r = *r.WithContext(ctx) })
	if a := h.call("call.start", obj{"PeerID": ali.person()}); a.Code != "" {
		t.Fatalf("call from the phone: %+v", a)
	}
	c := h.state().Call
	if c == nil || c.Phone == "" || ali.state().Call.Phone != c.Phone {
		t.Fatalf("want the call at the phone, got %+v", c)
	}
	eventually(t, "it rings", func() bool { return sara.state().Call.rings() })
	must[any](sara, "call.answer", obj{"ID": c.ID})
	eventually(t, "both have a way", func() bool { return h.state().Call.Bridge != "" && sara.state().Call.Bridge != "" })
	var page [2]net.Conn
	for i, at := range []string{h.state().Call.Bridge, sara.state().Call.Bridge} {
		conn, err := net.Dial("udp4", at)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		page[i] = conn
	}
	eventually(t, "a packet from the phone to the page of sara", func() bool {
		page[0].Write([]byte("here is ali"))
		page[1].Write([]byte("salam"))
		page[1].SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		b := make([]byte, 100)
		n, err := page[1].Read(b)
		return err == nil && string(b[:n]) == "here is ali"
	})
	leave()
	eventually(t, "the end after the page is closed", func() bool { return ali.state().Call == nil && sara.state().Call == nil })
	if got := ali.lastCall(); got.CallSecs == 0 || !got.Mine {
		t.Errorf("want the call in the chat, got %+v", got)
	}
}

func TestCall_IsAnsweredOnAPhoneAndGoesOnThere(t *testing.T) {
	ali, sara := callers(t)
	h := openDoor(ali)
	h.letIn()
	id := sara.ring(true)
	eventually(t, "it rings on the phone and on the Mac", func() bool { return h.state().Call.rings() && ali.rung() })
	if a := h.call("call.answer", obj{"ID": id}); a.Code != "" {
		t.Fatalf("answer on the phone: %+v", a)
	}
	c := h.state().Call
	if c == nil || c.Bridge == "" || c.Phone == "" || ali.state().Call.Phone != c.Phone {
		t.Fatalf("want the call at the phone, got %+v", c)
	}
	if ali.rung() {
		t.Error("the Mac still rings after the answer on the phone")
	}
	if err := ali.app.answerCall(t.Context(), callAnswer{ID: id}); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("want no second answer, got %v", err)
	}
	if a := h.call("call.end", obj{"ID": id}); a.Code != "" {
		t.Fatalf("hang up on the phone: %+v", a)
	}
	eventually(t, "the end on both sides", func() bool { return ali.state().Call == nil && sara.state().Call == nil })
}

func TestCall_LeavesThePhoneOnceTheMacAnswers(t *testing.T) {
	ali, sara := callers(t)
	h := openDoor(ali)
	h.letIn()
	id := sara.ring(false)
	eventually(t, "it rings on the phone", func() bool { return h.state().Call.rings() })
	must[any](ali, "call.answer", obj{"ID": id})
	if c := h.state().Call; c != nil {
		t.Errorf("want no word on the phone of a call that the Mac has, got %+v", c)
	}
}

// anyAddress is one of this computer that is not the loopback, if it has any.
func anyAddress(t *testing.T) net.IP {
	t.Helper()
	all, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
			return n.IP
		}
	}
	return net.IPv4(127, 0, 0, 1)
}
