// Package core is Kandoo without a user interface: roles, channels, messages
// and their delivery. It must never import a UI toolkit, so that a mobile app
// can sit on the same core later.
package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"uuid"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
	ErrConflict = errors.New("already exists")
)

// Secrets keeps keys and tokens out of the data folder. Get returns
// ErrNotFound for a name that was never set.
type Secrets interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

// Core is the one entry point a user interface, the command line and the MCP
// server talk to.
type Core struct {
	db      *sql.DB
	dir     string
	secrets Secrets
	now     func() time.Time

	deviceID string

	mu       sync.Mutex
	watchers map[chan struct{}]bool
	identity *Identity
	loose    []Job // the questions of sessions without a task, see asks.go
}

// Open opens the data folder, creating it when it is not there yet.
func Open(ctx context.Context, dir string, secrets Secrets) (*Core, error) {
	files := filepath.Join(dir, "files")
	if err := os.MkdirAll(files, 0o700); err != nil {
		return nil, fmt.Errorf("create data folder: %w", err)
	}
	// MkdirAll keeps the mode of a folder that already exists.
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("protect data folder: %w", err)
	}
	dsn := "file:" + filepath.Join(dir, "kandoo.db") +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// shortcut: one connection serialises every query, raise it if reads get slow.
	db.SetMaxOpenConns(1)
	c := &Core{db: db, dir: dir, secrets: secrets, now: time.Now, watchers: map[chan struct{}]bool{}}
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	if err := errors.Join(c.loadIdentity(), c.loadDeviceID(ctx), c.tidyFiles(ctx)); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return c, nil
}

func (c *Core) Close() error { return c.db.Close() }

// Dir is the data folder.
func (c *Core) Dir() string { return c.dir }

// Secrets is where keys and tokens live.
func (c *Core) Secrets() Secrets { return c.secrets }

// Watch signals after every change. A slow reader gets one signal for many
// changes, so it has to read the state again and not count signals.
func (c *Core) Watch() (changed <-chan struct{}, stop func()) {
	ch := make(chan struct{}, 1)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.watchers[ch] = true
	return ch, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.watchers, ch)
	}
}

func (c *Core) changed() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.watchers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func newID() string { return uuid.NewV7().String() }

// querier is a database or a transaction. With one connection a query on the
// database inside a transaction would wait for itself.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (c *Core) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() // does nothing after a commit
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	c.changed()
	return nil
}

// update runs one statement that must change a row.
func (c *Core) update(ctx context.Context, query string, args ...any) error {
	if err := mustAffect(c.db.ExecContext(ctx, query, args...)); err != nil {
		return err
	}
	c.changed()
	return nil
}

// mustAffect turns "no row matched" into ErrNotFound.
func mustAffect(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// list reads every row with scan.
func list[T any](ctx context.Context, q querier, scan func(func(...any) error) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// one returns the single row of a list, or ErrNotFound.
func one[T any](all []T, err error, what string) (T, error) {
	var none T
	if err != nil {
		return none, err
	}
	if len(all) == 0 {
		return none, fmt.Errorf("%s: %w", what, ErrNotFound)
	}
	return all[0], nil
}

// Setting returns "" for a key that was never set.
func (c *Core) Setting(ctx context.Context, key string) (string, error) {
	return setting(ctx, c.db, key)
}

func setting(ctx context.Context, q querier, key string) (string, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (c *Core) SetSetting(ctx context.Context, key, value string) error {
	return c.update(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
}

func (c *Core) Settings(ctx context.Context) (map[string]string, error) {
	type kv struct{ k, v string }
	all, err := list(ctx, c.db, func(scan func(...any) error) (kv, error) {
		var x kv
		return x, scan(&x.k, &x.v)
	}, `SELECT key, value FROM setting`)
	out := map[string]string{}
	for _, x := range all {
		out[x.k] = x.v
	}
	return out, err
}

// SettingAutoDelete clears a thread a week after the last of it was closed.
const SettingAutoDelete = "auto_delete"

// SettingJobCheck leaves finished work in review until the user passes it.
const SettingJobCheck = "job_check"

// DeviceName is how this computer is shown to its owner.
func (c *Core) DeviceName(ctx context.Context) string { return deviceName(ctx, c.db) }

func deviceName(ctx context.Context, q querier) string {
	if name, err := setting(ctx, q, "device_name"); err == nil && name != "" {
		return name
	}
	host, err := os.Hostname()
	if err != nil {
		return "Mac"
	}
	name, _, _ := strings.Cut(host, ".") // the rest is the network of the moment
	return name
}

// Event is something Kandoo did or saw by itself. The interface turns Code and
// Args into a sentence.
type Event struct {
	ID     string
	At     time.Time
	Topic  Topic
	Code   string
	RoleID string
	Args   []string
}

type Topic string

const (
	AgentTopic   Topic = "agents"
	DeviceTopic  Topic = "devices"
	RepoTopic    Topic = "repo"
	ChannelTopic Topic = "channels"
)

func (c *Core) Record(ctx context.Context, topic Topic, code, roleID string, args ...string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error { return c.record(ctx, tx, topic, code, roleID, args...) })
}

func (c *Core) record(ctx context.Context, q querier, topic Topic, code, roleID string, args ...string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO event (id, at, topic, code, role_id, args) VALUES (?, ?, ?, ?, ?, ?)`,
		newID(), c.now().UnixMilli(), topic, code, roleID, toJSON(args))
	return err
}

// Events lists the newest events first.
func (c *Core) Events(ctx context.Context, limit int) ([]Event, error) {
	return list(ctx, c.db, func(scan func(...any) error) (Event, error) {
		var e Event
		var at int64
		var args string
		if err := scan(&e.ID, &at, &e.Topic, &e.Code, &e.RoleID, &args); err != nil {
			return e, err
		}
		e.At = time.UnixMilli(at)
		return e, fromJSON(args, &e.Args)
	}, `SELECT id, at, topic, code, role_id, args FROM event ORDER BY id DESC LIMIT ?`, limit)
}
