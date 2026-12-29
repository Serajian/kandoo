package core_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

const shareID = "5a"

// shared is a workspace that ali has shared with sara. tell plays the network.
type shared struct {
	ali, sara *core.Core
	aliRole   core.Role
	ws        string
	t         *testing.T
}

func newShared(t *testing.T) shared {
	t.Helper()
	x := shared{ali: open(t, t.TempDir()), sara: open(t, t.TempDir()), t: t}
	x.aliRole = addRole(t, x.ali, "Backend")
	all, err := x.ali.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	x.ws = all[0].ID
	x.open(shareID)
	return x
}

// open plays the invite, first at the end that shares.
func (x shared) open(id string) {
	x.t.Helper()
	part, err := x.ali.PartOf(x.t.Context(), x.ws, "")
	if err != nil {
		x.t.Fatal(err)
	}
	for _, end := range []struct{ at, other *core.Core }{{x.ali, x.sara}, {x.sara, x.ali}} {
		p, err := end.other.Profile(x.t.Context())
		if err != nil {
			x.t.Fatal(err)
		}
		n := core.NewShare{ID: id, Peer: core.Peer{ID: p.ID, BoxKey: p.BoxKey, Name: "peer"}, Device: core.Device{ID: end.other.DeviceID()}, WorkspaceID: x.ws, Own: end.at == x.ali}
		if !n.Own {
			n.Theirs = part
		}
		if _, err := end.at.OpenShare(x.t.Context(), n); err != nil {
			x.t.Fatal(err)
		}
	}
}

func (x shared) tell(from, to *core.Core) {
	x.t.Helper()
	news, err := from.ShareNews(x.t.Context(), to.DeviceID())
	if err != nil {
		x.t.Fatal(err)
	}
	b, err := json.Marshal(news)
	if err != nil {
		x.t.Fatal(err)
	}
	if err := json.Unmarshal(b, &news); err != nil {
		x.t.Fatal(err)
	}
	if err := to.ReceiveShares(x.t.Context(), from.Identity().ID(), news); err != nil {
		x.t.Fatal(err)
	}
}

