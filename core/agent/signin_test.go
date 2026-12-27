package agent

import (
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestSaysNo_IsTrueOnlyForAClearNo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		agent core.Agent
		said  string
		want  bool
	}{
		{core.Claude, "Welcome back!\n{\n  \"loggedIn\": false,\n  \"authMethod\": \"none\"\n}", true}, // a talkative .zshrc comes first
		{core.Claude, "{\n  \"loggedIn\": true,\n  \"authMethod\": \"claude.ai\"\n}", false},
		{core.Claude, "zsh:1: command not found: claude", false},
		{core.Claude, "error: unknown command 'auth'", false},
		{core.Codex, "Not logged in\n", true},
		{core.Codex, "Logged in using ChatGPT\n", false},
		{core.Codex, "", false},
		{"other", "Not logged in", false},
	} {
		if got := saysNo(c.agent, []byte(c.said)); got != c.want {
			t.Errorf("%s says %q: want %v, got %v", c.agent, c.said, c.want, got)
		}
	}
}
