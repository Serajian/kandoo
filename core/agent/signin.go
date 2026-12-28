package agent

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Serajian/kandoo/core"
)

// signIn is how an agent is asked for its sign-in, and how that is started.
var signIn = map[core.Agent]struct {
	ask, start string
	out        *regexp.Regexp // what it says without a sign-in
}{
	core.Claude: {"claude auth status", "claude auth login", regexp.MustCompile(`"loggedIn":\s*false`)},
	core.Codex:  {"codex login status", "codex login", regexp.MustCompile(`(?m)^Not logged in`)},
}

// SignedOut asks the agent itself. It is true only for a clear no: an agent
// that is missing or too old to answer is no reason for a warning.
// shortcut: a sign-in that ran out on the server still counts as one, ask with
// a real request if users run into that.
func SignedOut(ctx context.Context, a core.Agent, home string) bool {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// The shell of the user, because a key may be set in its start-up files.
	raw, _ := exec.CommandContext(ctx, "/bin/zsh", "-ilc", setHome(a, home)+signIn[a].ask).CombinedOutput() // a no comes with a failure
	return saysNo(a, raw)
}

func saysNo(a core.Agent, said []byte) bool {
	s, ok := signIn[a]
	return ok && s.out.Match(said)
}

// SignIn lets the user sign in to the agent in a Terminal window. Kandoo sees
// neither the password nor the token.
func SignIn(ctx context.Context, dir string, a core.Agent, home string) error {
	s, ok := signIn[a]
	if !ok {
		return fmt.Errorf("agent %q: %w", a, core.ErrInvalid)
	}
	return inTerminal(ctx, filepath.Join(dir, "sign-in-"+string(a)+".command"), setHome(a, home)+s.start)
}
