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
	"time"
	"uuid"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
	ErrConflict = errors.New("already exists")
)

// Core is the one entry point a user interface, the command line and the MCP
// server talk to.
type Core struct {
	db  *sql.DB
	dir string
	now func() time.Time
}

// Open opens the data folder, creating it when it is not there yet.
func Open(ctx context.Context, dir string) (*Core, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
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
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Core{db: db, dir: dir, now: time.Now}, nil
}

func (c *Core) Close() error { return c.db.Close() }

func newID() string { return uuid.NewV7().String() }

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
