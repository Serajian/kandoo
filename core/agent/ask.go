package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/Serajian/kandoo/core"
)

// askClaude runs Claude once in a folder, without a window, and returns what it
// answers in the given JSON shape. Restricted: the settings, hooks, permissions
// and MCP servers of the folder do not count. options says what else it may do.
func askClaude(ctx context.Context, limit time.Duration, home, folder, options, shape, prompt string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// The shell of the user, because a key may be set in its start-up files.
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-ilc", setHome(core.Claude, home)+"cd "+quote(folder)+
		" && exec claude -p --restricted --strict-mcp-config --no-session-persistence --permission-prompts none "+options+
		" --output-format json --json-schema "+quote(shape)+" "+quote(prompt))
	cmd.WaitDelay = 5 * time.Second // something the shell started may hold on to the output
	var said, complaint bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &complaint
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("claude did not finish: %w", ctx.Err())
	}
	return readAnswer(said.Bytes(), complaint.Bytes(), err)
}

// readAnswer finds the answer between what the start-up files of the shell print.
func readAnswer(said, complaint []byte, failed error) (json.RawMessage, error) {
	for line := range bytes.Lines(said) {
		var answer struct {
			Type   string
			Failed bool `json:"is_error"`
			Result string
			Output json.RawMessage `json:"structured_output"`
		}
		if json.Unmarshal(line, &answer) != nil || answer.Type != "result" {
			continue
		}
		if answer.Failed {
			return nil, fmt.Errorf("claude: %s", answer.Result)
		}
		return answer.Output, nil
	}
	if failed == nil {
		return nil, errors.New("claude: no answer")
	}
	lines := bytes.Split(bytes.TrimSpace(complaint), []byte("\n"))
	return nil, fmt.Errorf("claude: %w: %s", failed, lines[len(lines)-1])
}
