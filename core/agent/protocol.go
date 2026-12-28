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
)

// Request is what the command line, the MCP server and the hooks send. The
// folder says which role is speaking.
type Request struct {
	Folder  string   `json:"folder"`
	Session string   `json:"session,omitempty"`
	Agent   string   `json:"agent,omitempty"`
	Home    string   `json:"home,omitempty"` // the config folder of the agent, when it is not the usual one
	Event   string   `json:"event,omitempty"`
	Prompt  string   `json:"prompt,omitempty"`
	Title   string   `json:"title,omitempty"` // of a message, or the name of the session in a hook
	Source  string   `json:"source,omitempty"`
	PID     int      `json:"pid,omitempty"`
	Channel string   `json:"channel,omitempty"`
	Message string   `json:"message,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Urgent  bool     `json:"urgent,omitempty"`
	Body    string   `json:"body,omitempty"`
	Files   []string `json:"files,omitempty"`
	Card    string   `json:"card,omitempty"`
	Name    string   `json:"name,omitempty"`
	Avatar  string   `json:"avatar,omitempty"`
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
	body, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://kandoo/"+op, bytes.NewReader(body))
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
