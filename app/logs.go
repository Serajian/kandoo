package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	logDays    = 7
	maxLogs    = 10 << 20 // all files together
	maxLogFile = 2 << 20
	shownLogs  = 500
)

// Logs keeps what happened in the last days in files. It lies next to the data
// and not in it, because a restored backup replaces the data folder.
type Logs struct {
	Dir string

	mu   sync.Mutex
	path string // the file that is written now
	size int64
}

// LogLine is one entry, as the interface shows it.
type LogLine struct {
	At    time.Time
	Level string // INFO, WARN or ERROR
	Text  string
}

// Handler is for slog. It takes nothing below Info: there the window toolkit
// writes down every call with its content, and that is the text of messages.
func (l *Logs) Handler() slog.Handler {
	return slog.NewJSONHandler(l, &slog.HandlerOptions{Level: slog.LevelInfo})
}

// secret is what an error of a library could carry into the log.
var secret = regexp.MustCompile(`(tskey-|kandoo://)[^\s"\\]+`)

// Write takes one entry. The file is opened for each, so that nothing is lost
// in a crash; there are only a few in a minute.
func (l *Logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.path == "" || l.size > maxLogFile || !strings.HasPrefix(filepath.Base(l.path), now.Format(time.DateOnly)) {
		if err := os.MkdirAll(l.Dir, 0o700); err != nil {
			return 0, err
		}
		if err := l.prune(now); err != nil {
			return 0, err
		}
		l.path, l.size = filepath.Join(l.Dir, now.Format(time.DateOnly+" 150405.000000")+".log"), 0
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := f.Write(secret.ReplaceAll(p, []byte("$1…")))
	l.size += int64(n)
	if err := errors.Join(err, f.Close()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// files are the paths of the log, the newest first.
func (l *Logs) files() ([]string, error) {
	all, err := filepath.Glob(filepath.Join(l.Dir, "*.log"))
	slices.Sort(all)
	slices.Reverse(all)
	return all, err
}

// prune makes room for one more file.
func (l *Logs) prune(now time.Time) error {
	all, err := l.files()
	if err != nil {
		return err
	}
	oldest := now.AddDate(0, 0, 1-logDays).Format(time.DateOnly)
	total := int64(maxLogFile)
	for _, path := range all {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if total += info.Size(); total > maxLogs || filepath.Base(path) < oldest {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}

// Read returns the newest entries first, no more than limit when that is not 0.
func (l *Logs) Read(onlyTrouble bool, limit int) ([]LogLine, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all, err := l.files()
	if err != nil {
		return nil, err
	}
	out := []LogLine{}
	for _, path := range all {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		lines := bytes.Split(raw, []byte("\n"))
		for _, line := range slices.Backward(lines) {
			x, ok := parseLog(line)
			if !ok || onlyTrouble && x.Level != "WARN" && x.Level != "ERROR" {
				continue
			}
			if out = append(out, x); len(out) == limit {
				return out, nil
			}
		}
	}
	return out, nil
}

// parseLog skips what is no entry, like a line that was cut off by a crash.
func parseLog(line []byte) (LogLine, bool) {
	var fields map[string]any
	if json.Unmarshal(line, &fields) != nil {
		return LogLine{}, false
	}
	at, err := time.Parse(time.RFC3339, fmt.Sprint(fields[slog.TimeKey]))
	x := LogLine{At: at, Level: fmt.Sprint(fields[slog.LevelKey]), Text: fmt.Sprint(fields[slog.MessageKey])}
	var more []string
	for k, v := range fields {
		if k != slog.TimeKey && k != slog.LevelKey && k != slog.MessageKey {
			more = append(more, fmt.Sprintf("%s=%v", k, v))
		}
	}
	slices.Sort(more)
	x.Text = strings.Join(append([]string{x.Text}, more...), "  ")
	return x, err == nil
}

// Clear deletes everything. What happens next starts a new file.
func (l *Logs) Clear() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.path = ""
	return os.RemoveAll(l.Dir)
}

type logFilter struct{ Trouble bool }

func (h *Host) readLogs(_ context.Context, in logFilter) (any, error) {
	return h.cfg.Logs.Read(in.Trouble, shownLogs)
}

// saveLogs writes all entries into a file the user picks, the oldest first.
func (h *Host) saveLogs(_ context.Context, in logFilter) (any, error) {
	all, err := h.cfg.Logs.Read(in.Trouble, 0)
	if err != nil {
		return "", err
	}
	path, err := h.cfg.Shell.SaveAs("kandoo-log-" + time.Now().Format(time.DateOnly) + ".txt")
	if err != nil || path == "" {
		return "", err
	}
	var b strings.Builder
	for _, x := range slices.Backward(all) {
		fmt.Fprintf(&b, "%s %-5s %s\n", x.At.Format(time.DateTime), x.Level, x.Text)
	}
	return path, os.WriteFile(path, []byte(b.String()), 0o600)
}
