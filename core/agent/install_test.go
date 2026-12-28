package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := writeFile(path, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

// fakeClaude stands in for the real command, which would write to the user's
// own settings. It logs how it was called.
func fakeClaude(t *testing.T) (log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	script := filepath.Join(dir, "claude")
	write(t, script, "#!/bin/sh\necho \"$CLAUDE_CONFIG_DIR$PWD $@\" >> "+quote(log)+"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	found.Store("claude", script)
	t.Cleanup(func() { found.Delete("claude") })
	return log
}

func TestInstall_KeepsTheUsersOwnSettingsAndUninstallRestoresThem(t *testing.T) {
	log := fakeClaude(t)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", folder).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	role := core.Role{ID: "r", Folder: folder, Agents: []core.Agent{core.Claude, core.Codex}}
	settings, config := claudeSettings(role), codexConfig(role)
	const mySettings = `{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "command": "say done && exit",
            "type": "command"
          }
        ]
      }
    ]
  },
  "permissions": {
    "allow": [
      "Bash(go test:*)"
    ]
  }
}
`
	const myConfig = "model = \"gpt\"\n\n[mcp_servers.other]\ncommand = \"x\"\n"
	write(t, settings, mySettings)
	write(t, config, myConfig)

	i := Installer{Command: "/Apps/My Kandoo/kandoo", Dir: "/data dir"}
	for range 2 { // the second time must change nothing
		if err := i.Install(context.Background(), role); err != nil {
			t.Fatal(err)
		}
	}
	got := read(t, settings)
	if n := strings.Count(got, "hook claude wait"); n != 2 {
		t.Errorf("want one wait hook each for SessionStart and Stop, got %d in %s", n, got)
	}
	if !strings.Contains(got, "say done && exit") || !strings.Contains(got, "Bash(go test:*)") {
		t.Errorf("want the user's own settings kept, got %s", got)
	}
	if got := read(t, config); !strings.HasPrefix(got, myConfig) || strings.Count(got, "[mcp_servers.kandoo]") != 1 {
		t.Errorf("want the user's config with one Kandoo block, got %s", got)
	}
	if got := read(t, log); !strings.Contains(got, folder+" mcp add --scope local kandoo -- /Apps/My Kandoo/kandoo -dir /data dir mcp") {
		t.Errorf("want the MCP server added for this folder, got %s", got)
	}
	status, err := exec.Command("git", "-C", folder, "status", "--porcelain", "-uall").Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 0 {
		t.Errorf("want nothing for git to commit, got %s", status)
	}

	if err := i.Uninstall(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	if got := read(t, settings); got != mySettings {
		t.Errorf("settings after uninstall: want %s, got %s", mySettings, got)
	}
	if got := read(t, config); got != myConfig {
		t.Errorf("config after uninstall: want %q, got %q", myConfig, got)
	}
	if _, err := os.Stat(filepath.Dir(skillPath(role, core.Claude))); !os.IsNotExist(err) {
		t.Errorf("want the skill gone, got %v", err)
	}
}

func TestInstall_LeavesABrokenSettingsFileAlone(t *testing.T) {
	fakeClaude(t)
	role := core.Role{ID: "r", Folder: t.TempDir(), Agents: []core.Agent{core.Claude}}
	const broken = `{"permissions": `
	write(t, claudeSettings(role), broken)
	if err := (Installer{Command: "/kandoo", Dir: "/d"}).Install(context.Background(), role); err == nil {
		t.Error("want an error for invalid JSON, got nil")
	}
	if got := read(t, claudeSettings(role)); got != broken {
		t.Errorf("want the file untouched, got %q", got)
	}
}

func TestSkillChange_ShowsANewVersionBeforeItIsInstalled(t *testing.T) {
	t.Parallel()
	role := core.Role{ID: "r", Folder: t.TempDir(), Agents: []core.Agent{core.Codex}}
	i := Installer{Command: "/kandoo", Dir: "/d"}
	write(t, skillPath(role, core.Codex), "an older skill")
	if err := i.Install(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	old, _, changed, err := i.SkillChange(role)
	if err != nil {
		t.Fatal(err)
	}
	if !changed || old != "an older skill" {
		t.Fatalf("want the old skill still in place, got %v %q", changed, old)
	}
	if err := i.InstallSkill(role); err != nil {
		t.Fatal(err)
	}
	if _, _, changed, _ = i.SkillChange(role); changed {
		t.Error("want no change left after the install")
	}
}

func TestInstall_AddsTheToolsToEveryClaudeOfTheUser(t *testing.T) {
	log := fakeClaude(t)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	role := core.Role{ID: "r", Folder: folder, Agents: []core.Agent{core.Claude}}
	i := Installer{Command: "/kandoo", Dir: "/d", Homes: func(core.Agent) []string { return []string{"/my claude"} }}
	if err := i.Install(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	if err := i.Uninstall(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	got := read(t, log)
	for _, home := range []string{"", "/my claude"} {
		for _, did := range []string{"add", "remove"} {
			if !strings.Contains("\n"+got, "\n"+home+folder+" mcp "+did+" --scope local kandoo") {
				t.Errorf("want mcp %s with the config folder %q, got %s", did, home, got)
			}
		}
	}
}

func TestSetHome_QuotesTheFolderForTheShell(t *testing.T) {
	t.Parallel()
	for home, want := range map[string]string{"": "claude", "/it's $HOME": "/it's $HOME claude"} {
		out, err := exec.Command("/bin/zsh", "-fc", setHome(core.Claude, home)+`echo ${CLAUDE_CONFIG_DIR:+$CLAUDE_CONFIG_DIR }claude`).Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Errorf("home %q: want %q, got %q", home, want, got)
		}
	}
}
