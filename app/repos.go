package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/repo"
)

// repoSetting is how a role watches its repository.
type repoSetting struct {
	URL   string
	On    bool
	Poll  bool // keep asking; without it only a test talks to the service
	Every int  // seconds
	Own   bool // a token for this repository alone
}

const repoKey, seenKey = "repo:", "repo_seen:"

// watched is the state of one repository that is asked for news.
type watched struct {
	busy    bool
	next    time.Time
	Trouble string // a code for the interface, "" when all is well
	Last    time.Time
}

func repoOf(settings map[string]string, roleID string) repoSetting {
	s := repoSetting{Poll: true, Every: 10}
	if raw := settings[repoKey+roleID]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			return repoSetting{Poll: true, Every: 10}
		}
	}
	return s
}

func (a *App) setRepo(ctx context.Context, roleID string, s repoSetting) error {
	if s.URL != "" {
		if _, err := repo.Parse(s.URL); err != nil {
			return err
		}
	}
	if s.Every < 5 || s.Every > 3600 {
		return fmt.Errorf("seconds between two questions: %w", core.ErrInvalid)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.repos, roleID)
	a.mu.Unlock()
	return a.core.SetSetting(ctx, repoKey+roleID, string(raw))
}

// repoToken is the token for a repository, its own or that of the account.
func (a *App) repoToken(roleID string, s repoSetting, r repo.Repo) string {
	if s.Own {
		return a.secret(core.SecretGitRole(roleID))
	}
	return a.secret(core.SecretGit(r.Service))
}

func (a *App) watchRepos(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		if err := a.askRepos(ctx); err != nil && ctx.Err() == nil {
			a.Log.ErrorContext(ctx, "watch repositories", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (a *App) askRepos(ctx context.Context) error {
	settings, err := a.core.Settings(ctx)
	if err != nil {
		return err
	}
	roles, err := a.core.Roles(ctx)
	if err != nil {
		return err
	}
	for _, role := range roles {
		s := repoOf(settings, role.ID)
		if role.Removed || role.DeviceID != "" || !s.On || !s.Poll || s.URL == "" {
			continue
		}
		a.mu.Lock()
		w := a.repos[role.ID]
		if w == nil {
			w = &watched{}
			a.repos[role.ID] = w
		}
		due := !w.busy && !time.Now().Before(w.next)
		w.busy = w.busy || due
		a.mu.Unlock()
		if !due {
			continue
		}
		a.wg.Go(func() {
			err := a.askRepo(ctx, role, s, settings[seenKey+role.ID])
			next := time.Now().Add(time.Duration(s.Every) * time.Second)
			if e, ok := errors.AsType[repo.RateError](err); ok {
				next = e.Until
			}
			trouble := repoTrouble(err)
			a.mu.Lock()
			news := w.Trouble != trouble
			w.busy, w.next, w.Trouble = false, next, trouble
			if err == nil {
				w.Last = time.Now()
			}
			a.mu.Unlock()
			if news && ctx.Err() == nil {
				a.Log.InfoContext(ctx, "repository", "role", role.ID, "error", err)
				a.changed()
			}
		})
	}
	return nil
}

func (a *App) askRepo(ctx context.Context, role core.Role, s repoSetting, before string) error {
	r, err := repo.Parse(s.URL)
	if err != nil {
		return err
	}
	// Another address begins anew.
	var state struct {
		URL  string
		Seen repo.Seen
	}
	if before != "" {
		if err := json.Unmarshal([]byte(before), &state); err != nil || state.URL != s.URL {
			state.Seen = repo.Seen{}
		}
	}
	old := state
	state.URL = s.URL
	pushes, failures, err := repo.NewClient(r.Service, a.repoToken(role.ID, s, r)).News(ctx, r, &state.Seen)
	for _, p := range pushes {
		if err := a.core.Record(ctx, core.RepoTopic, "repo.push", role.ID, r.Path, p.Ref, p.By, p.Title, p.URL); err != nil {
			return err
		}
	}
	for _, f := range failures {
		if err := a.core.Record(ctx, core.RepoTopic, "repo.failed", role.ID, r.Path, f.Ref, f.By, strings.TrimSpace(f.Title), f.URL); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(old, state) {
		raw, jerr := json.Marshal(state)
		if jerr != nil {
			return jerr
		}
		if err := a.core.SetSetting(ctx, seenKey+role.ID, string(raw)); err != nil {
			return err
		}
	}
	return err
}

// repoTrouble is a word the interface has a sentence for.
func repoTrouble(err error) string {
	_, rate := errors.AsType[repo.RateError](err)
	switch {
	case err == nil:
		return ""
	case rate:
		return "rate"
	case errors.Is(err, repo.ErrToken):
		return "token"
	case errors.Is(err, repo.ErrAccess):
		return "access"
	}
	return cmp.Or(codeOf(err), "network")
}
