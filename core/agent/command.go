package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
)

// Some commands of Claude Code are locked: only a person can start them, by
// typing them as a message. Kandoo lets the user do that from elsewhere, with a
// new session that has the command as its first message.

// Command is a locked command of the user.
type Command struct {
	Name    string // as it is typed, with its slash
	Note    string // what it says about itself
	From    string // the plugin it belongs to
	Serious bool   // what it does can leave this computer, so it always asks twice
}

// Serious says whether a command by its name ends in a merge, a tag or a release.
func Serious(name string) bool {
	switch strings.ToLower(name[strings.LastIndexAny(name, "/:")+1:]) {
	case "merge", "cpm", "cpmt", "tag", "deploy", "auto":
		return true
	}
	return false
}

// Commands lists the locked commands in a config folder of Claude Code, those
// of its plugins included. The folder of a plugin may be anywhere.
// shortcut: commands that one project alone has are left out, the list of the
// user is one for all; read .claude of the role when somebody misses them.
func Commands(claude fs.FS, plugin func(dir string) fs.FS) []Command {
	out := locked(claude, "")
	manifests, _ := fs.Glob(claude, "skills/*/.claude-plugin/plugin.json") // it only complains about the pattern
	for _, m := range manifests {
		var about struct{ Name string }
		dir := path.Dir(path.Dir(m))
		readJSON(claude, m, &about)
		if sub, err := fs.Sub(claude, dir); err == nil {
			out = append(out, locked(sub, cmp.Or(about.Name, path.Base(dir)))...)
		}
	}
	var installed struct {
		Plugins map[string][]struct{ Scope, InstallPath string }
	}
	var settings struct{ EnabledPlugins map[string]bool }
	readJSON(claude, "plugins/installed_plugins.json", &installed)
	readJSON(claude, "settings.json", &settings)
	for id, all := range installed.Plugins {
		name, _, _ := strings.Cut(id, "@")
		for _, p := range all {
			if p.Scope == "user" && settings.EnabledPlugins[id] {
				out = append(out, locked(plugin(p.InstallPath), name)...)
			}
		}
	}
	slices.SortFunc(out, func(a, b Command) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.Name, b.Name)) })
	return slices.CompactFunc(out, func(a, b Command) bool { return a.Name == b.Name })
}

// readJSON leaves v as it is when there is no such file or it is broken.
func readJSON(fsys fs.FS, name string, v any) {
	if data, err := fs.ReadFile(fsys, name); err == nil {
		_ = json.Unmarshal(data, v)
	}
}

func locked(fsys fs.FS, plugin string) (out []Command) {
	skills, _ := fs.Glob(fsys, "skills/*/SKILL.md")
	files, _ := fs.Glob(fsys, "commands/*.md")
	for _, file := range slices.Concat(skills, files) {
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			continue
		}
		about := frontMatter(data)
		if about["disable-model-invocation"] != "true" || about["user-invocable"] == "false" {
			continue
		}
		name := strings.TrimSuffix(path.Base(file), ".md")
		if name == "SKILL" {
			name = path.Base(path.Dir(file))
		}
		if plugin != "" {
			name = plugin + ":" + name
		}
		// A name with a space in it could not be told from the words after it.
		if _, err := core.CommandNames("/" + name); err != nil || strings.ContainsAny(name, " \t") {
			continue
		}
		out = append(out, Command{Name: "/" + name, Note: about["description"], From: plugin, Serious: Serious("/" + name)})
	}
	return out
}

// frontMatter reads the simple values at the head of a Markdown file. It is no
// YAML reader on purpose: descriptions with a colon in them are common there,
// and Claude Code takes them.
func frontMatter(data []byte) map[string]string {
	out := map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, 1<<20)
	if !lines.Scan() || strings.TrimSpace(lines.Text()) != "---" {
		return out
	}
	last := ""
	for lines.Scan() {
		line := lines.Text()
		if strings.TrimSpace(line) == "---" {
			return out
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") { // a long value goes on
			out[last] = strings.TrimSpace(out[last] + " " + strings.TrimSpace(line))
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch {
		case strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">"):
			value = ""
		case len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0]:
			value = value[1 : len(value)-1]
		}
		last = strings.TrimSpace(key)
		out[last] = value
	}
	return map[string]string{} // it never ended
}

// RunVar tells the hooks of a session which command it was opened for.
const RunVar = "KANDOO_RUN"

