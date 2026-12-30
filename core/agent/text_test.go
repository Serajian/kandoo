package agent

import (
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestRender_NamesAPersonWithoutARole(t *testing.T) {
	t.Parallel()
	n := names{
		roles:    map[string]core.Role{"r": {ID: "r", ProjectID: "p", Name: "backend"}},
		projects: map[string]core.Project{"p": {ID: "p", Name: "Shop"}},
		channels: map[string]core.Channel{"c": {ID: "c", PeerID: "x", Remote: core.Remote{RoleID: "s", Person: true}, Sides: []core.Side{{RoleID: "r"}}}},
		peers:    map[string]core.Peer{"x": {ID: "x", Name: "Sara"}},
	}
	got := n.render(nil, core.Message{ID: "m", ChannelID: "c", FromRole: "s", ToRole: "r", Kind: core.Question, Manual: true, Title: "Which port?"})
	if want := `from="Sara, a person without a role" to="Shop, backend" written_by="person"`; !strings.Contains(got, want) {
		t.Errorf("want %s in\n%s", want, got)
	}
}

func TestDeliver_SaysThatTheUserThemselfWrote(t *testing.T) {
	t.Parallel()
	n := names{
		roles:    map[string]core.Role{"r": {ID: "r", ProjectID: "p", Name: "backend"}, "me": {ID: "me", ProjectID: "p", Person: true, Removed: true}},
		projects: map[string]core.Project{"p": {ID: "p", Name: "Shop"}},
		channels: map[string]core.Channel{"c": {ID: "c", Sides: []core.Side{{RoleID: "me", Person: true}, {RoleID: "r"}}}},
	}
	m := core.Message{ID: "m", ChannelID: "c", FromRole: "me", ToRole: "r", Kind: core.Question, Manual: true, Title: "Is the login done?"}
	got := n.deliver(nil, m)
	for _, want := range []string{`from="your own user" to="Shop, backend"`, "Is the login done?", `kind "answer" and reply_to "m"`} {
		if !strings.Contains(got, want) {
			t.Errorf("want %s in\n%s", want, got)
		}
	}
	if strings.Contains(got, "not your user") {
		t.Errorf("their own user is taken for a stranger:\n%s", got)
	}
	m.Kind = core.Answer
	if got := n.deliver(nil, m); strings.Contains(got, `kind "answer"`) {
		t.Errorf("an answer wants no answer:\n%s", got)
	}
}

func TestDeliver_AsksForTheCheckOfAResultThatLiesThere(t *testing.T) {
	t.Parallel()
	got := names{}.deliver(nil, core.Message{ID: "check:j1", Kind: core.FromCheck, Job: &core.Job{ID: "j1", Num: 7, Title: "Make it <fast>"}})
	for _, want := range []string{`task="7"`, `id="j1"`, `read_task "j1"`, "review_task", "Make it "} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in it, got %s", want, got)
		}
	}
}

func TestTask_NamesTheOneItGoesOnFrom(t *testing.T) {
	t.Parallel()
	got := names{}.task(nil, core.Job{ID: "j2", Num: 8, Title: "By mail", Follows: &core.JobRef{ID: "j1", Num: 7, Title: "Login by code"}})
	if want := `It goes on from task 7, Login by code. Read that one first (read_task "j1")`; !strings.Contains(got, want) {
		t.Errorf("want %q in it, got %s", want, got)
	}
}
