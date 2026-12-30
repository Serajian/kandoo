package core_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func picture(t *testing.T, side int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, side, side))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestSetAvatar_KeepsItAndNamesThePhotoItReplaces(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Web")
	w, err := c.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	small := picture(t, 96)
	for _, id := range []string{w[0].ID, r.ProjectID, r.ID} {
		if _, err := c.SetAvatar(t.Context(), id, small, "space/"+id); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := c.Photos(t.Context(), "space"); err != nil || len(got) != 3 {
		t.Errorf("photos in the space = %v, %v, want all three", got, err)
	}
	if got, err := c.Photos(t.Context(), "spac_"); err != nil || len(got) != 0 {
		t.Errorf("photos in another space = %v, %v, want none", got, err)
	}
	old, err := c.SetAvatar(t.Context(), r.ID, "mark:globe", "")
	if err != nil || old != "space/"+r.ID {
		t.Errorf("old photo = %q, %v, want the one of the role", old, err)
	}
	r, err = c.Role(t.Context(), r.ID)
	if err != nil || r.Avatar != "mark:globe" || r.Photo != "" {
		t.Errorf("role has %q and photo %q, %v", r.Avatar, r.Photo, err)
	}
	p, err := c.Projects(t.Context())
	if err != nil || p[0].Avatar != small {
		t.Errorf("project has %q, %v, want the picture", p[0].Avatar, err)
	}
}

func TestSetAvatar_RefusesWhatIsNoSmallPicture(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Web")
	for name, avatar := range map[string]string{
		"address":  "https://example.com/a.png",
		"svg":      "data:image/svg+xml;base64,PHN2Zy8+",
		"garbage":  "data:image/png;base64,AAAA",
		"markup":   `mark:globe" onload="x`,
		"too wide": picture(t, 300),
		"too long": "data:image/png;base64," + strings.Repeat("A", 40<<10),
	} {
		if _, err := c.SetAvatar(t.Context(), r.ID, avatar, ""); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	if _, err := c.SetAvatar(t.Context(), "nobody", "mark:globe", ""); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown id: want ErrNotFound, got %v", err)
	}
}

func remoteAvatar(t *testing.T, c *core.Core, channel string) string {
	t.Helper()
	ch, err := c.Channel(t.Context(), channel)
	if err != nil {
		t.Fatal(err)
	}
	return ch.Remote.Avatar
}

func TestRoleAvatar_ReachesThePeerWithoutBeingNews(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	before, err := x.sara.Events(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	small := picture(t, 96)
	if _, err := x.ali.SetAvatar(t.Context(), x.aliRole.ID, small, "space/secret-place"); err != nil {
		t.Fatal(err)
	}
	out, err := x.ali.Outbox(t.Context(), x.sara.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(out, func(o core.Outgoing) bool { return bytes.Contains(o.Body, []byte("secret-place")) }) {
		t.Error("the peer is told where the large picture lies")
	}
	x.carry(t, x.ali, x.sara)
	if got := remoteAvatar(t, x.sara, x.ch); got != small {
		t.Errorf("the peer sees %q, want the picture", got)
	}
	after, err := x.sara.Events(t.Context(), 100)
	if err != nil || len(after) != len(before) {
		t.Errorf("events went from %d to %d, %v, want no new one", len(before), len(after), err)
	}
}

func TestReceive_DropsAnAvatarThatIsNoneAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	if err := x.ali.SetCard(t.Context(), x.aliRole.ID, "Knows the database"); err != nil {
		t.Fatal(err)
	}
	out, err := x.ali.Outbox(t.Context(), x.sara.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	e := out[len(out)-1].Envelope
	e.Body = []byte(strings.Replace(string(e.Body), `"Card"`, `"Avatar":"https://example.com/spy.png","Card"`, 1))
	if err := x.sara.Receive(t.Context(), x.ali.Identity().ID(), e, nil, ""); err != nil {
		t.Fatal(err)
	}
	ch, err := x.sara.Channel(t.Context(), x.ch)
	if err != nil || ch.Remote.Avatar != "" || ch.Remote.Card != "Knows the database" {
		t.Errorf("got avatar %q and card %q, %v", ch.Remote.Avatar, ch.Remote.Card, err)
	}
}

func TestWantsLogo_IsOverWithAPictureOrWhenNoneIsWanted(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Web")
	want := func(when string, role, project bool) {
		t.Helper()
		if gotRole, gotProject, err := c.WantsLogo(t.Context(), r.ID); err != nil || gotRole != role || gotProject != project {
			t.Errorf("%s: want %v for the role and %v for the project, got %v, %v, %v", when, role, project, gotRole, gotProject, err)
		}
	}
	want("at first", true, true)
	for _, step := range []struct {
		id, avatar    string
		role, project bool
	}{{r.ID, "mark:globe", false, true}, {r.ProjectID, "", false, false}, {r.ID, "", false, false}} {
		if _, err := c.SetAvatar(t.Context(), step.id, step.avatar, ""); err != nil {
			t.Fatal(err)
		}
		want(fmt.Sprintf("after %q", step.avatar), step.role, step.project)
	}
}

func TestAskLogos_GivesEveryRoleWithoutAPictureOneTaskOnce(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	bare, drawn, unwanted := addRole(t, c, "Bare"), addRole(t, c, "Drawn"), addRole(t, c, "Unwanted")
	for id, avatar := range map[string]string{drawn.ID: "mark:globe", drawn.ProjectID: "mark:globe", unwanted.ID: "", unwanted.ProjectID: ""} {
		if _, err := c.SetAvatar(t.Context(), id, avatar, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := c.Logoless(t.Context()); err != nil || !slices.Equal(got, []string{bare.ID}) {
		t.Errorf("want only the role without a picture, got %v, %v", got, err)
	}
	for range 2 { // the second press finds nobody
		if err := c.AskLogos(t.Context(), []string{bare.ID, drawn.ID, unwanted.ID, "nobody"}, "A logo", "Find it"); err != nil {
			t.Fatal(err)
		}
	}
	jobs, err := c.Jobs(t.Context())
	if err != nil || len(jobs) != 1 {
		t.Fatalf("want one task, got %d, %v", len(jobs), err)
	}
	if j := jobs[0]; j.RoleID != bare.ID || j.ProjectID != bare.ProjectID || j.Title != "A logo" || j.Body != "Find it" || j.State != core.JobReady || j.Asked || !j.Manual {
		t.Errorf("want a task of the user that is not started, got %+v", j)
	}
	if got, err := c.Logoless(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("want nobody left to ask, got %v, %v", got, err)
	}
}
