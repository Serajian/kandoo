package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/tailnet"
)

// admin is the part of Tailscale that knows invites and tokens.
type admin struct {
	mu      sync.Mutex
	invites map[string]string // by id, who took it
	keeps   bool              // says yes and does nothing
	ends    time.Time
}

func (s *admin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case strings.Contains(r.URL.Path, "/keys/"):
		json.NewEncoder(w).Encode(obj{"expires": s.ends})
	case r.Method == http.MethodDelete:
		if !s.keeps {
			delete(s.invites, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		}
	case r.Method == http.MethodGet:
		out := []obj{}
		for id, login := range s.invites {
			out = append(out, obj{"id": id, "accepted": true, "acceptedBy": obj{"loginName": login}})
		}
		json.NewEncoder(w).Encode(out)
	default:
		w.WriteHeader(http.StatusTeapot)
		io.WriteString(w, "{}")
	}
}

func (s *admin) serve(d *desk) {
	d.t.Helper()
	srv := httptest.NewTLSServer(s)
	d.t.Cleanup(srv.Close)
	d.app.API = func(token string) tailnet.API {
		return tailnet.API{Token: token, BaseURL: srv.URL, HTTP: srv.Client()}
	}
	must[any](d, "net.token", obj{"Token": "tskey-api-k1-secret"})
}

func TestRevoke_WaitsUntilNothingIsOpenAndTakesEveryInviteOfThatPerson(t *testing.T) {
	ali, sara := newDesk(t), newDesk(t) // both have the account ali@example.org
	ws := must[core.Workspace](ali, "workspace.add", obj{"Name": "Work"})
	link := must[struct{ Link string }](ali, "share.new", obj{"WorkspaceID": ws.ID, "Here": true}).Link
	must[any](sara, "invite.accept", obj{"Link": link})
	eventually(t, "sara there", func() bool { return len(ali.state().Peers) == 1 })
	s := &admin{invites: map[string]string{"1": "ali@example.org", "2": "Ali@example.org", "3": "reza@example.org"}}
	s.serve(ali)

	got := must[[]Guest](ali, "net.guests", obj{})
	if len(got) != 2 {
		t.Fatalf("want each account once, got %+v", got)
	}
	for _, g := range got {
		if known := !strings.HasPrefix(g.Login, "reza"); g.Open != known || (g.PeerID != "") != known {
			t.Errorf("want only the known one open, got %+v", g)
		}
	}
	other := "ALI@example.org" // Tailscale may write one account in two ways
	if _, err := call[any](ali, "net.revoke", obj{"Login": other}); err == nil || len(s.invites) != 3 {
		t.Errorf("want the access kept while a share is open, got %v %v", err, s.invites)
	}
	must[any](ali, "share.end", obj{"ID": ali.state().Shares[0].ID})
	sara.Stop()
	eventually(t, "sara away", func() bool {
		return slices.ContainsFunc(must[[]Guest](ali, "net.guests", obj{}), func(g Guest) bool { return g.PeerID != "" && g.Away && !g.Open })
	})
	must[any](ali, "net.revoke", obj{"Login": other})
	if len(s.invites) != 1 || s.invites["3"] == "" {
		t.Errorf("want only the invite of the other one left, got %v", s.invites)
	}
}

func TestRevoke_SaysSoWhenTailscaleKeepsTheShare(t *testing.T) {
	d := newDesk(t)
	(&admin{invites: map[string]string{"1": "reza@example.org"}, keeps: true}).serve(d)
	if _, err := call[any](d, "net.revoke", obj{"Login": "reza@example.org"}); err == nil {
		t.Error("want an error, got none")
	}
}

func TestRemind_TellsOnceAWeekBeforeTheTokenEnds(t *testing.T) {
	d := newDesk(t)
	s := &admin{ends: time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)}
	s.serve(d)
	if got := d.state().Net.TokenEnd; !got.Equal(s.ends) {
		t.Fatalf("want the end %v shown, got %v", s.ends, got)
	}
	if err := d.app.remind(t.Context()); err != nil || d.shell.noted("ends:token") {
		t.Fatalf("30 days ahead: want no note, got one or %v", err)
	}
	s.ends = time.Now().Add(3 * 24 * time.Hour)
	must[any](d, "net.token", obj{"Token": "tskey-api-k2-secret"})
	eventually(t, "the note", func() bool { return d.shell.noted("ends:token") })
	for range 2 {
		if err := d.app.remind(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	d.shell.mu.Lock()
	defer d.shell.mu.Unlock()
	n := 0
	for _, note := range d.shell.notes {
		if note.ID == "ends:token" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("want one note, got %d", n)
	}
}
