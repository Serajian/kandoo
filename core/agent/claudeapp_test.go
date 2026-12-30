package agent

import (
	"fmt"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Serajian/kandoo/core"
)

func appID36(n int) string { return fmt.Sprintf("local_00000000-0000-0000-0000-%012d", n) }

func TestClaudeAppFindsTheSessionOfARole(t *testing.T) {
	t.Parallel()
	file := func(n int, cli, folder string, active int, more string) *fstest.MapFile {
		return &fstest.MapFile{Data: fmt.Appendf(nil, `{"sessionId":%q,"cliSessionId":%q,"cwd":%q,"lastActivityAt":%d%s}`, appID36(n), cli, folder, active, more)}
	}
	files := fstest.MapFS{
		"a/o/local_1.json":   file(1, "one", "/work/shop", 10, ""),
		"a/o/local_2.json":   file(2, "two", "/work/shop", 20, ""),
		"a/o/local_3.json":   file(3, "three", "/work/shop", 30, `,"isArchived":true`),
		"a/o/local_4.json":   file(4, "four", "/work/shop", 40, `,"spawnedFrom":{"sessionId":"x"}`),
		"a/o/local_5.json":   file(5, "five", "/work/child", 50, `,"spawnedFrom":{"sessionId":"x"}`),
		"a/o/local_6.json":   {Data: []byte(`["a list"]`)},
		"a/o/local_7.json":   {Data: []byte(`{"sessionId":"local_x -a Terminal","cwd":"/work/bad"}`)},
		"a/o/deleted_8.json": file(8, "eight", "/work/gone", 80, ""),
	}
	c := NewClaudeApp(files)
	role := func(folder string) core.Role { return core.Role{Folder: folder, DefaultAgent: core.Claude} }
	codex, far, other := role("/work/shop"), role("/work/shop"), role("/work/shop")
	codex.DefaultAgent, far.DeviceID, other.Home = core.Codex, "mac2", "/Users/x/.claude-work"
	for name, x := range map[string]struct {
		role   core.Role
		prefer []string
		want   string
	}{
		"the one used last, no archived one and none that a session started": {role("/work/shop"), nil, appID36(2)},
		"the preferred one": {role("/work/shop"), []string{"", "gone", "one"}, appID36(1)},
		"one that a session started when it is the only": {role("/work/child"), nil, appID36(5)},
		"none in another folder":                         {role("/work"), nil, ""},
		"none with a strange id":                         {role("/work/bad"), nil, ""},
		"none that was deleted":                          {role("/work/gone"), nil, ""},
		"none for Codex":                                 {codex, nil, ""},
		"none for a role of another Mac":                 {far, nil, ""},
		"none for another account":                       {other, nil, ""},
	} {
		if got := c.Sessions().Find(x.role, x.prefer...); got != x.want {
			t.Errorf("%s: want %q, got %q", name, x.want, got)
		}
	}

	files["a/o/local_1.json"] = file(1, "one", "/work/shop", 90, "")
	files["a/o/local_1.json"].ModTime = time.Unix(1, 0)
	if got := c.Sessions().Find(role("/work/shop")); got != appID36(1) {
		t.Errorf("after a file changed: want %q, got %q", appID36(1), got)
	}
	if got := NewClaudeApp(fstest.MapFS{}).Sessions().Find(role("/work/shop")); got != "" {
		t.Errorf("without the app: want none, got %q", got)
	}
}

func TestServerTellsWhichSessionIsDeaf(t *testing.T) {
	t.Parallel()
	s := NewServer(nil)
	s.born = time.Now().Add(-time.Hour)
	s.waiting["listens"] = &waiter{}
	idle := func(id string) core.Session {
		return core.Session{ID: id, Agent: core.Claude, LastActive: time.Now().Add(-time.Hour)}
	}
	busy, fresh, codex := idle("x"), idle("x"), idle("x")
	busy.Busy, fresh.LastActive, codex.Agent = true, time.Now(), core.Codex
	for name, x := range map[string]struct {
		session core.Session
		want    bool
	}{
		"nothing waits for it":         {idle("x"), true},
		"its hook waits":               {idle("listens"), false},
		"it works":                     {busy, false},
		"its turn ended this moment":   {fresh, false},
		"Codex takes work another way": {codex, false},
	} {
		if got := s.Deaf(x.session); got != x.want {
			t.Errorf("%s: want %v, got %v", name, x.want, got)
		}
	}
	s.born = time.Now()
	if s.Deaf(idle("x")) {
		t.Error("right after the start the hooks are not back yet: want not deaf")
	}
}
