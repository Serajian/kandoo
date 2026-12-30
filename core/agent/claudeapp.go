package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os/exec"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
)

// ClaudeApp knows the sessions of the Claude desktop app. The app runs only a
// few agents at a time and puts the others to sleep: they stay in its list, but
// no hook of them runs until the app opens them again.
//
// It reads the files in which the app keeps its list. They are the app's own and
// may change, so whatever does not look right counts as no session.
type ClaudeApp struct {
	files fs.FS // claude-code-sessions in the folder of the app
	mu    sync.Mutex
	known map[string]appFile // by path, a file is read again only when it changed
}

type appFile struct {
	at      time.Time
	size    int64
	session appSession
}

// appSession has nothing else of the file: it holds settings and keys as well.
type appSession struct {
	ID      string          `json:"sessionId"`
	Session string          `json:"cliSessionId"` // what the hooks call it
	Folder  string          `json:"cwd"`
	Gone    bool            `json:"isArchived"`
	Active  int64           `json:"lastActivityAt"`
	From    json.RawMessage `json:"spawnedFrom"` // set when another session started it
}

func NewClaudeApp(files fs.FS) *ClaudeApp {
	return &ClaudeApp{files: files, known: map[string]appFile{}}
}

// It becomes part of a link that is opened.
var appID = regexp.MustCompile(`^local_[0-9a-f-]{36}$`)

// AppSessions are those of one moment.
type AppSessions []appSession

func (c *ClaudeApp) Sessions() AppSessions {
	paths, err := fs.Glob(c.files, "*/*/local_*.json") // account, organisation, session
	if err != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := make(map[string]appFile, len(paths))
	var out AppSessions
	for _, p := range paths {
		info, err := fs.Stat(c.files, p)
		if err != nil {
			continue
		}
		f := c.known[p]
		if !f.at.Equal(info.ModTime()) || f.size != info.Size() {
			f = appFile{at: info.ModTime(), size: info.Size()}
			if data, err := fs.ReadFile(c.files, p); err != nil || json.Unmarshal(data, &f.session) != nil {
				f.session = appSession{}
			}
		}
		now[p] = f
		if !f.session.Gone && appID.MatchString(f.session.ID) {
			out = append(out, f.session)
		}
	}
	c.known = now
	return out
}

// Find returns the session of the app that belongs to a role, or "". Those the
// caller prefers come first, by the id that hooks know. After them comes the one
// the user worked with last, before those that another session started.
func (all AppSessions) Find(r core.Role, prefer ...string) string {
	if r.Removed || r.DeviceID != "" || r.DefaultAgent != core.Claude || r.Home != "" { // the app has one account
		return ""
	}
	own := slices.DeleteFunc(slices.Clone(all), func(s appSession) bool { return s.Folder != r.Folder })
	for _, id := range prefer {
		if i := slices.IndexFunc(own, func(s appSession) bool { return id != "" && s.Session == id }); i >= 0 {
			return own[i].ID
		}
	}
	if len(own) == 0 {
		return ""
	}
	return slices.MaxFunc(own, func(a, b appSession) int {
		switch {
		case a.From == nil && b.From != nil:
			return 1
		case a.From != nil && b.From == nil:
			return -1
		}
		return cmp.Compare(a.Active, b.Active)
	}).ID
}

// OpenClaudeApp shows a session in the Claude app, which wakes its agent when
// the app has room for one more. In front is for a user who wants to go there,
// otherwise the app stays behind what they look at.
func OpenClaudeApp(ctx context.Context, id string, front bool) error {
	args := []string{"claude://claude.ai/epitaxy/" + id}
	if !front {
		args = append([]string{"-g"}, args...)
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/open", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("open the session in the Claude app: %w: %s", err, firstLine(string(out)))
	}
	return nil
}