// Run is a session that the user starts with a command.
type Run struct {
	ID      string // of the press of the button
	RoleID  string
	JobID   string // the task that goes to the session, or ""
	Command string // "" for a session that begins with nothing
	Phone   bool   // the user is not at the Mac
	at      time.Time
	arrived bool
	told    bool // the user does not want to hear that it is late
}

// claude starts without the browser, or it first asks about that in the terminal,
// where nobody may be. The user can still turn it on there with /chrome.
const claude = "claude --no-chrome"

// inSight is the start of a command that runs the agent inside Kandoo's own
// command, which shows the user in Kandoo what the terminal asks. Without that
// command the agent runs by itself.
func inSight(dir string) string {
	command := filepath.Join(dir, "bin", "kandoo")
	if _, err := os.Stat(command); err != nil {
		return ""
	}
	return quote(command) + " -dir " + quote(dir) + " screen "
}

// OpenCommand starts a new session of Claude Code in a window of the Terminal
// app, with the command, if there is one, as its first message.
func OpenCommand(ctx context.Context, dir string, r core.Role, run Run) error {
	return inTerminal(ctx, filepath.Join(dir, "run-"+r.ID+".command"), commandLine(dir, r, run))
}

func commandLine(dir string, r core.Role, run Run) string {
	line := "export " + RunVar + "=" + quote(run.ID) + " && " + setHome(core.Claude, r.Home) + "cd " + quote(r.Folder) + " && exec " + inSight(dir) + claude
	if run.Command != "" {
		line += " " + quote(run.Command)
	}
	return line
}

// Expect notes a run before its session opens. A newer one of the same role
// takes the place of those that did not start.
func (s *Server) Expect(r Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, x := range s.runs {
		if time.Since(x.at) > 24*time.Hour {
			delete(s.runs, id)
		}
		x.told = x.told || x.RoleID == r.RoleID
	}
	r.at = time.Now()
	s.runs[r.ID] = &r
	if r.Phone {
		time.AfterFunc(s.StartDelay, s.Changed)
	}
}

// Late gives the runs from the phone whose session did not start in time, the
// oldest first.
func (s *Server) Late() []Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Run{}
	inSight := map[string]bool{} // these the user can answer
	for _, x := range s.screens {
		inSight[x.run] = true
	}
	for _, r := range s.runs {
		if r.Phone && !inSight[r.ID] && !r.arrived && !r.told && time.Since(r.at) >= s.StartDelay {
			out = append(out, *r)
		}
	}
	slices.SortFunc(out, func(a, b Run) int { return a.at.Compare(b.at) })
	return out
}

// Told ends the news that a run is late. Its session may still start.
func (s *Server) Told(id string) {
	s.mu.Lock()
	if r := s.runs[id]; r != nil {
		r.told = true
	}
	s.mu.Unlock()
	s.Changed()
}

// Expected says whether Expect has seen the run, so that one press opens one session.
func (s *Server) Expected(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[id] != nil
}

// Forget takes back a run that could not be opened.
func (s *Server) Forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runs, id)
}

// Opening says that a run of the role was begun and its session is not there yet.
func (s *Server) Opening(roleID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.runs {
		if r.RoleID == roleID && !r.arrived && time.Since(r.at) < s.StartDelay {
			return true
		}
	}
	return false
}

// arrive gives the session of a run its task. Only the first session gets it:
// what that one starts has the variable too.
func (s *Server) arrive(ctx context.Context, role core.Role, r Request) (string, error) {
	s.mu.Lock()
	run := s.runs[r.Run]
	if run == nil || run.arrived || run.RoleID != role.ID {
		s.mu.Unlock()
		return "", nil
	}
	run.arrived = true
	s.mu.Unlock()
	s.Changed()
	word := "\n\nKandoo: your user started this session from Kandoo, perhaps on their phone, and may not be at this computer. Put every question to them on the task, with move_task to waiting and for_user, or into a window with choices: both reach them in Kandoo. If the next step is a command that only they can start, offer it as an answer with command. "
	if run.JobID == "" {
		return word, nil
	}
	j, err := s.core.RunJob(ctx, run.JobID, role.ID, r.Session, run.Command)
	if err != nil {
		return word + "The command was for a task that this session could not get: " + err.Error() + ". Tell your user so in one line, and carry out the command.", nil
	}
	n, err := readNames(ctx, s.core)
	return word + "The command is for the task below. It is in work and yours already: do not start it again and make no second one. Reports and questions about this work go on it.\n\n" + n.task(s.core, j), err
}
