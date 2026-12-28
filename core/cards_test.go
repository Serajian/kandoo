package core_test

import (
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// told claims what waits for a session and wants it to be the word about a card.
func told(t *testing.T, c *core.Core, session string) core.Message {
	t.Helper()
	m, err := c.Claim(t.Context(), session)
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != core.FromCard {
		t.Fatalf("want the word about a card, got %+v", m)
	}
	return m
}

func quiet(t *testing.T, c *core.Core, session string) {
	t.Helper()
	if m, err := c.Claim(t.Context(), session); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want nothing for %s, got %+v, %v", session, m, err)
	}
}

func setCard(t *testing.T, c *core.Core, id, card string) {
	t.Helper()
	if err := c.SetCard(t.Context(), id, card); err != nil {
		t.Fatal(err)
	}
}

func openSession(t *testing.T, c *core.Core, id string, r core.Role) {
	t.Helper()
	if err := c.StartSession(t.Context(), core.Session{ID: id, RoleID: r.ID, Agent: core.Claude}); err != nil {
		t.Fatal(err)
	}
}

func TestReadCard_IsUnreadOnceForEachSessionAndEachText(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	web, api, other := addRole(t, c, "Frontend"), addRole(t, c, "Backend"), addRole(t, c, "Other")
	ch, err := c.OpenInternal(t.Context(), web.ID, api.ID)
	if err != nil {
		t.Fatal(err)
	}
	read := func(role core.Role, session, want string, unread bool) {
		t.Helper()
		if card, got, err := c.ReadCard(t.Context(), ch.ID, role.ID, session); err != nil || card != want || got != unread {
			t.Errorf("want %q, unread %v, got %q, %v, %v", want, unread, card, got, err)
		}
	}
	read(web, "s1", "", false)
	setCard(t, c, api.ID, "v1")
	read(web, "s1", "v1", true)
	read(web, "s1", "v1", false)
	read(web, "s2", "v1", true)
	setCard(t, c, api.ID, "v2")
	read(web, "s1", "v2", true)
	if err := c.ForgetCards(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	read(web, "s1", "v2", true)
	read(web, "s2", "v2", true)
	read(api, "s3", "", false) // its own card is not the one to read
	read(other, "s4", "", false)
}

func TestSetCard_TellsEveryRoleWithAChannelOnce(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	api, web, ios, alone := addRole(t, c, "Backend"), addRole(t, c, "Frontend"), addRole(t, c, "iOS"), addRole(t, c, "Alone")
	for _, r := range []core.Role{web, ios} {
		if _, err := c.OpenInternal(t.Context(), r.ID, api.ID); err != nil {
			t.Fatal(err)
		}
	}
	for id, r := range map[string]core.Role{"api": api, "web": web, "ios": ios, "alone": alone} {
		openSession(t, c, id, r)
	}
	setCard(t, c, api.ID, "v1")
	setCard(t, c, api.ID, "v2") // before anybody was told, so still one word
	for _, id := range []string{"web", "ios"} {
		m := told(t, c, id)
		if m.FromRole != api.ID {
			t.Errorf("%s: want the role whose card it is, got %q", id, m.FromRole)
		}
		if err := c.Unclaim(t.Context(), m.ID); err != nil {
			t.Fatal(err)
		}
		told(t, c, id) // what did not arrive comes again
		quiet(t, c, id)
	}
	quiet(t, c, "api")
	quiet(t, c, "alone")
	setCard(t, c, api.ID, "v2")
	quiet(t, c, "web")
	api.Name = "Orders"
	if err := c.SetRole(t.Context(), api); err != nil {
		t.Fatal(err)
	}
	told(t, c, "web")
}

func TestReady_DoesNotOpenASessionForAChangedCard(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	web, api := addRole(t, c, "Frontend"), addRole(t, c, "Backend")
	ch, err := c.OpenInternal(t.Context(), web.ID, api.ID)
	if err != nil {
		t.Fatal(err)
	}
	setCard(t, c, api.ID, "v1")
	if n, err := c.Ready(t.Context(), web.ID); err != nil || n != 0 {
		t.Errorf("want nothing to open a session for, got %d, %v", n, err)
	}
	openSession(t, c, "web", web)
	if _, _, err := c.ReadCard(t.Context(), ch.ID, web.ID, "web"); err != nil {
		t.Fatal(err)
	}
	quiet(t, c, "web") // it has read the new card already
}

func TestCard_OfAPeerReachesTheRoleAtTheOtherEnd(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	openSession(t, x.ali, "s", x.aliRole)
	setCard(t, x.sara, x.saraRole.ID, "React")
	x.carry(t, x.sara, x.ali)
	told(t, x.ali, "s")
	if card, unread, err := x.ali.ReadCard(t.Context(), x.ch, x.aliRole.ID, "s"); err != nil || card != "React" || !unread {
		t.Errorf("want the new card of the peer, got %q, %v, %v", card, unread, err)
	}
	if _, err := x.sara.SetAvatar(t.Context(), x.saraRole.ID, "mark:"+core.Marks[0], ""); err != nil {
		t.Fatal(err)
	}
	x.carry(t, x.sara, x.ali)
	quiet(t, x.ali, "s") // a new picture is no news
}

func TestClaim_BringsTheCardOfTheSenderWithTheFirstQuestionOnly(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	web, api := addRole(t, c, "Frontend"), addRole(t, c, "Backend")
	ch, err := c.OpenInternal(t.Context(), web.ID, api.ID)
	if err != nil {
		t.Fatal(err)
	}
	setCard(t, c, web.ID, "React")
	openSession(t, c, "api", api)
	ask := func() {
		t.Helper()
		m, err := c.Send(t.Context(), core.NewMessage{ChannelID: ch.ID, FromRole: web.ID, Kind: core.Question, Title: "Which path?"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Approve(t.Context(), m.ID); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(want string) core.Message {
		t.Helper()
		m, err := c.Claim(t.Context(), "api")
		if err != nil || m.Kind != core.Question || m.Card != want {
			t.Errorf("want a question with the card %q, got %+v, %v", want, m, err)
		}
		return m
	}
	ask()
	m := claim("React")
	if err := c.Unclaim(t.Context(), m.ID); err != nil {
		t.Fatal(err)
	}
	claim("React")
	quiet(t, c, "api") // the message has brought the news too
	ask()
	claim("")
}
