package core_test

import (
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestClaim_PrefersTheSessionTheUserChoseWhileItIsOpen(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.set(t, p.api, func(s *core.Side) { s.AskIn = false })
	p.session(t, p.api, "chosen")
	p.session(t, p.api, "newer") // the last active one
	api, err := p.c.Role(t.Context(), p.api.ID)
	if err != nil {
		t.Fatal(err)
	}
	api.DefaultSession = "chosen"
	if err := p.c.SetRole(t.Context(), api); err != nil {
		t.Fatal(err)
	}
	p.send(t, p.web, core.Notice, "one", "", "")
	if _, err := p.c.Claim(t.Context(), "newer"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing for the other session, got %v", err)
	}
	if _, err := p.c.Claim(t.Context(), "chosen"); err != nil {
		t.Errorf("want the message in the chosen session, got %v", err)
	}
	if err := p.c.EndSession(t.Context(), "chosen"); err != nil {
		t.Fatal(err)
	}
	p.send(t, p.web, core.Notice, "two", "", "")
	if _, err := p.c.Claim(t.Context(), "newer"); err != nil {
		t.Errorf("want the last active session once the chosen one is closed, got %v", err)
	}
}

func TestStartSession_KeepsTheChoiceWhenTheSameWindowIsCleared(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Backend")
	start := func(id string, pid int) {
		t.Helper()
		if err := c.StartSession(t.Context(), core.Session{ID: id, RoleID: r.ID, Agent: core.Claude, PID: pid}); err != nil {
			t.Fatal(err)
		}
	}
	chosen := func(want string) {
		t.Helper()
		if got, err := c.Role(t.Context(), r.ID); err != nil || got.DefaultSession != want {
			t.Errorf("want the default %q, got %q, %v", want, got.DefaultSession, err)
		}
	}
	start("a", 11)
	r.DefaultSession = "a"
	if err := c.SetRole(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	start("a", 0) // a later sign of life that does not know the process
	start("b", 22)
	chosen("a")
	if err := c.EndSession(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	start("c", 33)
	chosen("a") // another window
	start("d", 11)
	chosen("d")
}
