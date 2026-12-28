package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ProjectLink says that two projects of a workspace belong together: each shows
// the roles of the other, so that the user can open channels between them. It
// carries no messages itself.
type ProjectLink struct{ A, B string }

func (c *Core) ProjectLinks(ctx context.Context) ([]ProjectLink, error) {
	return list(ctx, c.db, func(scan func(...any) error) (ProjectLink, error) {
		var l ProjectLink
		return l, scan(&l.A, &l.B)
	}, `SELECT a, b FROM project_link ORDER BY a, b`)
}

// LinkProjects joins two projects of one workspace. Doing it twice changes nothing.
func (c *Core) LinkProjects(ctx context.Context, a, b string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error { return linkProjects(ctx, tx, a, b) })
}

func linkProjects(ctx context.Context, tx *sql.Tx, a, b string) error {
	var fits bool
	err := tx.QueryRowContext(ctx, `SELECT x.id <> y.id AND x.workspace_id IS NOT NULL AND x.workspace_id IS y.workspace_id
		FROM project x, project y WHERE x.id = ? AND y.id = ? AND NOT x.removed AND NOT y.removed AND x.device_id = '' AND y.device_id = ''`, a, b).Scan(&fits)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("project: %w", ErrNotFound)
	}
	if err != nil {
		return err
	}
	if !fits {
		return fmt.Errorf("these projects share no workspace: %w", ErrNotAllowed)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO project_link (a, b) VALUES (?, ?) ON CONFLICT DO NOTHING`, min(a, b), max(a, b))
	return err
}

// UnlinkProjects parts two projects. Their channels have to be closed before,
// so that none disappears without the user having said so.
func (c *Core) UnlinkProjects(ctx context.Context, a, b string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		var open int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM channel c
			JOIN side x ON x.channel_id = c.id JOIN role r ON r.id = x.role_id AND r.project_id = ?
			JOIN side y ON y.channel_id = c.id JOIN role s ON s.id = y.role_id AND s.project_id = ?
			WHERE c.status = 'open'`, a, b).Scan(&open); err != nil {
			return err
		}
		if open > 0 {
			return fmt.Errorf("%d channels are open between these projects: %w", open, ErrConflict)
		}
		return mustAffect(tx.ExecContext(ctx, `DELETE FROM project_link WHERE a = ? AND b = ?`, min(a, b), max(a, b)))
	})
}

// dropLinks removes the links of projects that no longer share a workspace.
func dropLinks(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM project_link WHERE NOT EXISTS (SELECT 1 FROM project x JOIN project y ON y.workspace_id = x.workspace_id
		WHERE x.id = a AND y.id = b AND NOT x.removed AND NOT y.removed)`)
	return err
}
