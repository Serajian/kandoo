package agent

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Serajian/kandoo/core"
)

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func TestCommands_FindsTheLockedOnesOfTheUserAndOfTheirPlugins(t *testing.T) {
	t.Parallel()
	const locked = "---\nname: other\ndescription: \"Does it: well\"\ndisable-model-invocation: true\n---\nText"
	home := fstest.MapFS{
		"skills/mine/SKILL.md":                       file(locked),
		"skills/open/SKILL.md":                       file("---\ndescription: everybody\n---\ndisable-model-invocation: true"),
		"skills/hidden/SKILL.md":                     file("---\ndisable-model-invocation: true\nuser-invocable: false\n---\n"),
		"skills/broken/SKILL.md":                     file("---\ndisable-model-invocation: true\n"),
		"skills/two words/SKILL.md":                  file(locked),
		"commands/note.md":                           file("---\ndescription: >\n  Long\n  words\ndisable-model-invocation: true\n---\n"),
		"skills/flow-dir/.claude-plugin/plugin.json": file(`{"name":"flow"}`),
		"skills/flow-dir/skills/merge/SKILL.md":      file(locked),
		"settings.json":                              file(`{"enabledPlugins":{"on@shop":true,"off@shop":false}}`),
		"plugins/installed_plugins.json":             file(`{"plugins":{"on@shop":[{"scope":"user","installPath":"/p/on"}],"off@shop":[{"scope":"user","installPath":"/p/off"}],"part@shop":[{"scope":"project","installPath":"/p/part"}]}}`),
	}
	plugin := func(string) fs.FS { return fstest.MapFS{"skills/go/SKILL.md": file(locked)} }
	want := []Command{
		{Name: "/mine", Note: "Does it: well"}, {Name: "/note", Note: "Long words"},
		{Name: "/flow:merge", Note: "Does it: well", From: "flow", Serious: true}, {Name: "/on:go", Note: "Does it: well", From: "on"},
	}
	if got := Commands(home, plugin); !slices.Equal(got, want) {
		t.Errorf("want %+v\ngot  %+v", want, got)
	}
	if got := Commands(fstest.MapFS{}, plugin); len(got) != 0 {
		t.Errorf("without a folder: want none, got %+v", got)
	}
}

func TestSerious_KnowsWhatLeavesTheComputer(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{"/devflow:merge": true, "/cpm": true, "/x:CPMT": true, "/tag": true, "/a:deploy": true, "/devflow:auto": true, "/devflow:task": false, "/tagmsg": false, "/merge:look": false} {
		if got := Serious(name); got != want {
			t.Errorf("%s: want %v, got %v", name, want, got)
		}
	}
}

// The line goes through the shell that Kandoo uses, with a claude that only
// writes down what it was given.
func TestCommandLine_GivesTheShellNothingToRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	folder := filepath.Join(dir, "it's $(touch folder)")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\nprintf '%s\\n' \"$#\" \"$1\" \"$KANDOO_RUN\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, words := range []string{
		"; touch hacked", "$(touch hacked)", "`touch hacked`", "' ; touch hacked ; '", "'\\'' && touch hacked", "\" | touch hacked", "\\' & touch hacked #", "!! !touch * ~ > hacked", "=ls {a,b} می‌شود",
	} {
		text := "/flow:task " + words
		cmd := exec.Command("/bin/zsh", "-fc", commandLine(core.Role{Folder: folder}, Run{ID: "r'1; touch hacked", Command: text}))
		cmd.Env, cmd.Dir = []string{"PATH=" + dir + ":/usr/bin:/bin"}, dir
		out, err := cmd.CombinedOutput()
		if want := "1\n" + text + "\nr'1; touch hacked\n"; err != nil || string(out) != want {
			t.Errorf("want %q, got %q, %v", want, out, err)
		}
	}
	for _, c := range []struct {
		run  Run
		want string
	}{{Run{Phone: true, Command: "/flow:task"}, "2\n--no-chrome\n\n"}, {Run{Phone: true}, "1\n--no-chrome\n\n"}, {Run{}, "0\n\n\n"}} {
		cmd := exec.Command("/bin/zsh", "-fc", commandLine(core.Role{Folder: folder}, c.run))
		cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != c.want {
			t.Errorf("%+v: want %q, got %q, %v", c.run, c.want, out, err)
		}
	}
	for _, d := range []string{dir, folder} {
		if left, _ := filepath.Glob(filepath.Join(d, "*")); slices.ContainsFunc(left, func(p string) bool { return strings.HasSuffix(p, "hacked") || strings.HasSuffix(p, "folder") }) {
			t.Errorf("something else was run: %q", left)
		}
	}
}
