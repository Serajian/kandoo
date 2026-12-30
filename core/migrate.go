package core

import (
	"context"
	"database/sql"
	"fmt"
)

// migrations run in order and only once; user_version remembers how many ran.
// Never edit one that was released, append a new one.
var migrations = []string{
	`-- device_id names the device of the user that owns a row, '' for this one.
	-- Rows of another device are a copy; changes are made over there.
	CREATE TABLE workspace (
		id           TEXT PRIMARY KEY,
		name         TEXT NOT NULL,
		note         TEXT NOT NULL DEFAULT '',
		ask_in       INTEGER NOT NULL DEFAULT 1,
		file_cap_mb  INTEGER NOT NULL DEFAULT 50,
		notify       INTEGER NOT NULL DEFAULT 1,
		invite_other INTEGER NOT NULL DEFAULT 0,
		device_id    TEXT NOT NULL DEFAULT ''
	);
	-- A null default is inherited from the workspace.
	CREATE TABLE project (
		id           TEXT PRIMARY KEY,
		workspace_id TEXT REFERENCES workspace(id) ON DELETE SET NULL,
		name         TEXT NOT NULL,
		ask_in       INTEGER,
		ask_out      INTEGER,
		file_cap_mb  INTEGER,
		removed      INTEGER NOT NULL DEFAULT 0,
		device_id    TEXT NOT NULL DEFAULT ''
	);
	-- A removed role stays, so that old messages keep a name.
	CREATE TABLE role (
		id            TEXT PRIMARY KEY,
		project_id    TEXT NOT NULL REFERENCES project(id),
		name          TEXT NOT NULL,
		folder        TEXT NOT NULL,
		claude        INTEGER NOT NULL,
		codex         INTEGER NOT NULL,
		default_agent TEXT NOT NULL,
		card          TEXT NOT NULL DEFAULT '',
		card_new      TEXT NOT NULL DEFAULT '',
		card_direct   INTEGER NOT NULL DEFAULT 0,
		open_session  INTEGER NOT NULL DEFAULT 0,
		done_message  INTEGER NOT NULL DEFAULT 1,
		done_direct   INTEGER NOT NULL DEFAULT 1,
		install_error TEXT NOT NULL DEFAULT '',
		removed       INTEGER NOT NULL DEFAULT 0,
		device_id     TEXT NOT NULL DEFAULT ''
	);
	CREATE UNIQUE INDEX role_folder ON role (folder) WHERE NOT removed AND device_id = '';
	CREATE TABLE setting (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	-- Another person. The id is their public signing key.
	CREATE TABLE peer (
		id        TEXT PRIMARY KEY,
		box_key   TEXT NOT NULL,
		name      TEXT NOT NULL,
		email     TEXT NOT NULL DEFAULT '',
		avatar    TEXT NOT NULL DEFAULT '',
		blocked   INTEGER NOT NULL DEFAULT 0
	);
	-- Another computer with Kandoo: of a peer, or of the user when peer_id is
	-- null. The node is empty when only the other one can dial.
	CREATE TABLE device (
		id        TEXT PRIMARY KEY,
		peer_id   TEXT REFERENCES peer(id) ON UPDATE CASCADE ON DELETE CASCADE,
		name      TEXT NOT NULL DEFAULT '',
		node      TEXT NOT NULL DEFAULT '',
		version   TEXT NOT NULL DEFAULT '',
		problem   TEXT NOT NULL DEFAULT '',
		last_seen INTEGER NOT NULL DEFAULT 0
	);
	-- An S3 space of the user. Its secret is in the keychain.
	CREATE TABLE store (
		id       TEXT PRIMARY KEY,
		kind     TEXT NOT NULL,
		name     TEXT NOT NULL,
		endpoint TEXT NOT NULL DEFAULT '',
		admin    TEXT NOT NULL DEFAULT '',
		bucket   TEXT NOT NULL DEFAULT '',
		key_id   TEXT NOT NULL DEFAULT '',
		keep     INTEGER NOT NULL DEFAULT 0,
		error    TEXT NOT NULL DEFAULT ''
	);
	-- What stays in a space after it was picked up.
	CREATE TABLE kept (
		store_id   TEXT NOT NULL REFERENCES store(id) ON DELETE CASCADE,
		id         TEXT NOT NULL,
		channel_id TEXT NOT NULL,
		size       INTEGER NOT NULL,
		PRIMARY KEY (store_id, id)
	);
	-- remote_* describe the other end when it belongs to a peer. store_* is the
	-- own space where the peer leaves things, access_* the space of the peer.
	CREATE TABLE channel (
		id             TEXT PRIMARY KEY,
		peer_id        TEXT REFERENCES peer(id) ON UPDATE CASCADE,
		remote_role_id TEXT NOT NULL DEFAULT '',
		remote_role    TEXT NOT NULL DEFAULT '',
		remote_project TEXT NOT NULL DEFAULT '',
		remote_card    TEXT NOT NULL DEFAULT '',
		remote_device  TEXT NOT NULL DEFAULT '',
		store_id       TEXT NOT NULL DEFAULT '',
		store_place    TEXT NOT NULL DEFAULT '',
		access_kind    TEXT NOT NULL DEFAULT '',
		access_new     TEXT NOT NULL DEFAULT '',
		status         TEXT NOT NULL DEFAULT 'open',
		file_cap_mb    INTEGER NOT NULL DEFAULT 50,
		cap_asked_mb   INTEGER NOT NULL DEFAULT 0,
		cap_asked_here INTEGER NOT NULL DEFAULT 0,
		legacy         INTEGER NOT NULL DEFAULT 0,
		test           INTEGER NOT NULL DEFAULT 0,
		error          TEXT NOT NULL DEFAULT '',
		created_at     INTEGER NOT NULL
	);
	-- One row for each end that lives on this computer: two for an internal
	-- channel, one for a channel with somebody else.
	CREATE TABLE side (
		channel_id    TEXT NOT NULL REFERENCES channel(id) ON DELETE CASCADE,
		role_id       TEXT NOT NULL REFERENCES role(id),
		ask_in        INTEGER NOT NULL,
		ask_out       INTEGER NOT NULL,
		accept_urgent INTEGER NOT NULL DEFAULT 1,
		remind_in     INTEGER NOT NULL DEFAULT 3,
		remind_out    INTEGER NOT NULL DEFAULT 3,
		auto_kinds    TEXT NOT NULL DEFAULT '',
		notify        INTEGER NOT NULL DEFAULT 1,
		PRIMARY KEY (channel_id, role_id)
	);
	-- from_message: the turn that runs now was started by a message.
	CREATE TABLE session (
		id           TEXT PRIMARY KEY,
		role_id      TEXT NOT NULL REFERENCES role(id) ON DELETE CASCADE,
		agent        TEXT NOT NULL,
		topic        TEXT NOT NULL DEFAULT '',
		pid          INTEGER NOT NULL DEFAULT 0,
		busy         INTEGER NOT NULL DEFAULT 0,
		from_message INTEGER NOT NULL DEFAULT 0,
		last_active  INTEGER NOT NULL
	);
	-- status_rev is the id of the last status envelope that was applied.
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
		status_rev   TEXT NOT NULL DEFAULT '',
		reason       TEXT NOT NULL DEFAULT '',
		decided_on   TEXT NOT NULL DEFAULT '',
		from_session TEXT NOT NULL DEFAULT '',
		to_session   TEXT NOT NULL DEFAULT '',
		store_id     TEXT NOT NULL DEFAULT '',
		wiped        INTEGER NOT NULL DEFAULT 0,
		created_at   INTEGER NOT NULL,
		updated_at   INTEGER NOT NULL
	);
	CREATE INDEX message_by_target ON message (to_role, status);
	CREATE INDEX message_by_thread ON message (thread_id);
	CREATE TABLE reminder (
		id         TEXT PRIMARY KEY,
		message_id TEXT NOT NULL REFERENCES message(id) ON DELETE CASCADE,
		at         INTEGER NOT NULL
	);
	-- A file has no message yet while it travels ahead of it.
	CREATE TABLE attachment (
		id         TEXT PRIMARY KEY,
		channel_id TEXT NOT NULL,
		message_id TEXT NOT NULL DEFAULT '',
		name       TEXT NOT NULL,
		size       INTEGER NOT NULL,
		sha256     TEXT NOT NULL,
		here       INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX attachment_by_message ON attachment (message_id);
	-- What still has to reach the device of a peer, oldest first.
	CREATE TABLE outbox (
		id            TEXT PRIMARY KEY,
		device_id     TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
		channel_id    TEXT NOT NULL,
		kind          TEXT NOT NULL,
		body          TEXT NOT NULL,
		attachment_id TEXT NOT NULL DEFAULT '',
		tries         INTEGER NOT NULL DEFAULT 0,
		error         TEXT NOT NULL DEFAULT '',
		created_at    INTEGER NOT NULL
	);
	CREATE INDEX outbox_by_device ON outbox (device_id);
	-- What the user decided here for another device of theirs that is off.
	CREATE TABLE command (
		id         TEXT PRIMARY KEY,
		device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
		method     TEXT NOT NULL,
		args       TEXT NOT NULL,
		about      TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE snooze (
		scope TEXT PRIMARY KEY,
		until INTEGER NOT NULL
	);
	CREATE TABLE event (
		id      TEXT PRIMARY KEY,
		at      INTEGER NOT NULL,
		topic   TEXT NOT NULL,
		code    TEXT NOT NULL,
		role_id TEXT NOT NULL DEFAULT '',
		args    TEXT NOT NULL DEFAULT '[]'
	);`,
	`-- A workspace or a project that a peer has too, under the same id. theirs is
	-- what they told last. An ended one stays, so that the peer hears of the end.
	CREATE TABLE share (
		id           TEXT PRIMARY KEY,
		peer_id      TEXT NOT NULL REFERENCES peer(id) ON UPDATE CASCADE,
		device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
		workspace_id TEXT NOT NULL DEFAULT '',
		project_id   TEXT NOT NULL DEFAULT '',
		own          INTEGER NOT NULL,
		test         INTEGER NOT NULL DEFAULT 0,
		ended        INTEGER NOT NULL DEFAULT 0,
		theirs       TEXT NOT NULL
	);
	-- The wish for a channel in a share; the channel gets the same id.
	CREATE TABLE ask (
		id          TEXT PRIMARY KEY,
		share_id    TEXT NOT NULL REFERENCES share(id) ON DELETE CASCADE,
		here        INTEGER NOT NULL,
		role_id     TEXT NOT NULL REFERENCES role(id),
		remote_id   TEXT NOT NULL,
		file_cap_mb INTEGER NOT NULL,
		status      TEXT NOT NULL
	);`,
	`ALTER TABLE role ADD COLUMN home TEXT NOT NULL DEFAULT '';
	ALTER TABLE session ADD COLUMN home TEXT NOT NULL DEFAULT '';`,
	`-- Two projects that show each other their roles; a is the smaller id.
	CREATE TABLE project_link (
		a TEXT NOT NULL REFERENCES project(id) ON DELETE CASCADE,
		b TEXT NOT NULL REFERENCES project(id) ON DELETE CASCADE,
		PRIMARY KEY (a, b),
		CHECK (a < b)
	);
	INSERT INTO project_link (a, b) SELECT DISTINCT p.id, q.id FROM channel c
		JOIN side x ON x.channel_id = c.id JOIN role r ON r.id = x.role_id JOIN project p ON p.id = r.project_id
		JOIN side y ON y.channel_id = c.id JOIN role s ON s.id = y.role_id JOIN project q ON q.id = s.project_id
		WHERE c.status = 'open' AND p.id < q.id AND p.workspace_id = q.workspace_id AND NOT p.removed AND NOT q.removed;`,
	`-- Avatars: photo is where the large picture lies, SPACE/ID.
	ALTER TABLE workspace ADD COLUMN avatar TEXT NOT NULL DEFAULT '';
	ALTER TABLE workspace ADD COLUMN photo TEXT NOT NULL DEFAULT '';
	ALTER TABLE project ADD COLUMN avatar TEXT NOT NULL DEFAULT '';
	ALTER TABLE project ADD COLUMN photo TEXT NOT NULL DEFAULT '';
	ALTER TABLE role ADD COLUMN avatar TEXT NOT NULL DEFAULT '';
	ALTER TABLE role ADD COLUMN photo TEXT NOT NULL DEFAULT '';
	ALTER TABLE channel ADD COLUMN remote_avatar TEXT NOT NULL DEFAULT '';`,
	`-- protocol is what the Kandoo over there spoke last. Without the chat in it
	-- chat envelopes wait: an older one would drop them and say that they arrived.
	ALTER TABLE device ADD COLUMN protocol INTEGER NOT NULL DEFAULT 1;
	ALTER TABLE outbox ADD COLUMN chat_id TEXT NOT NULL DEFAULT '';
	-- A part of a chat that the user gave to the agent of a role.
	CREATE TABLE handover (
		id         TEXT PRIMARY KEY,
		role_id    TEXT NOT NULL REFERENCES role(id) ON DELETE CASCADE,
		body       TEXT NOT NULL,
		taken      INTEGER NOT NULL DEFAULT 0,
		session    TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	);
	-- What the user and a peer write to each other. No agent reads it.
	CREATE TABLE chat (
		id          TEXT PRIMARY KEY,
		peer_id     TEXT NOT NULL REFERENCES peer(id) ON UPDATE CASCADE ON DELETE CASCADE,
		mine        INTEGER NOT NULL,
		body        TEXT NOT NULL,
		reply_to    TEXT NOT NULL,
		voice       INTEGER NOT NULL,
		status      TEXT NOT NULL,
		file_id     TEXT NOT NULL,
		file_name   TEXT NOT NULL,
		file_size   INTEGER NOT NULL,
		file_sha256 TEXT NOT NULL,
		file_here   INTEGER NOT NULL,
		handover    TEXT NOT NULL DEFAULT '',
		created_at  INTEGER NOT NULL
	);
	CREATE INDEX chat_by_peer ON chat (peer_id, created_at);`,
	`ALTER TABLE chat ADD COLUMN heard TEXT NOT NULL DEFAULT '';`,
	`-- A named stretch of a chat: from behind one message to behind another.
	CREATE TABLE topic (
		id         TEXT PRIMARY KEY,
		peer_id    TEXT NOT NULL REFERENCES peer(id) ON UPDATE CASCADE ON DELETE CASCADE,
		name       TEXT NOT NULL,
		channel_id TEXT NOT NULL,
		after_id   TEXT NOT NULL,
		after_at   INTEGER NOT NULL,
		until_id   TEXT NOT NULL DEFAULT '',
		until_at   INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX topic_by_peer ON topic (peer_id);`,
	`-- The card at the other end of a channel as a session read it last.
	CREATE TABLE card_read (
		role_id    TEXT NOT NULL REFERENCES role(id) ON DELETE CASCADE,
		session    TEXT NOT NULL,
		channel_id TEXT NOT NULL REFERENCES channel(id) ON DELETE CASCADE,
		card       TEXT NOT NULL,
		PRIMARY KEY (role_id, session, channel_id)
	);
	-- That card changed; session is who was told, NULL for nobody yet.
	CREATE TABLE card_news (
		id         TEXT PRIMARY KEY,
		channel_id TEXT NOT NULL REFERENCES channel(id) ON DELETE CASCADE,
		role_id    TEXT NOT NULL REFERENCES role(id) ON DELETE CASCADE,
		session    TEXT,
		created_at INTEGER NOT NULL,
		UNIQUE (channel_id, role_id)
	);`,
	`ALTER TABLE session ADD COLUMN name TEXT NOT NULL DEFAULT '';
	ALTER TABLE role ADD COLUMN default_session TEXT NOT NULL DEFAULT '';
	-- The process of the default session when it ended, to know it again after /clear.
	ALTER TABLE role ADD COLUMN default_pid INTEGER NOT NULL DEFAULT 0;`,
	`ALTER TABLE chat ADD COLUMN call TEXT NOT NULL DEFAULT '';
	ALTER TABLE chat ADD COLUMN call_secs INTEGER NOT NULL DEFAULT 0;`,
	`-- The board: work for the agents, each on the device of the role that does it.
	ALTER TABLE message ADD COLUMN checks TEXT NOT NULL DEFAULT '[]';
	CREATE TABLE job (
		id         TEXT PRIMARY KEY,
		num        INTEGER NOT NULL,
		project_id TEXT NOT NULL REFERENCES project(id),
		role_id    TEXT NOT NULL,
		from_role  TEXT NOT NULL,
		manual     INTEGER NOT NULL,
		message_id TEXT NOT NULL,
		title      TEXT NOT NULL,
		body       TEXT NOT NULL,
		checks     TEXT NOT NULL,
		steps      TEXT NOT NULL DEFAULT '[]',
		files      TEXT NOT NULL,
		urgent     INTEGER NOT NULL,
		after_id   TEXT NOT NULL,
		state      TEXT NOT NULL,
		reason     TEXT NOT NULL DEFAULT '',
		for_user   INTEGER NOT NULL DEFAULT 0,
		asked      INTEGER NOT NULL DEFAULT 0,
		session    TEXT NOT NULL DEFAULT '',
		rounds     INTEGER NOT NULL DEFAULT 0,
		worked     INTEGER NOT NULL DEFAULT 0,
		since      INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		started_at INTEGER NOT NULL DEFAULT 0,
		done_at    INTEGER NOT NULL DEFAULT 0,
		device_id  TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX job_by_project ON job (project_id, num);
	CREATE INDEX job_by_message ON job (message_id);
	-- The talk and the history of a job. tell is the session that has to hear a line.
	CREATE TABLE job_log (
		id     TEXT PRIMARY KEY,
		job_id TEXT NOT NULL REFERENCES job(id) ON DELETE CASCADE,
		at     INTEGER NOT NULL,
		who    TEXT NOT NULL,
		kind   TEXT NOT NULL,
		state  TEXT NOT NULL,
		text   TEXT NOT NULL,
		tell   TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX job_log_by_job ON job_log (job_id, id);`,
	`-- A job can wait for several things; after_id stays empty from here on.
	ALTER TABLE job ADD COLUMN waits TEXT NOT NULL DEFAULT '[]';
	UPDATE job SET waits = json_array(json_object('Job', after_id, 'Message', '',
		'Over', CASE WHEN EXISTS (SELECT 1 FROM job b WHERE b.id = job.after_id AND b.state NOT IN ('done', 'dropped')) THEN '' ELSE 'ok' END,
		'Name', COALESCE((SELECT '#' || b.num || ' ' || b.title FROM job b WHERE b.id = job.after_id), ''))) WHERE after_id <> '';
	UPDATE job SET after_id = '';
	-- What the session that works on it asks the user, null for nothing.
	ALTER TABLE job ADD COLUMN ask TEXT NOT NULL DEFAULT 'null';`,
	`-- The place the user gave a job at the front of its line, 0 for none.
	ALTER TABLE job ADD COLUMN rank INTEGER NOT NULL DEFAULT 0;
	-- The role takes one job after another without being told.
	ALTER TABLE role ADD COLUMN nonstop INTEGER NOT NULL DEFAULT 0;`,
	`-- Whether the peer of a share sees the tasks in it, '' while the user was not
	-- asked, and what the peer says about their own.
	ALTER TABLE share ADD COLUMN board TEXT NOT NULL DEFAULT '';
	ALTER TABLE share ADD COLUMN their_board TEXT NOT NULL DEFAULT '';
	-- The colleague who asked for a job, or whose role did.
	ALTER TABLE job ADD COLUMN from_peer TEXT NOT NULL DEFAULT '';
	UPDATE job SET from_peer = COALESCE((SELECT c.peer_id FROM message m JOIN channel c ON c.id = m.channel_id WHERE m.id = job.message_id), '');
	-- Copies of the cards that colleagues have, as they came.
	CREATE TABLE far_job (
		share_id   TEXT NOT NULL REFERENCES share(id) ON DELETE CASCADE,
		id         TEXT NOT NULL,
		project_id TEXT NOT NULL,
		message_id TEXT NOT NULL,
		data       TEXT NOT NULL,
		seen       INTEGER NOT NULL, -- the user knows that it was dropped
		PRIMARY KEY (share_id, id)
	);
	CREATE INDEX far_job_by_message ON far_job (message_id);
	-- What one person wants changed about a card that the other has.
	CREATE TABLE job_wish (
		id       TEXT PRIMARY KEY,
		share_id TEXT NOT NULL REFERENCES share(id) ON DELETE CASCADE,
		job_id   TEXT NOT NULL,
		here     INTEGER NOT NULL,
		kind     TEXT NOT NULL,
		who      TEXT NOT NULL,
		body     TEXT NOT NULL,
		status   TEXT NOT NULL,
		reason   TEXT NOT NULL,
		at       INTEGER NOT NULL
	);`,
	`-- The role of a peer who asked with one that they do not share.
	ALTER TABLE ask ADD COLUMN guest TEXT NOT NULL DEFAULT '{}';`,
	`-- The user as the end of a line, one row for each project, and the same at the
	-- other end of a channel.
	ALTER TABLE role ADD COLUMN person INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE channel ADD COLUMN remote_person INTEGER NOT NULL DEFAULT 0;`,
	`-- A share that one end offers and the other has not agreed to, or not told yet.
	CREATE TABLE invite (
		id           TEXT PRIMARY KEY,
		peer_id      TEXT NOT NULL REFERENCES peer(id) ON DELETE CASCADE,
		device_id    TEXT NOT NULL,
		here         INTEGER NOT NULL,
		workspace_id TEXT NOT NULL,
		project_id   TEXT NOT NULL,
		part         TEXT NOT NULL,
		test         INTEGER NOT NULL,
		status       TEXT NOT NULL
	);`,
	`-- The finished task that a new one goes on from.
	ALTER TABLE job ADD COLUMN follows TEXT NOT NULL DEFAULT '';
	CREATE INDEX job_follows ON job (follows);
	-- The results whose asker was reminded to check them: since is when the check began.
	CREATE TABLE nudge (
		job_id  TEXT PRIMARY KEY,
		since   INTEGER NOT NULL,
		session TEXT NOT NULL
	);`,
}

func migrate(ctx context.Context, db *sql.DB) error {
	var done int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&done); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if done > len(migrations) {
		return fmt.Errorf("data folder was written by a newer Kandoo (schema %d, this one knows %d)", done, len(migrations))
	}
	for i := done; i < len(migrations); i++ {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		_, err = tx.ExecContext(ctx, migrations[i]+fmt.Sprintf(`; PRAGMA user_version = %d`, i+1))
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
	}
	return nil
}
