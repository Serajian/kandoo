package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Agent string

const (
	Claude Agent = "claude"
	Codex  Agent = "codex"
)

// HomeVar is the variable that sends an agent to another config folder. Each
// one has its own sign-in, so it is how people run several Claudes.
func (a Agent) HomeVar() string {
	if a == Codex {
		return "CODEX_HOME"
	}
	return "CLAUDE_CONFIG_DIR"
}

type Workspace struct {
	ID, Name, Note string
	AskIn          bool
	FileCapMB      int
	Notify         bool
	InviteOther    bool   // invites from my own other workspaces are welcome
	DeviceID       string // the device of the user that owns it, "" for this one
	Avatar, Photo  string
}

// Project defaults that are nil come from the workspace.
type Project struct {
	ID          string
	WorkspaceID string // empty when the project sits in no workspace
	Name        string
	AskIn       *bool
	AskOut      *bool
	FileCapMB   *int
	DeviceID    string
	Avatar      string
	Photo       string
}

// Role is one folder with a mailbox.
type Role struct {
	ID             string
	ProjectID      string
	Name           string
	Folder         string
	Agents         []Agent
	DefaultAgent   Agent
	Home           string // the config folder DefaultAgent starts with, "" for its usual one
	Card           string
	CardNew        string // what the agent wants the card to say, until the user decides
	CardDirect     bool   // the agent may publish the card by itself
	OpenSession    bool   // start a session when a message lands and none is open
	Nonstop        bool   // take the next job of the board once one ends
	DefaultSession string // gets the messages while it is open, "" for the last active one
	DoneMessage    bool   // notify when work from a message ends
	DoneDirect     bool   // notify when the user's own work ends
	InstallError   string
	Removed        bool
	DeviceID       string // the device that has the folder, "" for this one
	Avatar         string
	Photo          string
	Person         bool // no folder, but the user themself; it counts as removed
}

type NewRole struct {
	ProjectID string
	Name      string // the folder's own name when empty
	Folder    string
	Agents    []Agent
	Home      string // of the first agent
}

