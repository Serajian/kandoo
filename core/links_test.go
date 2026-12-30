package core_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func links(t *testing.T, c *core.Core) []core.ProjectLink {
	t.Helper()
	all, err := c.ProjectLinks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func linkOf(a, b string) []core.ProjectLink { return []core.ProjectLink{{A: min(a, b), B: max(a, b)}} }

func TestLinkProjects_JoinsTheSameTwoOnceInEitherOrder(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	a, b := addRole(t, c, "Web").ProjectID, addRole(t, c, "App").ProjectID
	for _, x := range [][2]string{{a, b}, {b, a}} {
		if err := c.LinkProjects(t.Context(), x[0], x[1]); err != nil {
			t.Fatal(err)
		}
	}
	if got := links(t, c); !slices.Equal(got, linkOf(a, b)) {
		t.Errorf("links = %v, want only %v", got, linkOf(a, b))
	}
	if err := c.UnlinkProjects(t.Context(), b, a); err != nil {
		t.Fatal(err)
	}
	if got := links(t, c); len(got) > 0 {
		t.Errorf("links after parting them = %v, want none", got)
	}
}

func TestLinkProjects_RefusesWhatSharesNoWorkspace(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	in := addRole(t, c, "Web").ProjectID
	var loose []string
	for _, name := range []string{"Blog", "Notes"} {
		p, err := c.AddProject(t.Context(), name, "")
		if err != nil {
			t.Fatal(err)
		}
		loose = append(loose, p.ID)
	}
	for name, x := range map[string][2]string{"itself": {in, in}, "one outside": {in, loose[0]}, "both outside": {loose[0], loose[1]}} {
		if err := c.LinkProjects(t.Context(), x[0], x[1]); !errors.Is(err, core.ErrNotAllowed) {
			t.Errorf("%s: want ErrNotAllowed, got %v", name, err)
		}
	}
}

func TestUnlinkProjects_KeepsProjectsTogetherWhileAChannelIsOpen(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	if err := p.c.UnlinkProjects(t.Context(), p.web.ProjectID, p.api.ProjectID); !errors.Is(err, core.ErrConflict) {
		t.Errorf("with an open channel: want ErrConflict, got %v", err)
	}
	if got := links(t, p.c); !slices.Equal(got, linkOf(p.web.ProjectID, p.api.ProjectID)) {
		t.Errorf("links = %v, want the one the channel made", got)
	}
	if err := p.c.CloseChannel(t.Context(), p.ch.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := p.c.UnlinkProjects(t.Context(), p.web.ProjectID, p.api.ProjectID); err != nil {
		t.Errorf("after the channel was closed: %v", err)
	}
}

func TestProjectLinks_EndWhenAProjectLeavesTheWorkspace(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(p pair) error{
		"moved":   func(p pair) error { return p.c.MoveProjects(t.Context(), []string{p.api.ProjectID}, "", true) },
		"removed": func(p pair) error { return p.c.RemoveProject(t.Context(), p.api.ProjectID) },
		"workspace removed": func(p pair) error {
			all, _ := p.c.Workspaces(t.Context())
			return p.c.RemoveWorkspace(t.Context(), all[0].ID)
		},
	} {
		p := newPair(t)
		if err := leave(p); err != nil {
			t.Fatal(name, err)
		}
		if got := links(t, p.c); len(got) > 0 {
			t.Errorf("%s: links = %v, want none", name, got)
		}
	}
}

func TestProjectLinks_ReachTheOtherDevicesOfTheUser(t *testing.T) {
	t.Parallel()
	p, other := newPair(t), open(t, t.TempDir())
	if err := other.AddDevice(t.Context(), core.Device{ID: "laptop", Name: "Laptop"}); err != nil {
		t.Fatal(err)
	}
	sync := func() {
		have, err := other.SyncState(t.Context(), "laptop")
		if err != nil {
			t.Fatal(err)
		}
		rows, err := p.c.SyncDiff(t.Context(), have)
		if err != nil {
			t.Fatal(err)
		}
		if err := other.SyncApply(t.Context(), "laptop", rows); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	if got := links(t, other); !slices.Equal(got, links(t, p.c)) || len(got) != 1 {
		t.Errorf("links over there = %v, want %v", got, links(t, p.c))
	}
	if err := errors.Join(p.c.CloseChannel(t.Context(), p.ch.ID, true), p.c.UnlinkProjects(t.Context(), p.web.ProjectID, p.api.ProjectID)); err != nil {
		t.Fatal(err)
	}
	sync()
	if got := links(t, other); len(got) > 0 {
		t.Errorf("links over there after parting = %v, want none", got)
	}
}

// The data of version 1.0.2 has channels between projects but no links.
func TestOpen_LinksProjectsThatHadChannelsBefore(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := open(t, dir)
	web, api := addRole(t, c, "Frontend"), addRole(t, c, "Backend")
	addRole(t, c, "Alone")
	if _, err := c.OpenInternal(t.Context(), web.ID, api.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "kandoo.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `DROP TABLE project_link; DROP TABLE card_read; DROP TABLE card_news; DROP TABLE topic; DROP TABLE chat; DROP TABLE handover;
		DROP TABLE job_log; DROP TABLE job; DROP TABLE far_job; DROP TABLE job_wish; DROP TABLE invite; DROP TABLE nudge; ALTER TABLE share DROP COLUMN board; ALTER TABLE share DROP COLUMN their_board; ALTER TABLE message DROP COLUMN checks;
		ALTER TABLE device DROP COLUMN protocol; ALTER TABLE outbox DROP COLUMN chat_id;
		ALTER TABLE workspace DROP COLUMN avatar; ALTER TABLE workspace DROP COLUMN photo;
		ALTER TABLE project DROP COLUMN avatar; ALTER TABLE project DROP COLUMN photo;
		ALTER TABLE role DROP COLUMN avatar; ALTER TABLE role DROP COLUMN photo; ALTER TABLE role DROP COLUMN nonstop;
		ALTER TABLE role DROP COLUMN default_session; ALTER TABLE role DROP COLUMN default_pid; ALTER TABLE session DROP COLUMN name;
		ALTER TABLE channel DROP COLUMN remote_avatar; ALTER TABLE ask DROP COLUMN guest;
		ALTER TABLE role DROP COLUMN person; ALTER TABLE channel DROP COLUMN remote_person; PRAGMA user_version = 3`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if got := links(t, open(t, dir)); !slices.Equal(got, linkOf(web.ProjectID, api.ProjectID)) {
		t.Errorf("links = %v, want %v", got, linkOf(web.ProjectID, api.ProjectID))
	}
}
