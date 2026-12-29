package agent

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
)

//go:embed skill/SKILL.md
var skillText string

// Installer puts the MCP server, the hooks and the skill of Kandoo into the
// folder of a role, and nowhere else.
type Installer struct {
	Command string // the kandoo command
	Dir     string // the data folder it should talk to
	// Homes lists the config folders of an agent next to its usual one.
	Homes func(core.Agent) []string
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (i Installer) hookCommand(a core.Agent, wait bool) string {
	cmd := quote(i.Command) + " -dir " + quote(i.Dir) + " hook " + string(a)
	if wait {
		cmd += " wait"
	}
	return cmd
}

// Install sets a role up for each of its agents. Doing it again brings an older
// setup up to date, except for the skill, which only InstallSkill replaces.
func (i Installer) Install(ctx context.Context, r core.Role) error {
	var errs []error
	for _, a := range r.Agents {
		path := skillPath(r, a)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			errs = append(errs, writeFile(path, []byte(skillText)))
		}
		switch a {
		case core.Claude:
			errs = append(errs, i.claudeHooks(r), i.claudeMCP(ctx, r))
		case core.Codex:
			errs = append(errs, i.codexHooks(r), i.codexMCP(r))
		}
	}
	return errors.Join(append(errs, exclude(ctx, r))...)
}

// Uninstall takes everything out again and leaves the rest of each file alone.
func (i Installer) Uninstall(ctx context.Context, r core.Role) error {
	var errs []error
	for _, a := range r.Agents {
		dir := filepath.Dir(skillPath(r, a))
		errs = append(errs, os.RemoveAll(dir))
		os.Remove(filepath.Dir(dir)) // only goes when it is empty
		switch a {
		case core.Claude:
			errs = append(errs, setHooks(claudeSettings(r), a, nil), i.removeClaudeMCP(ctx, r))
		case core.Codex:
			errs = append(errs, setHooks(codexHookFile(r), a, nil), setBlock(codexConfig(r), ""))
		}
	}
	return errors.Join(errs...)
}

func skillPath(r core.Role, a core.Agent) string {
	home := ".claude"
	if a == core.Codex {
		home = ".agents"
	}
	return filepath.Join(r.Folder, home, "skills", "kandoo", "SKILL.md")
}

// SkillChange compares the installed skill with the one of this version. The
// user sees both before it is replaced.
func (i Installer) SkillChange(r core.Role) (old, new string, changed bool, err error) {
	for _, a := range r.Agents {
		have, err := os.ReadFile(skillPath(r, a))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", "", false, err
		}
		if string(have) != skillText {
			return string(have), skillText, true, nil
		}
	}
	return skillText, skillText, false, nil
}

func (i Installer) InstallSkill(r core.Role) error {
	for _, a := range r.Agents {
		if err := writeFile(skillPath(r, a), []byte(skillText)); err != nil {
			return err
		}
	}
	return nil
}

type hookEntry struct {
	event string
	hook  map[string]any
}

func claudeSettings(r core.Role) string {
	return filepath.Join(r.Folder, ".claude", "settings.local.json")
}
func codexHookFile(r core.Role) string { return filepath.Join(r.Folder, ".codex", "hooks.json") }
func codexConfig(r core.Role) string   { return filepath.Join(r.Folder, ".codex", "config.toml") }

func (i Installer) claudeHooks(r core.Role) error {
	now := map[string]any{"type": "command", "command": i.hookCommand(core.Claude, false), "timeout": 5}
	// A week: an idle session may stay open over a weekend.
	later := map[string]any{"type": "command", "command": i.hookCommand(core.Claude, true), "asyncRewake": true, "timeout": 7 * 24 * 3600}
	// This one waits for a person as well, beside the window it can answer.
	ask := map[string]any{"type": "command", "command": i.hookCommand(core.Claude, false), "timeout": 7 * 24 * 3600}
	return setHooks(claudeSettings(r), core.Claude, []hookEntry{
		{"SessionStart", now}, {"SessionStart", later}, {"UserPromptSubmit", now}, {"PostToolUse", now}, {"PostToolUseFailure", now}, {"PermissionRequest", ask}, {"Stop", later}, {"SessionEnd", now},
	})
}

func (i Installer) codexHooks(r core.Role) error {
	now := map[string]any{"type": "command", "command": i.hookCommand(core.Codex, false), "timeout": 5}
	end := map[string]any{"type": "command", "command": i.hookCommand(core.Codex, false), "timeout": 3} // Codex allows no more
	return setHooks(codexHookFile(r), core.Codex, []hookEntry{
		{"SessionStart", now}, {"UserPromptSubmit", now}, {"PostToolUse", now}, {"Stop", now}, {"SessionEnd", end},
	})
}

// setHooks replaces the hooks of Kandoo in a settings file and keeps all others.
func setHooks(path string, a core.Agent, entries []hookEntry) error {
	raw, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	if missing && len(entries) == 0 {
		return nil
	}
	file := map[string]json.RawMessage{}
	hooks := map[string][]map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &file); err != nil {
			return fmt.Errorf("%s is not valid JSON, Kandoo left it as it is: %w", path, err)
		}
		if h, ok := file["hooks"]; ok {
			if err := json.Unmarshal(h, &hooks); err != nil {
				return fmt.Errorf("hooks in %s have an unknown form, Kandoo left them as they are: %w", path, err)
			}
		}
	}
	for event, groups := range hooks {
		groups = slices.DeleteFunc(groups, func(g map[string]any) bool { return ours(g, a) })
		if len(groups) == 0 {
			delete(hooks, event)
			continue
		}
		hooks[event] = groups
	}
	for _, e := range entries {
		hooks[e.event] = append(hooks[e.event], map[string]any{"hooks": []any{e.hook}})
	}
	delete(file, "hooks")
	if len(hooks) > 0 {
		h, err := marshal(hooks)
		if err != nil {
			return err
		}
		file["hooks"] = h
	}
	if len(file) == 0 {
		return os.Remove(path)
	}
	out, err := marshal(file)
	if err != nil {
		return err
	}
	return writeFile(path, out)
}

