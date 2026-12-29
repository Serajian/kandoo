package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

const maxQuestion = 2000 // bytes

var errSignedOut = errors.New("Claude is not signed in")

type guide struct {
	Text   string
	Claude bool // it is there to be asked
}

func (h *Host) readGuide(_ context.Context, in struct{ Lang string }) (any, error) {
	return guide{Text: agent.Guide(in.Lang), Claude: agent.HasClaude()}, nil
}

// askGuide works without the data of the user, and so the app can be exchanged
// while Claude thinks. The question and the answer stay out of the log.
func (h *Host) askGuide(ctx context.Context, in struct{ Lang, Page, Question string }) (any, error) {
	q := strings.TrimSpace(in.Question)
	if q == "" || len(q) > maxQuestion {
		return nil, fmt.Errorf("question: %w", core.ErrInvalid)
	}
	help, err := h.cfg.AskGuide(ctx, in.Lang, in.Page, q)
	if err != nil && h.cfg.SignedOut(ctx, core.Claude, "") {
		return nil, errSignedOut
	}
	return help, err
}