func (c *Core) AddWorkspace(ctx context.Context, name, note string) (Workspace, error) {
	w := Workspace{ID: newID(), Name: strings.TrimSpace(name), Note: strings.TrimSpace(note), AskIn: true, FileCapMB: 50, Notify: true}
	if w.Name == "" {
		return Workspace{}, fmt.Errorf("workspace name is empty: %w", ErrInvalid)
	}
	return w, c.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO workspace (id, name, note) VALUES (?, ?, ?)`, w.ID, w.Name, w.Note); err != nil {
			return err
		}
		return c.record(ctx, tx, ChannelTopic, "workspace.created", "", w.Name)
	})
}

// SetWorkspace saves everything about a workspace but its id.
func (c *Core) SetWorkspace(ctx context.Context, w Workspace) error {
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" || w.FileCapMB <= 0 {
		return fmt.Errorf("workspace needs a name and a file cap: %w", ErrInvalid)
	}
	return c.update(ctx, `UPDATE workspace SET name = ?, note = ?, ask_in = ?, file_cap_mb = ?, notify = ?, invite_other = ? WHERE id = ?`,
		w.Name, strings.TrimSpace(w.Note), w.AskIn, w.FileCapMB, w.Notify, w.InviteOther, w.ID)
}

// RemoveWorkspace leaves its projects without a workspace.
func (c *Core) RemoveWorkspace(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		lost, err := lostChannels(ctx, tx, projectIDs(ctx, tx, id), "")
		if err != nil {
			return err
		}
		if err := setLegacy(ctx, tx, lost); err != nil {
			return err
		}
		if _, err := c.endShares(ctx, tx, `workspace_id = ?`, id); err != nil {
			return err
		}
		if err := mustAffect(tx.ExecContext(ctx, `DELETE FROM workspace WHERE id = ?`, id)); err != nil {
			return err
		}
		return dropLinks(ctx, tx)
	})
}

func (c *Core) Workspaces(ctx context.Context) ([]Workspace, error) {
	return list(ctx, c.db, func(scan func(...any) error) (Workspace, error) {
		var w Workspace
		return w, scan(&w.ID, &w.Name, &w.Note, &w.AskIn, &w.FileCapMB, &w.Notify, &w.InviteOther, &w.DeviceID, &w.Avatar, &w.Photo)
	}, `SELECT id, name, note, ask_in, file_cap_mb, notify, invite_other, device_id, avatar, photo FROM workspace ORDER BY id`)
}

func (c *Core) AddProject(ctx context.Context, name, workspaceID string) (Project, error) {
	p := Project{ID: newID(), WorkspaceID: workspaceID, Name: strings.TrimSpace(name)}
	if p.Name == "" {
		return Project{}, fmt.Errorf("project name is empty: %w", ErrInvalid)
	}
	return p, c.update(ctx, `INSERT INTO project (id, workspace_id, name) VALUES (?, NULLIF(?, ''), ?)`, p.ID, p.WorkspaceID, p.Name)
}

// SetProject saves the name and the defaults of a project.
func (c *Core) SetProject(ctx context.Context, p Project) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || (p.FileCapMB != nil && *p.FileCapMB <= 0) {
		return fmt.Errorf("project needs a name and a file cap: %w", ErrInvalid)
	}
	return c.update(ctx, `UPDATE project SET name = ?, ask_in = ?, ask_out = ?, file_cap_mb = ? WHERE id = ?`,
		p.Name, p.AskIn, p.AskOut, p.FileCapMB, p.ID)
}

func (c *Core) Projects(ctx context.Context) ([]Project, error) {
	return list(ctx, c.db, func(scan func(...any) error) (Project, error) {
		var p Project
		return p, scan(&p.ID, &p.WorkspaceID, &p.Name, &p.AskIn, &p.AskOut, &p.FileCapMB, &p.DeviceID, &p.Avatar, &p.Photo)
	}, `SELECT id, COALESCE(workspace_id, ''), name, ask_in, ask_out, file_cap_mb, device_id, avatar, photo FROM project WHERE NOT removed ORDER BY id`)
}

// projectIDs answers with nothing on an error; the next statement of the same
// transaction then fails with it.
func projectIDs(ctx context.Context, q querier, workspaceID string) []string {
	ids, _ := list(ctx, q, scanString, `SELECT id FROM project WHERE workspace_id = ? AND NOT removed`, workspaceID)
	return ids
}

func scanString(scan func(...any) error) (string, error) {
	var s string
	return s, scan(&s)
}

// LostChannels lists the channels between projects that would no longer share a
// workspace after a move.
func (c *Core) LostChannels(ctx context.Context, projects []string, workspaceID string) ([]string, error) {
	return lostChannels(ctx, c.db, projects, workspaceID)
}

func lostChannels(ctx context.Context, q querier, projects []string, workspaceID string) ([]string, error) {
	type link struct{ id, p1, w1, p2, w2 string }
	links, err := list(ctx, q, func(scan func(...any) error) (link, error) {
		var l link
		return l, scan(&l.id, &l.p1, &l.w1, &l.p2, &l.w2)
	}, `SELECT c.id, p1.id, COALESCE(p1.workspace_id, ''), p2.id, COALESCE(p2.workspace_id, '')
		FROM channel c
		JOIN side a ON a.channel_id = c.id JOIN side b ON b.channel_id = c.id AND b.role_id > a.role_id
		JOIN role r1 ON r1.id = a.role_id JOIN role r2 ON r2.id = b.role_id
		JOIN project p1 ON p1.id = r1.project_id JOIN project p2 ON p2.id = r2.project_id
		WHERE c.status = 'open' AND p1.id <> p2.id AND r1.device_id = '' AND r2.device_id = ''`)
	if err != nil {
		return nil, err
	}
	var lost []string
	for _, l := range links {
		m1, m2 := slices.Contains(projects, l.p1), slices.Contains(projects, l.p2)
		if m1 {
			l.w1 = workspaceID
		}
		if m2 {
			l.w2 = workspaceID
		}
		if (m1 || m2) && (l.w1 != l.w2 || l.w1 == "") {
			lost = append(lost, l.id)
		}
	}
	return lost, nil
}

func setLegacy(ctx context.Context, q querier, channels []string) error {
	for _, id := range channels {
		if _, err := q.ExecContext(ctx, `UPDATE channel SET legacy = 1 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// MoveProjects puts projects into a workspace, or into none. Channels that lose
// their shared workspace stay as exceptions with keep, and are closed without.
func (c *Core) MoveProjects(ctx context.Context, projects []string, workspaceID string, keep bool) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		lost, err := lostChannels(ctx, tx, projects, workspaceID)
		if err != nil {
			return err
		}
		for _, id := range projects {
			if err := mustAffect(tx.ExecContext(ctx, `UPDATE project SET workspace_id = NULLIF(?, '') WHERE id = ?`, workspaceID, id)); err != nil {
				return err
			}
		}
		if err := errors.Join(c.dropFarOutside(ctx, tx), dropLinks(ctx, tx)); err != nil {
			return err
		}
		if keep {
			return setLegacy(ctx, tx, lost)
		}
		for _, id := range lost {
			if err := c.closeChannel(ctx, tx, id, false); err != nil {
				return err
			}
		}
		return nil
	})
}

