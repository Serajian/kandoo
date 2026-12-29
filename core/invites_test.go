package core_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// strangers know each other over a share that is over, with nothing in common now.
func strangers(t *testing.T) shared {
	t.Helper()
	x := newShared(t)
	if err := x.ali.EndShare(t.Context(), shareID); err != nil {
		t.Fatal(err)
	}
	x.tell(x.ali, x.sara)
	x.speaks(core.ProtocolInvites)
	return x
}

func (x shared) speaks(protocol int) {
	x.t.Helper()
	for _, end := range [][2]*core.Core{{x.ali, x.sara}, {x.sara, x.ali}} {
		if err := end[0].SawDevice(x.t.Context(), end[1].DeviceID(), "mac", protocol, ""); err != nil {
			x.t.Fatal(err)
		}
	}
}

// project is one that ali has and sara does not.
func (x shared) project() string {
	x.t.Helper()
	p, err := x.ali.AddProject(x.t.Context(), "Shop", "")
	if err != nil {
		x.t.Fatal(err)
	}
	return p.ID
}

func (x shared) offer(projectID string) error {
	x.t.Helper()
	return x.ali.OfferShare(x.t.Context(), []string{x.sara.Identity().ID()}, "", projectID, false)
}

func invites(t *testing.T, c *core.Core) []core.Invite {
	t.Helper()
	all, err := c.Invites(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// pass plays the network for the invites, as tell does for the shares.
func (x shared) pass(from, to *core.Core) {
	x.t.Helper()
	news, err := from.InviteNews(x.t.Context(), to.DeviceID())
	if err != nil {
		x.t.Fatal(err)
	}
	x.hand(from, to, news)
}

func (x shared) hand(from, to *core.Core, news core.InviteNews) {
	x.t.Helper()
	b, err := json.Marshal(news)
	if err != nil {
		x.t.Fatal(err)
	}
	var got core.InviteNews
	if err := json.Unmarshal(b, &got); err != nil {
		x.t.Fatal(err)
	}
	if err := to.ReceiveInvites(x.t.Context(), from.Identity().ID(), from.DeviceID(), got); err != nil {
		x.t.Fatal(err)
	}
}

func TestAnswerInvite_OpensTheShareAtBothEndsAfterAYes(t *testing.T) {
	t.Parallel()
	x := strangers(t)
	id := x.project()
	if err := x.offer(id); err != nil {
		t.Fatal(err)
	}
	x.pass(x.ali, x.sara)
	got := invites(t, x.sara)
	if len(got) != 1 || got[0].ProjectID != id || got[0].Part.Projects[0].Name != "Shop" {
		t.Fatalf("invites = %+v, want the one to Shop", got)
	}
	if err := x.sara.AnswerInvite(t.Context(), got[0].ID, true); err != nil {
		t.Fatal(err)
	}
	stale, err := x.ali.InviteNews(t.Context(), x.sara.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	x.pass(x.sara, x.ali)
	x.tell(x.ali, x.sara)
	x.hand(x.ali, x.sara, stale) // read before the yes, and slower than the share
	x.pass(x.ali, x.sara)
	for _, c := range []*core.Core{x.ali, x.sara} {
		if s := share(t, c); s.ID != got[0].ID || s.ProjectID != id || s.Own != (c == x.ali) {
			t.Errorf("share = %+v", s)
		}
		if left := invites(t, c); len(left) != 0 {
			t.Errorf("invites left: %+v", left)
		}
	}
}

func TestAnswerInvite_OpensNothingAfterANo(t *testing.T) {
	t.Parallel()
	x := strangers(t)
	id := x.project()
	if err := x.offer(id); err != nil {
		t.Fatal(err)
	}
	x.pass(x.ali, x.sara)
	if err := x.sara.AnswerInvite(t.Context(), invites(t, x.sara)[0].ID, false); err != nil {
		t.Fatal(err)
	}
	x.pass(x.sara, x.ali)
	x.pass(x.ali, x.sara)
	for _, c := range []*core.Core{x.ali, x.sara} {
		all, err := c.Shares(t.Context())
		if err != nil || len(all) != 0 || len(invites(t, c)) != 0 {
			t.Errorf("shares %v, invites %v, err %v, want nothing", all, invites(t, c), err)
		}
	}
	if err := x.offer(id); err != nil {
		t.Errorf("another try after a no: %v", err)
	}
}

func TestCancelInvite_TakesItAwayAtTheOtherEndEvenAfterAYes(t *testing.T) {
	t.Parallel()
	x := strangers(t)
	if err := x.offer(x.project()); err != nil {
		t.Fatal(err)
	}
	x.pass(x.ali, x.sara)
	id := invites(t, x.sara)[0].ID
	if err := x.sara.AnswerInvite(t.Context(), id, true); err != nil {
		t.Fatal(err)
	}
	if err := x.ali.CancelInvite(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	x.pass(x.sara, x.ali)
	x.pass(x.ali, x.sara)
	for _, c := range []*core.Core{x.ali, x.sara} {
		all, err := c.Shares(t.Context())
		if err != nil || len(all) != 0 || len(invites(t, c)) != 0 {
			t.Errorf("shares %v, invites %v, err %v, want nothing", all, invites(t, c), err)
		}
	}
}

func TestOfferShare_Refuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		before func(x shared, project string)
		want   error
	}{
		"somebody who is invited already": {func(x shared, id string) { _ = x.offer(id) }, core.ErrConflict},
		"somebody with an older Kandoo":   {func(x shared, _ string) { x.speaks(core.ProtocolLines) }, core.ErrNotAllowed},
		"somebody who is blocked":         {func(x shared, _ string) { _ = x.ali.Block(t.Context(), x.sara.Identity().ID(), true) }, core.ErrBlocked},
		"a project that was removed":      {func(x shared, id string) { _ = x.ali.RemoveProject(t.Context(), id) }, core.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			x := strangers(t)
			id := x.project()
			tc.before(x, id)
			if err := x.offer(id); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// A share is told to whoever may know of it. That alone opens none.
func TestReceiveShares_OpensNoShareTheUserDidNotSayYesTo(t *testing.T) {
	t.Parallel()
	x := strangers(t)
	id := x.project()
	if err := x.offer(id); err != nil {
		t.Fatal(err)
	}
	x.pass(x.ali, x.sara)
	invite := invites(t, x.sara)[0].ID
	part, err := x.ali.PartOf(t.Context(), "", id)
	if err != nil {
		t.Fatal(err)
	}
	if err := x.sara.ReceiveShares(t.Context(), x.ali.Identity().ID(), []core.ShareNews{{ID: invite, Part: part}}); err != nil {
		t.Fatal(err)
	}
	if all, err := x.sara.Shares(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("shares = %+v, err %v, want none", all, err)
	}
}

func TestReceiveInvites_RefusesWhatIsNotAnInvite(t *testing.T) {
	t.Parallel()
	x := strangers(t)
	for _, body := range []string{
		`{"open":[{"id":"../x","project":"0a","part":{"projects":[{"id":"0a","name":"A"}]}}]}`,
		`{"open":[{"id":"0b","project":"0a","part":{"projects":[]}}]}`,
		`{"open":[{"id":"0b","project":"0a","part":{"projects":[{"id":"0a","name":" "}]}}]}`,
		`{"open":[{"id":"0b","project":"0a","workspace":"0c","part":{"name":"W","projects":[{"id":"0a","name":"A"}]}}]}`,
		`{"open":[{"id":"0b","workspace":"0c","part":{"projects":[]}}]}`,
		`{"open":[{"id":"0b","part":{"name":"W","projects":[]}}]}`,
	} {
		var n core.InviteNews
		if err := json.Unmarshal([]byte(body), &n); err != nil {
			t.Fatal(err)
		}
		if err := x.sara.ReceiveInvites(t.Context(), x.ali.Identity().ID(), x.ali.DeviceID(), n); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", body, err)
		}
	}
	if got := invites(t, x.sara); len(got) != 0 {
		t.Errorf("invites = %+v, want none", got)
	}
}
