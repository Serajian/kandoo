package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/secrets"
)

func open(t *testing.T, dir string) *core.Core {
	t.Helper()
	return openWith(t, dir, &secrets.Memory{})
}

func openWith(t *testing.T, dir string, keys core.Secrets) *core.Core {
	t.Helper()
	c, err := core.Open(t.Context(), dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func addRole(t *testing.T, c *core.Core, name string) core.Role {
	t.Helper()
	// One workspace for all, so that any two roles may open a channel.
	all, err := c.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		w, err := c.AddWorkspace(t.Context(), "Work", "")
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, w)
	}
	p, err := c.AddProject(t.Context(), name+" project", all[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.AddRole(t.Context(), core.NewRole{ProjectID: p.ID, Name: name, Folder: t.TempDir(), Agents: []core.Agent{core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOpen_KeepsRolesAcrossRestarts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := open(t, dir)
	want := addRole(t, c, "Frontend")
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := open(t, dir).Role(t.Context(), want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Frontend" || got.Folder != want.Folder {
		t.Errorf("want %+v, got %+v", want, got)
	}
}

func TestOpen_ClosesAnOpenDataFolderToOtherUsers(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	open(t, dir)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("want mode 0700, got %o", got)
	}
}

func TestAddRole_NamesTheMailboxAfterItsFolderByDefault(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	p, err := c.AddProject(t.Context(), "Store", "")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "shop-web")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := c.AddRole(t.Context(), core.NewRole{ProjectID: p.ID, Folder: folder, Agents: []core.Agent{core.Codex, core.Claude}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "shop-web" {
		t.Errorf("want name shop-web, got %q", r.Name)
	}
	if r.OpenSession {
		t.Error("want opening sessions off by default, got on")
	}
}

func TestAddRole_RefusesASecondMailboxForTheSameFolder(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Frontend")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(r.Folder, link); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{r.Folder, link} {
		_, err := c.AddRole(t.Context(), core.NewRole{ProjectID: r.ProjectID, Folder: folder, Agents: []core.Agent{core.Claude}})
		if !errors.Is(err, core.ErrConflict) {
			t.Errorf("folder %s: want ErrConflict, got %v", folder, err)
		}
	}
}

func TestAddRole_RefusesBadInput(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	p, err := c.AddProject(t.Context(), "Store", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, n := range map[string]core.NewRole{
		"relative folder": {ProjectID: p.ID, Folder: "shop", Agents: []core.Agent{core.Claude}},
		"missing folder":  {ProjectID: p.ID, Folder: filepath.Join(dir, "gone"), Agents: []core.Agent{core.Claude}},
		"no agent":        {ProjectID: p.ID, Folder: dir},
		"unknown agent":   {ProjectID: p.ID, Folder: dir, Agents: []core.Agent{"cursor"}},
		"unknown project": {ProjectID: "nope", Folder: dir, Agents: []core.Agent{core.Claude}},
	} {
		if _, err := c.AddRole(t.Context(), n); err == nil {
			t.Errorf("%s: want an error, got nil", name)
		}
	}
}

func TestRoleByFolder_FindsTheNearestParentWithAMailbox(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Frontend")
	sub := filepath.Join(r.Folder, "src", "pages")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := c.RoleByFolder(t.Context(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != r.ID {
		t.Errorf("want role %s, got %s", r.ID, got.ID)
	}
	if _, err := c.RoleByFolder(t.Context(), t.TempDir()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want ErrNotFound for a folder without a mailbox, got %v", err)
	}
}

func TestSetRole_RefusesAnAgentTheRoleDoesNotHave(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	r := addRole(t, c, "Frontend")
	r.DefaultAgent = core.Codex
	if err := c.SetRole(t.Context(), r); err == nil {
		t.Error("want an error for codex on a claude-only role, got nil")
	}
}

func TestSetRole_ForgetsTheConfigFolderWithItsAgent(t *testing.T) {
	t.Parallel()
	c := open(t, t.TempDir())
	p, err := c.AddProject(t.Context(), "Shop", "")
	if err != nil {
		t.Fatal(err)
	}
	add := core.NewRole{ProjectID: p.ID, Folder: t.TempDir(), Agents: []core.Agent{core.Claude, core.Codex}, Home: "work"}
	if _, err := c.AddRole(t.Context(), add); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a config folder without its full path: want ErrInvalid, got %v", err)
	}
	add.Home = "/u/.claude-work"
	r, err := c.AddRole(t.Context(), add)
	if err != nil {
		t.Fatal(err)
	}
	if r, err = c.Role(t.Context(), r.ID); err != nil || r.Home != add.Home {
		t.Fatalf("want the config folder kept, got %q %v", r.Home, err)
	}
	r.DefaultAgent = core.Codex
	if err := c.SetRole(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if r, err = c.Role(t.Context(), r.ID); err != nil || r.Home != "" {
		t.Errorf("Codex must not start with a folder of Claude Code, got %q %v", r.Home, err)
	}
}