// AddRole gives a folder a mailbox.
func (c *Core) AddRole(ctx context.Context, n NewRole) (Role, error) {
	folder, err := cleanFolder(n.Folder)
	if err != nil {
		return Role{}, err
	}
	if err := checkHome(n.Home); err != nil {
		return Role{}, err
	}
	r := Role{ID: newID(), ProjectID: n.ProjectID, Name: strings.TrimSpace(n.Name), Folder: folder, Home: n.Home, DoneMessage: true, DoneDirect: true}
	if r.Name == "" {
		r.Name = filepath.Base(folder)
	}
	if len(n.Agents) == 0 {
		return Role{}, fmt.Errorf("a role needs at least one agent: %w", ErrInvalid)
	}
	for _, a := range n.Agents {
		if a != Claude && a != Codex {
			return Role{}, fmt.Errorf("agent %q: %w", a, ErrInvalid)
		}
	}
	claude, codex := slices.Contains(n.Agents, Claude), slices.Contains(n.Agents, Codex)
	r.Agents = agentList(claude, codex)
	r.DefaultAgent = r.Agents[0]

	return r, c.inTx(ctx, func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE folder = ? AND NOT removed AND device_id = '')`, folder).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("folder %s already has a mailbox: %w", folder, ErrConflict)
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO role (id, project_id, name, folder, claude, codex, default_agent, home) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID, r.ProjectID, r.Name, r.Folder, claude, codex, r.DefaultAgent, r.Home)
		return err
	})
}

func checkHome(dir string) error {
	if dir != "" && !filepath.IsAbs(dir) {
		return fmt.Errorf("config folder %q: %w", dir, ErrInvalid)
	}
	return nil
}

const roleColumns = `id, project_id, name, folder, claude, codex, default_agent, home, card, card_new, card_direct,
	open_session, nonstop, default_session, done_message, done_direct, install_error, removed, device_id, avatar, photo, person`

func scanRole(scan func(...any) error) (Role, error) {
	var r Role
	var claude, codex bool
	err := scan(&r.ID, &r.ProjectID, &r.Name, &r.Folder, &claude, &codex, &r.DefaultAgent, &r.Home, &r.Card, &r.CardNew, &r.CardDirect,
		&r.OpenSession, &r.Nonstop, &r.DefaultSession, &r.DoneMessage, &r.DoneDirect, &r.InstallError, &r.Removed, &r.DeviceID, &r.Avatar, &r.Photo, &r.Person)
	r.Agents = agentList(claude, codex)
	return r, err
}

// Roles lists removed roles too, because old messages still name them.
func (c *Core) Roles(ctx context.Context) ([]Role, error) {
	return list(ctx, c.db, scanRole, `SELECT `+roleColumns+` FROM role ORDER BY id`)
}

func (c *Core) Role(ctx context.Context, id string) (Role, error) { return role(ctx, c.db, id) }

func role(ctx context.Context, q querier, id string) (Role, error) {
	all, err := list(ctx, q, scanRole, `SELECT `+roleColumns+` FROM role WHERE id = ?`, id)
	return one(all, err, "role")
}

// RoleByFolder finds the role a session belongs to. A session may have been
// started in a subfolder, so the nearest parent with a mailbox wins.
func (c *Core) RoleByFolder(ctx context.Context, dir string) (Role, error) {
	dir, err := cleanFolder(dir)
	if err != nil {
		return Role{}, err
	}
	for {
		all, err := list(ctx, c.db, scanRole, `SELECT `+roleColumns+` FROM role WHERE folder = ? AND NOT removed AND device_id = ''`, dir)
		r, err := one(all, err, "role")
		if !errors.Is(err, ErrNotFound) {
			return r, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Role{}, fmt.Errorf("role: %w", ErrNotFound)
		}
		dir = parent
	}
}

// SetRole saves the name and the switches of a role. The card has its own way.
func (c *Core) SetRole(ctx context.Context, r Role) error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		return fmt.Errorf("role name is empty: %w", ErrInvalid)
	}
	old, err := c.Role(ctx, r.ID)
	if err != nil {
		return err
	}
	if !slices.Contains(old.Agents, r.DefaultAgent) {
		return fmt.Errorf("agent %q is not set up for this role: %w", r.DefaultAgent, ErrInvalid)
	}
	if r.DefaultAgent != old.DefaultAgent && r.Home == old.Home {
		r.Home = "" // it was one of the other agent
	}
	if err := checkHome(r.Home); err != nil {
		return err
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if err := mustAffect(tx.ExecContext(ctx, `UPDATE role SET name = ?, default_agent = ?, home = ?, card_direct = ?, open_session = ?, nonstop = ?, default_session = ?,
				done_message = ?, done_direct = ? WHERE id = ?`,
			r.Name, r.DefaultAgent, r.Home, r.CardDirect, r.OpenSession, r.Nonstop, r.DefaultSession, r.DoneMessage, r.DoneDirect, r.ID)); err != nil {
			return err
		}
		if r.Name == old.Name {
			return nil
		}
		if err := c.tellRoles(ctx, tx, r.ID); err != nil {
			return err
		}
		return c.tellCard(ctx, tx, r.ID)
	})
}

func (c *Core) SetInstallError(ctx context.Context, id, text string) error {
	return c.update(ctx, `UPDATE role SET install_error = ? WHERE id = ?`, text, id)
}

// SetCard publishes a card and drops what the agent had proposed.
func (c *Core) SetCard(ctx context.Context, id, card string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error { return c.setCard(ctx, tx, id, card) })
}

func (c *Core) setCard(ctx context.Context, tx *sql.Tx, id, card string) error {
	r, err := role(ctx, tx, id)
	if err != nil {
		return err
	}
	card = strings.TrimSpace(card)
	if err := mustAffect(tx.ExecContext(ctx, `UPDATE role SET card = ?, card_new = '' WHERE id = ?`, card, id)); err != nil {
		return err
	}
	if card == r.Card {
		return nil
	}
	if err := c.tellRoles(ctx, tx, id); err != nil {
		return err
	}
	if err := c.record(ctx, tx, ChannelTopic, "card.updated", id); err != nil {
		return err
	}
	return c.tellCard(ctx, tx, id)
}

// ProposeCard is how an agent changes the card. It reports whether the card is
// out already or waits for the user.
func (c *Core) ProposeCard(ctx context.Context, id, card string) (published bool, err error) {
	card = strings.TrimSpace(card)
	if card == "" {
		return false, fmt.Errorf("the card is empty: %w", ErrInvalid)
	}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		r, err := role(ctx, tx, id)
		if err != nil {
			return err
		}
		if published = r.CardDirect; published {
			return c.setCard(ctx, tx, id, card)
		}
		_, err = tx.ExecContext(ctx, `UPDATE role SET card_new = ? WHERE id = ?`, card, id)
		return err
	})
	return published, err
}

func (c *Core) RejectCard(ctx context.Context, id string) error {
	return c.update(ctx, `UPDATE role SET card_new = '' WHERE id = ?`, id)
}

// Undelivered counts what a removal of the role would throw away.
func (c *Core) Undelivered(ctx context.Context, roleID string) (channels, messages int, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM side s JOIN channel c ON c.id = s.channel_id WHERE s.role_id = ?1 AND c.status = 'open'
			AND NOT EXISTS (SELECT 1 FROM side x JOIN role p ON p.id = x.role_id WHERE x.channel_id = c.id AND p.person)),
		(SELECT count(*) FROM message WHERE to_role = ?1 AND status IN (?2, ?3) AND NOT wiped)`,
		roleID, Waiting, Approved).Scan(&channels, &messages)
	return channels, messages, err
}

