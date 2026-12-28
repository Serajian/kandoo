// Package discover finds the folders Claude Code and Codex have worked in. It
// only lists them: a folder gets a mailbox when the user picks it.
package discover

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Serajian/kandoo/core"
)

type Folder struct {
	Path   string
	Agents []core.Agent
	Homes  map[core.Agent][]string // the config folders it was used with, "" for the usual one
}

// Folders lists the folders under home that still exist, sorted by path.
func Folders(home string) ([]Folder, error) {
	found := map[string]Folder{}
	add := func(paths []string, a core.Agent, dir string) {
		for _, p := range paths {
			real, err := filepath.EvalSymlinks(p)
			if err != nil || real == home || !filepath.IsAbs(real) {
				continue // deleted since, or the home folder itself
			}
			if info, err := os.Stat(real); err != nil || !info.IsDir() {
				continue
			}
			f := found[real]
			f.Path = real
			if !slices.Contains(f.Agents, a) {
				f.Agents = append(f.Agents, a)
			}
			if f.Homes == nil {
				f.Homes = map[core.Agent][]string{}
			}
			if !slices.Contains(f.Homes[a], dir) {
				f.Homes[a] = append(f.Homes[a], dir)
			}
			found[real] = f
		}
	}
	claude, err := claudeFolders(filepath.Join(home, ".claude.json"))
	if err != nil {
		return nil, fmt.Errorf("claude code projects: %w", err)
	}
	add(claude, core.Claude, "")
	codex, err := codexFolders(filepath.Join(home, ".codex", "sessions"))
	if err != nil {
		return nil, fmt.Errorf("codex projects: %w", err)
	}
	homes := Homes(home)
	for _, h := range homes {
		if h.Agent == core.Claude {
			// Not worth hiding all the others for.
			paths, _ := claudeFolders(filepath.Join(h.Dir, ".claude.json"))
			add(paths, core.Claude, h.Dir)
		}
	}
	add(codex, core.Codex, "")
	for _, h := range homes {
		if h.Agent == core.Codex {
			paths, _ := codexFolders(filepath.Join(h.Dir, "sessions"))
			add(paths, core.Codex, h.Dir)
		}
	}

	out := make([]Folder, 0, len(found))
	for _, f := range found {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Folder) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func claudeFolders(file string) ([]string, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Projects map[string]json.RawMessage `json:"projects"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(cfg.Projects))
	for p := range cfg.Projects {
		out = append(out, p)
	}
	return out, nil
}

// codexFolders reads the first line of every session file: it names the folder.
func codexFolders(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		if cwd := sessionFolder(path); cwd != "" && !slices.Contains(out, cwd) {
			out = append(out, cwd)
		}
		return nil
	})
	return out, err
}

// sessionFolder returns "" for a file it cannot read: one broken session must
// not hide every other project.
func sessionFolder(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return ""
	}
	var meta struct {
		Payload struct {
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &meta) != nil {
		return ""
	}
	return meta.Payload.Cwd
}
