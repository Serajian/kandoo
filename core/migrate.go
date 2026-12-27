package core

import (
	"context"
	"database/sql"
	"fmt"
)

// migrations run in order, once each. Never edit one that was released: add a
// new one at the end.
var migrations = []string{
	`CREATE TABLE workspace (
		id   TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		note TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE project (
		id           TEXT PRIMARY KEY,
		workspace_id TEXT REFERENCES workspace(id) ON DELETE SET NULL,
		name         TEXT NOT NULL
	);
	CREATE TABLE role (
		id            TEXT PRIMARY KEY,
		project_id    TEXT NOT NULL REFERENCES project(id),
		name          TEXT NOT NULL,
		folder        TEXT NOT NULL UNIQUE,
		claude        INTEGER NOT NULL,
		codex         INTEGER NOT NULL,
		default_agent TEXT NOT NULL,
		card          TEXT NOT NULL DEFAULT '',
		open_session  INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE setting (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);`,
}

func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > len(migrations) {
		return fmt.Errorf("data was written by a newer Kandoo (schema %d, this one knows %d)", version, len(migrations))
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		// PRAGMA takes no parameters; i is our own number.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", i+1, err)
		}
	}
	return nil
}
