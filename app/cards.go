package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/Serajian/kandoo/core"
)

// askCard puts a role in the line for a card written by Claude.
// shortcut: the line is forgotten when Kandoo quits, the role page has a
// button for it. Keep it in the database if users miss cards.
func (a *App) askCard(ctx context.Context, in byID) error {
	r, err := a.core.Role(ctx, in.ID)
	switch {
	case err != nil:
		return err
	case r.Removed:
		return core.ErrNotFound
	case r.DeviceID != "":
		return core.ErrElsewhere
	case !slices.Contains(r.Agents, core.Claude):
		return fmt.Errorf("only Claude Code writes cards: %w", core.ErrInvalid)
	}
	a.mu.Lock()
	if !slices.Contains(a.cards, r.ID) {
		a.cards = append(a.cards, r.ID)
	}
	delete(a.cardErrors, r.ID)
	a.mu.Unlock()
	select {
	case a.moreCards <- struct{}{}:
	default:
	}
	a.changed()
	return nil
}

// writeCards works through the line, one role at a time: each is a whole
// Claude that counts against the limits of the user.
func (a *App) writeCards(ctx context.Context) {
	for {
		id := ""
		a.mu.Lock()
		if len(a.cards) > 0 {
			id = a.cards[0]
		}
		a.mu.Unlock()
		if id == "" {
			select {
			case <-ctx.Done():
				return
			case <-a.moreCards:
			}
			continue
		}
		err := a.writeCard(ctx, id)
		if ctx.Err() != nil {
			return
		}
		a.mu.Lock()
		a.cards = a.cards[1:]
		if err != nil {
			a.cardErrors[id] = err.Error()
		}
		a.mu.Unlock()
		if err != nil {
			a.Log.ErrorContext(ctx, "let Claude write a role card", "role", id, "error", err)
		}
		a.changed()
	}
}

func (a *App) writeCard(ctx context.Context, id string) error {
	r, err := a.core.Role(ctx, id)
	if err != nil || !wantsCard(r) {
		return err
	}
	projects, err := a.core.Projects(ctx)
	if err != nil {
		return err
	}
	project := ""
	if i := slices.IndexFunc(projects, func(p core.Project) bool { return p.ID == r.ProjectID }); i >= 0 {
		project = projects[i].Name
	}
	card, err := a.WriteCard(ctx, r, project)
	if err != nil {
		return err
	}
	// It took a while: what the user or an open session wrote meanwhile stays.
	if r, err = a.core.Role(ctx, id); err != nil || !wantsCard(r) {
		return err
	}
	_, err = a.core.ProposeCard(ctx, id, card)
	return err
}

func wantsCard(r core.Role) bool { return !r.Removed && r.Card == "" && r.CardNew == "" }
