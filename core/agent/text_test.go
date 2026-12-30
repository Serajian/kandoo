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
