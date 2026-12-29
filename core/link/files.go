package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/Serajian/kandoo/core"
)

// The files of tasks. The end that lacks one asks for it by name, and the other
// sends it between its messages. Only empty sends them: while two ends each
// waited for the other to read a file, nobody would read.

const maxWants = 1000

// askFiles asks for what is missing here, each file once in a connection.
func (h *Hub) askFiles(ctx context.Context, c *conn, asked map[string]bool) error {
	if c.own() || c.protocol < core.ProtocolFiles {
		return nil
	}
	all, err := h.core.WantedFiles(ctx, c.device.ID)
	if err != nil {
		return err
	}
	var names []string
	for _, f := range all {
		if !asked[f.ID] && len(names) < maxWants {
			names, asked[f.ID] = append(names, f.ID), true
		}
	}
	if len(names) == 0 {
		return nil
	}
	body, err := json.Marshal(names)
	if err != nil {
		return err
	}
	return c.send(frame{Type: "want", Body: body}, nil)
}

// wants notes what the other end asks for.
func (c *conn) wants(f frame) error {
	var names []string
	if err := json.Unmarshal(f.Body, &names); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.want = append(c.want, names...)
	c.want = c.want[max(0, len(c.want)-maxWants):]
	select {
	case c.asked <- struct{}{}:
	default:
	}
	return nil
}

// sendFile sends one file that the other end waits for. What it may not have, or
// what is not here yet, stays on the list.
func (h *Hub) sendFile(ctx context.Context, c *conn) (sent bool, err error) {
	c.mu.Lock()
	want := slices.Clone(c.want)
	c.mu.Unlock()
	if len(want) == 0 {
		return false, nil
	}
	name, path, err := h.core.FileFor(ctx, c.device.ID, want)
	if err != nil || name == "" {
		return false, err
	}
	c.mu.Lock()
	c.want = slices.DeleteFunc(c.want, func(x string) bool { return x == name })
	c.mu.Unlock()
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil // it was taken away this very moment
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	return true, c.send(frame{Type: "file", ID: name, Size: info.Size()}, file)
}

func (h *Hub) receiveFile(ctx context.Context, c *conn, f frame) error {
	file := &io.LimitedReader{R: c.tls, N: max(f.Size, 0)}
	err := fmt.Errorf("a file of a task from an own device: %w", core.ErrNotAllowed)
	if !c.own() {
		err = h.core.KeepWanted(ctx, c.device.ID, f.ID, file)
	}
	// What was not read of a refused file still stands before the next frame.
	if _, err := io.Copy(io.Discard, file); err != nil {
		return err
	}
	if err != nil { // the messages go on without it
		h.log.WarnContext(ctx, "did not keep the file of a task", "device", c.device.ID, "error", err)
	}
	return nil
}
