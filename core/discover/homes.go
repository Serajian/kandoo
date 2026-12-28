package discover

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Serajian/kandoo/core"
)

// Home is one more config folder of an agent. Whoever runs several Claudes on
// one computer has one for each, with its own sign-in and its own projects.
type Home struct {
	Agent core.Agent
	Dir   string
	Name  string // what tells it from the others
}

// Where the tools that keep several accounts put them, below the user's home.
// The file at the end shows that the folder was really used.
var homePlaces = map[core.Agent][]string{
	core.Claude: {
		".*[cC]laude*/.claude.json", ".*[cC]laude*/*/.claude.json", ".*[cC]laude*/*/*/.claude.json",
		".config/*[cC]laude*/.claude.json", ".config/*[cC]laude*/*/.claude.json", ".ccs/instances/*/.claude.json",
		"Library/Application Support/*[cC]laude*/.claude.json", "Library/Application Support/*[cC]laude*/*/.claude.json",
	},
	core.Codex: {".*[cC]odex*/sessions", ".*[cC]odex*/*/sessions", ".config/*[cC]odex*/sessions", ".config/*[cC]odex*/*/sessions"},
}

// An alias or an export in a start-up file of the shell can name any folder.
var (
	shellFiles = []string{".zshenv", ".zprofile", ".zshrc", ".zlogin", ".zsh_aliases", ".aliases", ".profile", ".bash_profile", ".bashrc", ".bash_aliases"}
	shellHome  = regexp.MustCompile(`\b(CLAUDE_CONFIG_DIR|CODEX_HOME)=(?:"([^"\n]+)"|'([^'\n]+)'|((?:\\.|[^\s\\"';&|)])+))`)
)

// Homes lists the config folders next to the usual one of each agent.
func Homes(home string) []Home {
	var out []Home
	seen := map[string]bool{}
	for _, a := range []core.Agent{core.Claude, core.Codex} {
		seen[real(filepath.Join(home, "."+string(a)))] = true
	}
	add := func(a core.Agent, dir string) {
		if key := real(dir); !seen[key] {
			seen[key] = true
			out = append(out, Home{Agent: a, Dir: dir, Name: homeName(home, dir)})
		}
	}
	// The shell first: when a folder has two names, the user goes by this one.
	for _, name := range shellFiles {
		raw, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			continue
		}
		for _, m := range shellHome.FindAllStringSubmatch(string(raw), -1) {
			a, mark := core.Claude, ".claude.json"
			if m[1] == core.Codex.HomeVar() {
				a, mark = core.Codex, "sessions"
			}
			dir := shellPath(home, m[2]+m[3]+strings.ReplaceAll(m[4], `\`, ""))
			if _, err := os.Stat(filepath.Join(dir, mark)); err == nil && filepath.IsAbs(dir) {
				add(a, dir)
			}
		}
	}
	for _, a := range []core.Agent{core.Claude, core.Codex} {
		for _, p := range homePlaces[a] {
			found, _ := fs.Glob(os.DirFS(home), p) // it only complains about the pattern
			for _, f := range found {
				if strings.HasPrefix(f, "."+string(a)+"/") {
					continue // the usual folder keeps things of its own in there
				}
				add(a, filepath.Join(home, filepath.Dir(f)))
			}
		}
	}
	for i, h := range out {
		if slices.ContainsFunc(out, func(o Home) bool {
			return o != h && o.Agent == h.Agent && strings.EqualFold(homeName(home, o.Dir), h.Name)
		}) {
			out[i].Name = short(home, h.Dir)
		}
	}
	return out
}

func real(dir string) string {
	if p, err := filepath.EvalSymlinks(dir); err == nil {
		return p
	}
	return dir
}

func shellPath(home, p string) string {
	for _, h := range []string{"~", "$HOME", "${HOME}"} {
		if rest, ok := strings.CutPrefix(p, h+"/"); ok {
			p = filepath.Join(home, rest)
		}
	}
	return filepath.Clean(p)
}

var agentWord = regexp.MustCompile(`(?i)^[._-]*(?:claude|codex)?[._ -]*|[._ -]+(?:claude|codex)$`)

// homeName is "work" for ~/.claude-work and for ~/.claude-profiles/work.
func homeName(home, dir string) string {
	for d := dir; d != home && d != filepath.Join(home, ".config") && d != filepath.Dir(d); d = filepath.Dir(d) {
		if name := agentWord.ReplaceAllString(filepath.Base(d), ""); name != "" {
			return name
		}
	}
	return short(home, dir)
}

func short(home, dir string) string {
	if rest, ok := strings.CutPrefix(dir, home+"/"); ok {
		return "~/" + rest
	}
	return dir
}
