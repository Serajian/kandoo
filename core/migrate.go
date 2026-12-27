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

	`CREATE TABLE channel (
		id           TEXT PRIMARY KEY,
		internal     INTEGER NOT NULL,
		status       TEXT NOT NULL DEFAULT 'open',
		file_cap_mb  INTEGER NOT NULL DEFAULT 50,
		created_at   INTEGER NOT NULL
	);
	-- One row for each end that lives on this computer: two for an internal
	-- channel, one for a channel with somebody else.
	CREATE TABLE side (
		channel_id    TEXT NOT NULL REFERENCES channel(id) ON DELETE CASCADE,
		role_id       TEXT NOT NULL REFERENCES role(id),
		ask_in        INTEGER NOT NULL DEFAULT 1,
		ask_out       INTEGER NOT NULL DEFAULT 0,
		accept_urgent INTEGER NOT NULL DEFAULT 1,
		remind_in     INTEGER NOT NULL DEFAULT 3,
		remind_out    INTEGER NOT NULL DEFAULT 3,
		auto_kinds    TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (channel_id, role_id)
	);
	CREATE TABLE session (
		id          TEXT PRIMARY KEY,
		role_id     TEXT NOT NULL REFERENCES role(id) ON DELETE CASCADE,
		agent       TEXT NOT NULL,
		topic       TEXT NOT NULL DEFAULT '',
		busy        INTEGER NOT NULL DEFAULT 0,
		last_active INTEGER NOT NULL
	);
	CREATE TABLE message (
		id           TEXT PRIMARY KEY,
		channel_id   TEXT NOT NULL REFERENCES channel(id),
		from_role    TEXT NOT NULL,
		to_role      TEXT NOT NULL,
		kind         TEXT NOT NULL,
		urgent       INTEGER NOT NULL,
		manual       INTEGER NOT NULL,
		title        TEXT NOT NULL,
		body         TEXT NOT NULL,
		reply_to     TEXT NOT NULL DEFAULT '',
		thread_id    TEXT NOT NULL,
		status       TEXT NOT NULL,
		reason       TEXT NOT NULL DEFAULT '',
		from_session TEXT NOT NULL DEFAULT '',
		to_session   TEXT NOT NULL DEFAULT '',
		created_at   INTEGER NOT NULL,
		updated_at   INTEGER NOT NULL
	);
	CREATE INDEX message_by_target ON message (to_role, status);
	CREATE INDEX message_by_thread ON message (thread_id);
	CREATE TABLE reminder (
		message_id TEXT NOT NULL REFERENCES message(id) ON DELETE CASCADE,
		at         INTEGER NOT NULL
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
