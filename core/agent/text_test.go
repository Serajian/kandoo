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