func (x shared) saraRole() core.Role {
	x.t.Helper()
	r, err := x.sara.AddRole(x.t.Context(), core.NewRole{ProjectID: x.aliRole.ProjectID, Name: "Frontend", Folder: x.t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		x.t.Fatal(err)
	}
	return r
}

func share(t *testing.T, c *core.Core) core.Share {
	t.Helper()
	all, err := c.Shares(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("want one share, got %+v", all)
	}
	return all[0]
}

func projects(t *testing.T, c *core.Core) []core.Project {
	t.Helper()
	all, err := c.Projects(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func openChannels(t *testing.T, c *core.Core) (open []core.Channel) {
	t.Helper()
	all, err := c.Channels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range all {
		if ch.Open {
			open = append(open, ch)
		}
	}
	return open
}

func TestOpenShare_BringsTheWorkspaceItsProjectsAndTheRolesInThem(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	ws, err := x.sara.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || ws[0].ID != x.ws || ws[0].Name != "Work" {
		t.Errorf("workspaces of the invited end = %+v", ws)
	}
	if p := projects(t, x.sara); len(p) != 1 || p[0].ID != x.aliRole.ProjectID || p[0].WorkspaceID != x.ws {
		t.Errorf("projects of the invited end = %+v", p)
	}
	theirs := share(t, x.sara).Theirs.Projects
	if len(theirs) != 1 || len(theirs[0].Roles) != 1 || theirs[0].Roles[0].RoleID != x.aliRole.ID {
		t.Errorf("the invited end sees %+v", theirs)
	}
	if roles, err := x.sara.Roles(t.Context()); err != nil || len(roles) != 0 {
		t.Errorf("a role of the peer became an own one: %+v, %v", roles, err)
	}
}

func TestReceiveShares_CarriesWhatEitherEndAddsLater(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.tell(x.sara, x.ali)
	if p := share(t, x.ali).Theirs.Projects; len(p) != 1 || len(p[0].Roles) != 1 || p[0].Roles[0].RoleID != r.ID {
		t.Errorf("the end that shared sees %+v", p)
	}
	addRole(t, x.ali, "Docs")
	if err := x.ali.SetProject(t.Context(), core.Project{ID: x.aliRole.ProjectID, Name: "Shop"}); err != nil {
		t.Fatal(err)
	}
	x.tell(x.ali, x.sara)
	if p := projects(t, x.sara); len(p) != 2 || p[0].Name != "Shop" {
		t.Errorf("after a new project and a new name the invited end has %+v", p)
	}
}

func TestReceiveShares_LeavesAloneWhatTheUserTookOutOrRemoved(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	addRole(t, x.ali, "Docs")
	x.tell(x.ali, x.sara)
	all := projects(t, x.sara)
	if err := x.sara.RemoveProject(t.Context(), all[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.MoveProjects(t.Context(), []string{all[1].ID}, "", false); err != nil {
		t.Fatal(err)
	}
	x.tell(x.ali, x.sara)
	if p := projects(t, x.sara); len(p) != 1 || p[0].WorkspaceID != "" {
		t.Errorf("projects came back by themselves: %+v", p)
	}
	if part, err := x.sara.PartOf(t.Context(), x.ws, ""); err != nil || len(part.Projects) != 0 {
		t.Errorf("a project outside of the workspace is still told: %+v, %v", part, err)
	}
	// An invite that the user accepts is a different thing.
	x.open("5b")
	if p := projects(t, x.sara); len(p) != 2 || p[0].WorkspaceID != x.ws || p[1].WorkspaceID != x.ws {
		t.Errorf("after a new invite: %+v", p)
	}
}

func TestReceiveShares_IgnoresSomebodyElse(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	stranger := open(t, t.TempDir())
	news := []core.ShareNews{{ID: shareID, Ended: true}}
	if err := x.ali.ReceiveShares(t.Context(), stranger.Identity().ID(), news); err != nil {
		t.Fatal(err)
	}
	share(t, x.ali)
}

func TestReceiveShares_RefusesAProjectWithoutAnIDOrAName(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	for name, p := range map[string]core.SharedProject{"path": {ID: "../../x", Name: "x"}, "no id": {Name: "x"}, "blank name": {ID: "ab", Name: "  "}} {
		news := []core.ShareNews{{ID: shareID, Part: core.Part{Name: "Work", Projects: []core.SharedProject{p}}}}
		if err := x.ali.ReceiveShares(t.Context(), x.sara.Identity().ID(), news); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	if p := projects(t, x.ali); len(p) != 1 {
		t.Errorf("a refused project is there: %+v", p)
	}
}

// ask lets sara ask for a channel with the role of ali.
func (x shared) ask() core.Role {
	x.t.Helper()
	r := x.saraRole()
	if err := x.sara.AskChannel(x.t.Context(), r.ID, x.aliRole.ID); err != nil {
		x.t.Fatal(err)
	}
	x.tell(x.sara, x.ali)
	return r
}

func side(t *testing.T, c *core.Core, role string) core.Side {
	t.Helper()
	s, _, err := c.Defaults(t.Context(), role)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAcceptAsk_OpensTheSameChannelAtBothEnds(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.ask()
	if n := len(openChannels(t, x.ali)); n != 0 {
		t.Fatalf("a request opened %d channels before the yes", n)
	}
	ch, err := x.ali.AcceptAsk(t.Context(), share(t, x.ali).Asks[0].ID, side(t, x.ali, x.aliRole.ID))
	if err != nil {
		t.Fatal(err)
	}
	if ch.Remote.RoleID != r.ID || ch.Remote.Role != "Frontend" || ch.Sides[0].RoleID != x.aliRole.ID {
		t.Errorf("channel = %+v", ch)
	}
	x.tell(x.ali, x.sara)
	x.tell(x.ali, x.sara) // the same news again changes nothing
	got := openChannels(t, x.sara)
	if len(got) != 1 || got[0].ID != ch.ID || got[0].Remote.RoleID != x.aliRole.ID || got[0].Sides[0].RoleID != r.ID {
		t.Errorf("channels of the end that asked = %+v", got)
	}
	if err := x.sara.AskChannel(t.Context(), r.ID, x.aliRole.ID); !errors.Is(err, core.ErrConflict) {
		t.Errorf("asking again: want ErrConflict, got %v", err)
	}
}

func TestDeclineAsk_OpensNothingAndAllowsAnotherTry(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.ask()
	id := share(t, x.ali).Asks[0].ID
	if err := x.ali.DeclineAsk(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := x.ali.AcceptAsk(t.Context(), id, side(t, x.ali, x.aliRole.ID)); !errors.Is(err, core.ErrWrongStatus) {
		t.Errorf("a yes after the no: want ErrWrongStatus, got %v", err)
	}
	x.tell(x.ali, x.sara)
	if a := share(t, x.sara).Asks; len(a) != 1 || a[0].Status != core.Declined || len(openChannels(t, x.sara)) != 0 {
		t.Errorf("asks after the no = %+v", a)
	}
	if err := x.sara.AskChannel(t.Context(), r.ID, x.aliRole.ID); err != nil {
		t.Errorf("another try: %v", err)
	}
}

func TestCancelAsk_ClosesTheChannelWhenTheYesWasFaster(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	x.ask()
	id := share(t, x.sara).Asks[0].ID
	if _, err := x.ali.AcceptAsk(t.Context(), id, side(t, x.ali, x.aliRole.ID)); err != nil {
		t.Fatal(err)
	}
	if err := x.sara.CancelAsk(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	x.tell(x.ali, x.sara)
	two{}.carry(t, x.sara, x.ali)
	if a, s := openChannels(t, x.ali), openChannels(t, x.sara); len(a)+len(s) != 0 {
		t.Errorf("a channel nobody wants is open: %+v %+v", a, s)
	}
}

func TestAskChannel_ReachesARoleInAnotherProjectOfTheSharedWorkspace(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	p, err := x.sara.AddProject(t.Context(), "Mobile", x.ws)
	if err != nil {
		t.Fatal(err)
	}
	r, err := x.sara.AddRole(t.Context(), core.NewRole{ProjectID: p.ID, Name: "App", Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	if err := x.sara.AskChannel(t.Context(), r.ID, x.aliRole.ID); err != nil {
		t.Fatal(err)
	}
	x.tell(x.sara, x.ali)
	asks := share(t, x.ali).Asks
	if len(asks) != 1 || asks[0].RoleID != x.aliRole.ID || asks[0].RemoteID != r.ID {
		t.Fatalf("want one ask from %s to %s, got %+v", r.ID, x.aliRole.ID, asks)
	}
	ch, err := x.ali.AcceptAsk(t.Context(), asks[0].ID, side(t, x.ali, x.aliRole.ID))
	if err != nil {
		t.Fatal(err)
	}
	x.tell(x.ali, x.sara)
	if got := openChannels(t, x.sara); len(got) != 1 || got[0].ID != ch.ID || got[0].Sides[0].RoleID != r.ID {
		t.Errorf("want channel %s at the role that asked, got %+v", ch.ID, got)
	}
}

func TestAskChannel_BringsARoleOfAnotherProjectAndNothingElseOfIt(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.private()
	if err := x.sara.AskChannel(t.Context(), r.ID, x.aliRole.ID); err != nil {
		t.Fatal(err)
	}
	x.tell(x.sara, x.ali)
	if err := x.sara.SetCard(t.Context(), r.ID, "builds the app"); err != nil {
		t.Fatal(err)
	}
	x.tell(x.sara, x.ali)
	s := share(t, x.ali)
	want := core.Remote{RoleID: r.ID, Role: "Private", Project: "Private", Card: "builds the app"}
	if len(s.Asks) != 1 || s.Asks[0].Guest != want {
		t.Fatalf("want one ask of %+v, got %+v", want, s.Asks)
	}
	if len(s.Theirs.Projects) != 1 || len(s.Theirs.Projects[0].Roles) != 0 {
		t.Errorf("want nothing more to be shared, got %+v", s.Theirs)
	}
	ch, err := x.ali.AcceptAsk(t.Context(), s.Asks[0].ID, side(t, x.ali, x.aliRole.ID))
	if err != nil {
		t.Fatal(err)
	}
	if ch.Remote != want {
		t.Errorf("the channel leads to %+v, want %+v", ch.Remote, want)
	}
	x.tell(x.ali, x.sara)
	if got := openChannels(t, x.sara); len(got) != 1 || got[0].ID != ch.ID || got[0].Sides[0].RoleID != r.ID {
		t.Errorf("want channel %s at the role that asked, got %+v", ch.ID, got)
	}
}

func TestAskChannel_RefusesARoleThatNobodyShares(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	if err := x.sara.AskChannel(t.Context(), x.saraRole().ID, "nobody"); !errors.Is(err, core.ErrNotAllowed) {
		t.Errorf("want ErrNotAllowed, got %v", err)
	}
	if err := x.sara.AskChannel(t.Context(), "nobody", x.aliRole.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("an own role that is not there: want ErrNotFound, got %v", err)
	}
}

func TestReceiveShares_IgnoresAnAskWhoseRoleIsNotIntroduced(t *testing.T) {
	t.Parallel()
	for name, guest := range map[string]core.Remote{
		"nobody":        {},
		"somebody else": {RoleID: "5b", Role: "Other"},
		"no name":       {RoleID: "5a", Role: " "},
	} {
		x := newShared(t)
		if err := x.sara.AskChannel(t.Context(), x.private().ID, x.aliRole.ID); err != nil {
			t.Fatal(err)
		}
		news, err := x.sara.ShareNews(t.Context(), x.ali.DeviceID())
		if err != nil {
			t.Fatal(err)
		}
		news[0].Asks[0].From, news[0].Asks[0].Guest = "5a", guest
		if err := x.ali.ReceiveShares(t.Context(), x.sara.Identity().ID(), news); err != nil {
			t.Fatal(err)
		}
		if got := share(t, x.ali).Asks; len(got) != 0 {
			t.Errorf("%s: want no ask, got %+v", name, got)
		}
	}
}

func TestEndShare_KeepsProjectsAndChannelsAtBothEnds(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	x.ask()
	if _, err := x.ali.AcceptAsk(t.Context(), share(t, x.ali).Asks[0].ID, side(t, x.ali, x.aliRole.ID)); err != nil {
		t.Fatal(err)
	}
	x.tell(x.ali, x.sara)
	if err := x.ali.EndShare(t.Context(), shareID); err != nil {
		t.Fatal(err)
	}
	addRole(t, x.ali, "Secret")
	x.tell(x.ali, x.sara)
	for name, c := range map[string]*core.Core{"ali": x.ali, "sara": x.sara} {
		if all, err := c.Shares(t.Context()); err != nil || len(all) != 0 {
			t.Errorf("%s still shares %+v, %v", name, all, err)
		}
		if len(openChannels(t, c)) != 1 {
			t.Errorf("%s lost the channel", name)
		}
	}
	if p := projects(t, x.sara); len(p) != 1 {
		t.Errorf("projects after the end = %+v", p)
	}
}

func TestShare_EndsWithItsWorkspaceAndWithABlock(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(shared) error{
		"workspace removed": func(x shared) error { return x.ali.RemoveWorkspace(t.Context(), x.ws) },
		"person blocked":    func(x shared) error { return x.ali.Block(t.Context(), x.sara.Identity().ID(), true) },
	} {
		x := newShared(t)
		if err := end(x); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		x.tell(x.ali, x.sara)
		if all, err := x.sara.Shares(t.Context()); err != nil || len(all) != 0 {
			t.Errorf("%s: the peer still shares %+v, %v", name, all, err)
		}
	}
}
