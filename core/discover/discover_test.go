package discover_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/discover"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFolders_MergesBothAgentsAndSkipsDeletedFolders(t *testing.T) {
	t.Parallel()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	web, api := filepath.Join(home, "web"), filepath.Join(home, "api")
	for _, d := range []string{web, api} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := json.Marshal(map[string]any{"projects": map[string]any{web: map[string]any{}, filepath.Join(home, "gone"): map[string]any{}, home: map[string]any{}}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".claude.json"), string(cfg))
	sessions := filepath.Join(home, ".codex", "sessions", "2026", "12", "27")
	write(t, filepath.Join(sessions, "a.jsonl"), `{"type":"session_meta","payload":{"cwd":"`+web+`"}}`+"\n{}\n")
	write(t, filepath.Join(sessions, "b.jsonl"), `{"type":"session_meta","payload":{"cwd":"`+api+`"}}`)
	write(t, filepath.Join(sessions, "broken.jsonl"), "not json\n")

	got, err := discover.Folders(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 folders, got %+v", got)
	}
	if got[0].Path != api || !slices.Equal(got[0].Agents, []core.Agent{core.Codex}) {
		t.Errorf("want api with codex, got %+v", got[0])
	}
	if got[1].Path != web || !slices.Equal(got[1].Agents, []core.Agent{core.Claude, core.Codex}) {
		t.Errorf("want web with both agents, got %+v", got[1])
	}
}

func TestFolders_IsEmptyWhenNoAgentWasEverUsed(t *testing.T) {
	t.Parallel()
	got, err := discover.Folders(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("want no folders, got %+v", got)
	}
}

func TestHomes_NamesEveryConfigFolderNextToTheUsualOneOnce(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	odd := filepath.Join(t.TempDir(), "my claude")
	for _, dir := range []string{".claude", ".claude/inside", ".claude-work", ".claude-profiles/shop", ".claude-profiles/Work", ".ccs/instances/ali", "Library/Application Support/Claude-Home"} {
		write(t, filepath.Join(home, dir, ".claude.json"), "{}")
	}
	write(t, filepath.Join(odd, ".claude.json"), "{}")
	write(t, filepath.Join(home, ".codex", "browser", "sessions", "x"), "")
	write(t, filepath.Join(home, ".codex-work", "sessions", "x"), "")
	write(t, filepath.Join(home, ".claude-empty", "x"), "")
	write(t, filepath.Join(home, ".config", "claude", ".claude.json"), "{}")
	if err := os.Symlink(filepath.Join(home, ".claude-work"), filepath.Join(home, ".claude-same")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".zshrc"), `alias work='CLAUDE_CONFIG_DIR=~/.claude-work claude'
alias odd="CLAUDE_CONFIG_DIR='`+odd+`' claude"
export CLAUDE_CONFIG_DIR="$HOME/.claude"
alias gone="CLAUDE_CONFIG_DIR=$HOME/.claude-gone claude"
`)
	got := map[string]string{}
	for _, h := range discover.Homes(home) {
		if _, twice := got[h.Dir]; twice {
			t.Errorf("%s is listed twice", h.Dir)
		}
		got[h.Dir] = string(h.Agent) + " " + h.Name
	}
	want := map[string]string{
		filepath.Join(home, ".claude-work"):                            "claude ~/.claude-work", // two are called work
		filepath.Join(home, ".claude-profiles/Work"):                   "claude ~/.claude-profiles/Work",
		filepath.Join(home, ".claude-profiles/shop"):                   "claude shop",
		filepath.Join(home, ".ccs/instances/ali"):                      "claude ali",
		filepath.Join(home, "Library/Application Support/Claude-Home"): "claude Home",
		odd:                                   "claude my",
		filepath.Join(home, ".config/claude"): "claude ~/.config/claude",
		filepath.Join(home, ".codex-work"):    "codex work",
	}
	if !maps.Equal(got, want) {
		t.Errorf("want %q\ngot %q", want, got)
	}
}

func TestFolders_SaysWhichClaudesUsedAFolder(t *testing.T) {
	t.Parallel()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	web, api, work := filepath.Join(home, "web"), filepath.Join(home, "api"), filepath.Join(home, ".claude-work")
	write(t, filepath.Join(web, "x"), "")
	write(t, filepath.Join(api, "x"), "")
	write(t, filepath.Join(home, ".claude.json"), `{"projects":{"`+web+`":{}}}`)
	write(t, filepath.Join(work, ".claude.json"), `{"projects":{"`+web+`":{},"`+api+`":{}}}`)
	write(t, filepath.Join(home, ".claude-broken", ".claude.json"), "not json")

	got, err := discover.Folders(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want each folder once, got %+v", got)
	}
	if h := got[0].Homes[core.Claude]; got[0].Path != api || !slices.Equal(h, []string{work}) {
		t.Errorf("want api from the Claude for work only, got %+v", got[0])
	}
	if h := got[1].Homes[core.Claude]; got[1].Path != web || !slices.Equal(h, []string{"", work}) {
		t.Errorf("want web from both Claudes, got %+v", got[1])
	}
}
