package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Agent string

const (
	Claude Agent = "claude"
	Codex  Agent = "codex"
)

type Workspace struct {
	ID, Name, Note string
}

type Project struct {
	ID          string
	WorkspaceID string // empty when the project sits in no workspace
	Name        string
}

// Role is one folder with a mailbox.
type Role struct {
	ID           string
	ProjectID    string
	Name         string
	Folder       string
	Agents       []Agent
	DefaultAgent Agent
	Card         string
	OpenSession  bool // start a session when a message lands and none is open
}

type NewRole struct {
	ProjectID string
	Name      string // the folder's own name when empty
	Folder    string
	Agents    []Agent
}

func (c *Core) AddWorkspace(ctx context.Context, name, note string) (Workspace, error) {
	w := Workspace{ID: newID(), Name: strings.TrimSpace(name), Note: strings.TrimSpace(note)}
	if w.Name == "" {
		return Workspace{}, fmt.Errorf("workspace name is empty: %w", ErrInvalid)
	}
	_, err := c.db.ExecContext(ctx, `INSERT INTO workspace (id, name, note) VALUES (?, ?, ?)`, w.ID, w.Name, w.Note)
	return w, err
}

func (c *Core) Workspaces(ctx context.Context) ([]Workspace, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT id, name, note FROM workspace ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workspace
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.Name, &w.Note); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (c *Core) AddProject(ctx context.Context, name, workspaceID string) (Project, error) {
	p := Project{ID: newID(), WorkspaceID: workspaceID, Name: strings.TrimSpace(name)}
	if p.Name == "" {
		return Project{}, fmt.Errorf("project name is empty: %w", ErrInvalid)
	}
	_, err := c.db.ExecContext(ctx,
		`INSERT INTO project (id, workspace_id, name) VALUES (?, NULLIF(?, ''), ?)`, p.ID, p.WorkspaceID, p.Name)
	return p, err
}

func (c *Core) Projects(ctx context.Context) ([]Project, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT id, COALESCE(workspace_id, ''), name FROM project ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddRole gives a folder a mailbox.
func (c *Core) AddRole(ctx context.Context, n NewRole) (Role, error) {
	folder, err := cleanFolder(n.Folder)
	if err != nil {
		return Role{}, err
	}
	r := Role{ID: newID(), ProjectID: n.ProjectID, Name: strings.TrimSpace(n.Name), Folder: folder}
	if r.Name == "" {
		r.Name = filepath.Base(folder)
	}
	var claude, codex bool
	for _, a := range n.Agents {
		switch a {
		case Claude:
			claude = true
		case Codex:
			codex = true
		default:
			return Role{}, fmt.Errorf("agent %q: %w", a, ErrInvalid)
		}
	}
	if !claude && !codex {
		return Role{}, fmt.Errorf("a role needs at least one agent: %w", ErrInvalid)
	}
	r.Agents = agentList(claude, codex)
	r.DefaultAgent = r.Agents[0]

	err = c.inTx(ctx, func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE folder = ?)`, folder).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("folder %s already has a mailbox: %w", folder, ErrConflict)
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO role (id, project_id, name, folder, claude, codex, default_agent) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			r.ID, r.ProjectID, r.Name, r.Folder, claude, codex, r.DefaultAgent)
		return err
	})
	if err != nil {
		return Role{}, err
	}
	return r, nil
}

const roleColumns = `id, project_id, name, folder, claude, codex, default_agent, card, open_session`

func scanRole(scan func(...any) error) (Role, error) {
	var r Role
	var claude, codex bool
	err := scan(&r.ID, &r.ProjectID, &r.Name, &r.Folder, &claude, &codex, &r.DefaultAgent, &r.Card, &r.OpenSession)
	r.Agents = agentList(claude, codex)
	return r, err
}

func (c *Core) Roles(ctx context.Context) ([]Role, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT `+roleColumns+` FROM role ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Role
	for rows.Next() {
		r, err := scanRole(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (c *Core) Role(ctx context.Context, id string) (Role, error) {
	return c.roleWhere(ctx, `id = ?`, id)
}

// RoleByFolder finds the role a session belongs to. A session may have been
// started in a subfolder, so the nearest parent with a mailbox wins.
func (c *Core) RoleByFolder(ctx context.Context, dir string) (Role, error) {
	dir, err := cleanFolder(dir)
	if err != nil {
		return Role{}, err
	}
	for {
		r, err := c.roleWhere(ctx, `folder = ?`, dir)
		if !errors.Is(err, ErrNotFound) {
			return r, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Role{}, ErrNotFound
		}
		dir = parent
	}
}

func (c *Core) roleWhere(ctx context.Context, cond string, arg any) (Role, error) {
	r, err := scanRole(c.db.QueryRowContext(ctx, `SELECT `+roleColumns+` FROM role WHERE `+cond, arg).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Role{}, fmt.Errorf("role: %w", ErrNotFound)
	}
	return r, err
}

func (c *Core) RenameRole(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("role name is empty: %w", ErrInvalid)
	}
	return mustAffect(c.db.ExecContext(ctx, `UPDATE role SET name = ? WHERE id = ?`, name, id))
}

func (c *Core) SetDefaultAgent(ctx context.Context, id string, a Agent) error {
	return mustAffect(c.db.ExecContext(ctx,
		`UPDATE role SET default_agent = ?1 WHERE id = ?2 AND ((?1 = 'claude' AND claude) OR (?1 = 'codex' AND codex))`, a, id))
}

func (c *Core) SetOpenSession(ctx context.Context, id string, on bool) error {
	return mustAffect(c.db.ExecContext(ctx, `UPDATE role SET open_session = ? WHERE id = ?`, on, id))
}

func (c *Core) SetCard(ctx context.Context, id, card string) error {
	return mustAffect(c.db.ExecContext(ctx, `UPDATE role SET card = ? WHERE id = ?`, strings.TrimSpace(card), id))
}

func agentList(claude, codex bool) []Agent {
	var out []Agent
	if claude {
		out = append(out, Claude)
	}
	if codex {
		out = append(out, Codex)
	}
	return out
}

// cleanFolder resolves links, so one folder cannot get two mailboxes under two
// names (/tmp and /private/tmp on a Mac).
func cleanFolder(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("folder %q is not an absolute path: %w", dir, ErrInvalid)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("folder %s: %w", dir, err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", fmt.Errorf("folder %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder: %w", dir, ErrInvalid)
	}
	return real, nil
}
