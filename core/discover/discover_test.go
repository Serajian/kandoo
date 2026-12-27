package discover_test

import (
	"encoding/json"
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
