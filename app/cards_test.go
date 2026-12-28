package app

import (
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func (d *desk) role(id string) RoleView {
	d.t.Helper()
	for _, r := range d.state().Roles {
		if r.ID == id {
			return r
		}
	}
	d.t.Fatalf("no role %s", id)
	return RoleView{}
}

func TestAddRoles_LetsClaudeWriteTheCardOfEachNewRoleInTurn(t *testing.T) {
	d := newDesk(t)
	turn := make(chan string)
	d.shell.card = func(r core.Role) (string, error) { return "card of " + r.Name + <-turn, nil }
	add := func(card bool, names ...string) []core.Role {
		folders := []obj{}
		for _, n := range names {
			agent := "claude"
			if n == "codex" {
				agent = n
			}
			folders = append(folders, obj{"Path": t.TempDir(), "Agents": []string{agent}, "Name": n})
		}
		return must[[]core.Role](d, "roles.add", obj{"ProjectID": d.project("Shop", ""), "Card": card, "Folders": folders})
	}
	quiet := add(false, "quiet")[0]
	roles := add(true, "web", "api", "codex")
	web, api, codex := roles[0], roles[1], roles[2]
	if !d.role(web.ID).Writing || !d.role(api.ID).Writing || d.role(codex.ID).Writing || d.role(quiet.ID).Writing {
		t.Error("want a card on its way for the two new roles with Claude only")
	}
	turn <- "!"
	eventually(t, "a card for web", func() bool { return !d.role(web.ID).Writing })
	if r := d.role(web.ID); r.CardNew != "card of web!" || r.Card != "" {
		t.Errorf("want the card to wait for the user, got card %q and new card %q", r.Card, r.CardNew)
	}

	must[any](d, "role.card", obj{"ID": api.ID, "Card": "mine"}) // while Claude is at it
	turn <- "!"
	eventually(t, "the line is empty", func() bool { return !d.role(api.ID).Writing })
	if r := d.role(api.ID); r.Card != "mine" || r.CardNew != "" {
		t.Errorf("want the card of the user to stay alone, got card %q and new card %q", r.Card, r.CardNew)
	}
	if _, err := call[any](d, "role.cardWrite", obj{"ID": codex.ID}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a card for a role without Claude: want ErrInvalid, got %v", err)
	}
}

func TestAskCard_ShowsWhyItFailedUntilTheNextTry(t *testing.T) {
	d := newDesk(t)
	answers := make(chan error)
	d.shell.card = func(core.Role) (string, error) { return "a card", <-answers }
	r := must[[]core.Role](d, "roles.add", obj{"ProjectID": d.project("Shop", ""), "Card": true, "Folders": []obj{{"Path": t.TempDir(), "Agents": []string{"claude"}, "Name": "web"}}})[0]
	answers <- errors.New("not logged in")
	eventually(t, "the reason", func() bool { v := d.role(r.ID); return !v.Writing && v.CardError == "not logged in" && v.CardNew == "" })

	must[any](d, "role.cardWrite", obj{"ID": r.ID})
	if v := d.role(r.ID); !v.Writing || v.CardError != "" {
		t.Errorf("want a new try without the old reason, got %+v", v)
	}
	answers <- nil
	eventually(t, "the card", func() bool { return d.role(r.ID).CardNew == "a card" })
}
