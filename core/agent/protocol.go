// Package agent connects Kandoo with Claude Code and Codex: the socket their
// hooks and tools talk to, the text they get to read, what is installed in the
// folder of a role, and the delivery into an open session.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"syscall"

	"github.com/Serajian/kandoo/core"
)

// Request is what the command line, the MCP server and the hooks send. The
// folder says which role is speaking.
type Request struct {
	Folder  string          `json:"folder"`
	Session string          `json:"session,omitempty"`
	Agent   string          `json:"agent,omitempty"`
	Home    string          `json:"home,omitempty"` // the config folder of the agent, when it is not the usual one
	Event   string          `json:"event,omitempty"`
	Prompt  string          `json:"prompt,omitempty"`
	Title   string          `json:"title,omitempty"` // of a message, or the name of the session in a hook
	Source  string          `json:"source,omitempty"`
	Tool    string          `json:"tool,omitempty"` // of a hook, with what it is given
	Input   json.RawMessage `json:"input,omitempty"`
	Cwd     string          `json:"cwd,omitempty"` // where the agent stands, when that matters
	Run     string          `json:"run,omitempty"` // of a session that Kandoo opened with a command
	PID     int             `json:"pid,omitempty"`
	Channel string          `json:"channel,omitempty"`
	Message string          `json:"message,omitempty"`
	Kind    string          `json:"kind,omitempty"`
	Urgent  bool            `json:"urgent,omitempty"`
	Body    string          `json:"body,omitempty"`
	Files   []string        `json:"files,omitempty"`
	Card    string          `json:"card,omitempty"`
	Name    string          `json:"name,omitempty"`
	Avatar  string          `json:"avatar,omitempty"`
	Photo   string          `json:"photo,omitempty"`   // the path of a picture, instead of an avatar
	Project bool            `json:"project,omitempty"` // the avatar or photo is for the project of the role
	Checks  []string        `json:"checks,omitempty"`  // of a message of kind task
	Job     *Task           `json:"job,omitempty"`
}

// Task is what an agent wants with the board. What is nil stays as it is.
type Task struct {
	Task     string         `json:"task,omitempty"` // a number on the board of the project, or an id
	State    string         `json:"state,omitempty"`
	Search   string         `json:"search,omitempty"`
	Title    *string        `json:"title,omitempty"`
	Body     *string        `json:"body,omitempty"`
	Checks   *[]string      `json:"checks,omitempty"`
	Steps    *[]core.Check  `json:"steps,omitempty"`
	Urgent   *bool          `json:"urgent,omitempty"`
	After    *[]string      `json:"after,omitempty"`
	Replies  []string       `json:"replies,omitempty"`  // messages whose reply it waits for
	Options  []core.Option  `json:"options,omitempty"`  // answers the user can choose
	Pictures []core.Picture `json:"pictures,omitempty"` // what the question is about
	Open     bool           `json:"open,omitempty"`     // a new task for whoever takes it
	Text     string         `json:"text,omitempty"`     // a report, a note or a reason
	Note     string         `json:"note,omitempty"`
	OwnWords bool           `json:"own_words,omitempty"` // no answers to choose from can be given
	ForUser  bool           `json:"for_user,omitempty"`
	OK       bool           `json:"ok,omitempty"`
	Failed   []int          `json:"failed,omitempty"`
}

// Reply carries text the agent reads as it is.
type Reply struct {
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// ErrNotRunning means that nobody listens on the socket.
var ErrNotRunning = errors.New("Kandoo is not running, open the app first")

// SocketPath is where Kandoo listens inside its data folder.
func SocketPath(dir string) string { return filepath.Join(dir, "kandoo.sock") }

// Client talks to the running Kandoo.
type Client struct{ http http.Client }

func NewClient(dir string) *Client {
	return &Client{http: http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", SocketPath(dir))
		},
	}}}
}

// Do runs one operation and returns its text.
func (c *Client) Do(ctx context.Context, op string, r Request) (string, error) {
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false) // the user reads the input of a tool as it is
	if err := enc.Encode(r); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://kandoo/"+op, &body)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return "", ErrNotRunning
	}
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var reply Reply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return "", fmt.Errorf("answer of Kandoo: %w", err)
	}
	if reply.Error != "" {
		return "", errors.New(reply.Error)
	}
	return reply.Text, nil
}
