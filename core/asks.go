package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A session that works on no task can ask its user as well. Its question lies
// on the board like a task that waits, and is gone with its window. The window
// needs the hook that waits here, so nothing of it is kept in the database.

// shortcut: only the computer of the session and its phones show it, send it to
// the own devices when somebody misses it there.

// addLoose puts the question of a session without a task on the board.
func (c *Core) addLoose(ctx context.Context, a JobAsk) error {
	if _, err := c.sessionJob(ctx, a.Session); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.ContainsFunc(c.loose, func(j Job) bool { return j.Session == a.Session }) {
		return ErrWrongStatus
	}
	j := Job{ID: a.ID, Loose: true, State: JobWaiting, ForUser: true, Session: a.Session, Ask: &a, Since: c.now()}
	c.lookAll([]Job{j})
	c.loose = append(c.loose, j)
	return nil
}

// sessionJob is what a card says about a session: its role and what it is called.
func (c *Core) sessionJob(ctx context.Context, id string) (Job, error) {
	var j Job
	var name, topic string
	err := c.db.QueryRowContext(ctx, `SELECT s.role_id, r.project_id, s.name, s.topic FROM session s JOIN role r ON r.id = s.role_id WHERE s.id = ? AND NOT r.removed`, id).
		Scan(&j.RoleID, &j.ProjectID, &name, &topic)
	if errors.Is(err, sql.ErrNoRows) {
		return j, fmt.Errorf("session: %w", ErrNotFound)
	}
	j.Title = cmp.Or(name, topic)
	return j, err
}

// Asks are the open questions of sessions without a task, each as a task that
// waits for the user.
func (c *Core) Asks(ctx context.Context) ([]Job, error) {
	c.mu.Lock()
	all := slices.Clone(c.loose)
	c.mu.Unlock()
	out := []Job{}
	for _, j := range all {
		at, err := c.sessionJob(ctx, j.Session)
		if errors.Is(err, ErrNotFound) || j.Ask.Answer != nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		j.RoleID, j.ProjectID, j.Title = at.RoleID, at.ProjectID, at.Title
		out = append(out, j)
	}
	return out, nil
}

func (c *Core) looseJob(id string) (Job, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i := slices.IndexFunc(c.loose, func(j Job) bool { return j.ID == id }); i >= 0 {
		return c.loose[i], true
	}
	return Job{}, false
}

// answerLoose gives the answer to the hook that waits for it. ok is false when
// the id is not that of such a question.
func (c *Core) answerLoose(id, askID string, a AskAnswer) (j Job, ok bool, err error) {
	if j, ok = c.looseJob(id); !ok {
		return j, false, nil
	}
	if _, _, err := j.Ask.take(&a); err != nil {
		return j, true, err
	}
	c.mu.Lock()
	i := slices.IndexFunc(c.loose, func(j Job) bool { return j.ID == id })
	if i < 0 || askID != id || c.loose[i].Ask.Answer != nil {
		c.mu.Unlock()
		return j, true, ErrWrongStatus
	}
	ask := *c.loose[i].Ask // others may be reading the old one
	ask.Answer = &a
	c.loose[i].Ask = &ask
	j = c.loose[i]
	c.mu.Unlock()
	c.changed()
	return j, true, nil
}

// endLoose takes such a question off the board, with its pictures.
func (c *Core) endLoose(id string) bool {
	j, ok := c.looseJob(id)
	if !ok {
		return false
	}
	c.mu.Lock()
	c.loose = slices.DeleteFunc(slices.Clone(c.loose), func(j Job) bool { return j.ID == id })
	c.mu.Unlock()
	for _, f := range j.Ask.Pictures() {
		c.removeFiles([]File{*f})
	}
	c.changed()
	return true
}

// take checks an answer against its question, and returns how the history tells it.
func (ask *JobAsk) take(a *AskAnswer) (kind, text string, err error) {
	if len(a.Texts) != len(ask.Questions) {
		return "", "", fmt.Errorf("%d answers for %d questions: %w", len(a.Texts), len(ask.Questions), ErrInvalid)
	}
	for i := range a.Texts {
		if a.Texts[i] = strings.TrimSpace(a.Texts[i]); a.Texts[i] == "" {
			return "", "", fmt.Errorf("an answer without text: %w", ErrInvalid)
		}
		if len(a.Texts) > 1 {
			text += ask.Questions[i].Text + "\n"
		}
		text += a.Texts[i] + "\n"
	}
	switch {
	case len(ask.Questions) > 0:
		return "answer", strings.TrimSpace(text), nil
	case a.OK:
		return "allow", strings.TrimSpace(a.Note), nil
	}
	return "deny", strings.TrimSpace(a.Note), nil
}