// RemoveRole closes the mailbox of a folder with its channels.
func (c *Core) RemoveRole(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error { return c.removeRole(ctx, tx, id) })
}

func (c *Core) removeRole(ctx context.Context, tx *sql.Tx, id string) error {
	open, err := list(ctx, tx, scanString, `SELECT c.id FROM channel c JOIN side s ON s.channel_id = c.id
		WHERE s.role_id = ? AND c.status = 'open'`, id)
	if err != nil {
		return err
	}
	for _, ch := range open {
		if err := c.closeChannel(ctx, tx, ch, true); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session WHERE role_id = ?`, id); err != nil {
		return err
	}
	if err := dropAsks(ctx, tx, `role_id = ?`, id); err != nil {
		return err
	}
	if err := c.freeJobs(ctx, tx, id); err != nil {
		return err
	}
	return mustAffect(tx.ExecContext(ctx, `UPDATE role SET removed = 1 WHERE id = ? AND NOT removed`, id))
}

// RemoveProject removes a project with all its roles.
func (c *Core) RemoveProject(ctx context.Context, id string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		roles, err := list(ctx, tx, scanString, `SELECT id FROM role WHERE project_id = ? AND NOT removed AND device_id = ''`, id)
		if err != nil {
			return err
		}
		for _, r := range roles {
			if err := c.removeRole(ctx, tx, r); err != nil {
				return err
			}
		}
		if _, err := c.endShares(ctx, tx, `project_id = ?`, id); err != nil {
			return err
		}
		if err := mustAffect(tx.ExecContext(ctx, `UPDATE project SET removed = 1 WHERE id = ? AND NOT removed`, id)); err != nil {
			return err
		}
		if err := c.dropFarOutside(ctx, tx); err != nil {
			return err
		}
		return dropLinks(ctx, tx)
	})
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