// marshal keeps < and & readable; the file belongs to the user.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(v)
	return b.Bytes(), err
}

func ours(group map[string]any, a core.Agent) bool {
	list, _ := group["hooks"].([]any)
	for _, h := range list {
		m, _ := h.(map[string]any)
		cmd, _ := m["command"].(string)
		if strings.Contains(cmd, "kandoo'") && strings.Contains(cmd, " hook "+string(a)) {
			return true
		}
	}
	return false
}

// claudeMCP goes through Claude's own command: ~/.claude.json is written by
// every open session, and only Claude knows how to share it. Each config folder
// has a list of its own, and the user may open the role with any of them.
func (i Installer) claudeMCP(ctx context.Context, r core.Role) error {
	if err := i.removeClaudeMCP(ctx, r); err != nil {
		return err
	}
	var errs []error
	for _, home := range i.claudeHomes() {
		errs = append(errs, runIn(ctx, r.Folder, core.Claude, home, "mcp", "add", "--scope", "local", "kandoo", "--", i.Command, "-dir", i.Dir, "mcp"))
	}
	return errors.Join(errs...)
}

func (i Installer) removeClaudeMCP(ctx context.Context, r core.Role) error {
	var errs []error
	for _, home := range i.claudeHomes() {
		err := runIn(ctx, r.Folder, core.Claude, home, "mcp", "remove", "--scope", "local", "kandoo")
		if _, failed := errors.AsType[*exec.ExitError](err); !failed { // it was not there
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (i Installer) claudeHomes() []string {
	if i.Homes == nil {
		return []string{""}
	}
	return append([]string{""}, i.Homes(core.Claude)...)
}

const blockStart, blockEnd = "# kandoo: begin, written by the Kandoo app\n", "# kandoo: end\n"

func (i Installer) codexMCP(r core.Role) error {
	arg := func(s string) string { b, _ := json.Marshal(s); return string(b) } // a TOML basic string takes the same escapes
	return setBlock(codexConfig(r), "[mcp_servers.kandoo]\ncommand = "+arg(i.Command)+"\nargs = [\"-dir\", "+arg(i.Dir)+", \"mcp\"]\n")
}

// setBlock replaces the marked part at the end of a TOML file.
func setBlock(path, text string) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && text == "" {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s := string(raw)
	if start := strings.Index(s, blockStart); start >= 0 {
		end := strings.Index(s[start:], blockEnd)
		if end < 0 {
			return fmt.Errorf("%s has a broken Kandoo block, Kandoo left it as it is", path)
		}
		s = strings.TrimSuffix(s[:start], "\n") + s[start+end+len(blockEnd):]
	}
	if text != "" {
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		if s != "" {
			s += "\n"
		}
		s += blockStart + text + blockEnd
	}
	if s == "" {
		return os.Remove(path)
	}
	return writeFile(path, []byte(s))
}

// writeFile replaces a file in one step, so that no agent reads half of it.
func writeFile(path string, data []byte) error {
	// A settings file may be a link into a dotfiles folder.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".kandoo-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails after the rename, as it should
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// exclude keeps what is installed out of the user's commits. It holds paths of
// this one computer.
func exclude(ctx context.Context, r core.Role) error {
	git := func(args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "git", append([]string{"-C", r.Folder, "rev-parse"}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	file, err := git("--path-format=absolute", "--git-path", "info/exclude")
	if err != nil {
		return nil // no repository
	}
	prefix, err := git("--show-prefix")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	have := strings.Split(string(raw), "\n")
	paths := map[core.Agent][]string{
		core.Claude: {".claude/settings.local.json", ".claude/skills/kandoo/"},
		core.Codex:  {".codex/hooks.json", ".codex/config.toml", ".agents/skills/kandoo/"},
	}
	text := string(raw)
	for _, a := range r.Agents {
		for _, p := range paths[a] {
			line := "/" + prefix + p
			if slices.Contains(have, line) {
				continue
			}
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += line + "\n"
		}
	}
	if text == string(raw) {
		return nil
	}
	return writeFile(file, []byte(text))
}

// runIn runs the command of an agent with one of its config folders.
func runIn(ctx context.Context, dir string, a core.Agent, home string, args ...string) error {
	name := string(a)
	path, err := Find(name)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	// claude is a node script for some, and node lies next to it.
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(path)+":"+os.Getenv("PATH"))
	if home != "" {
		cmd.Env = append(cmd.Env, a.HomeVar()+"="+home)
		name += " in " + home
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args[:min(2, len(args))], " "), err, bytes.TrimSpace(out))
	}
	return nil
}

var found sync.Map

// Find looks for a program the way the user's terminal does. An app that is
// started from the Dock has only the PATH of the system.
func Find(name string) (string, error) {
	if p, ok := found.Load(name); ok {
		return p.(string), nil
	}
	p, err := exec.LookPath(name)
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(ctx, "/bin/zsh", "-ilc", "whence -p "+name).Output()
		lines := strings.Fields(string(out)) // a talkative .zshrc comes first
		if len(lines) == 0 || !filepath.IsAbs(lines[len(lines)-1]) {
			return "", fmt.Errorf("%s was not found on this computer", name)
		}
		p = lines[len(lines)-1]
	}
	found.Store(name, p)
	return p, nil
}
