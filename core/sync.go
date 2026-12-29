package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The devices of a user show each other what they own. Every row belongs to
// one device, which sends the others what they lack; nobody else changes it.

// Row is one line of a table on its way to another device of the user. A row
// without data was deleted.
type Row struct {
	Table string          `json:"t"`
	Key   string          `json:"k"`
	Data  json.RawMessage `json:"d,omitempty"`
}

type syncTable struct {
	name  string
	keys  []string
	local []string // columns that mean something else on every device
	owned string   // condition for the rows of device ?1
	stays bool     // never deleted by a sync
}

const (
	ownedRoles    = `(SELECT id FROM role WHERE device_id = ?1)`
	ownedChannels = `(SELECT channel_id FROM side WHERE role_id IN ` + ownedRoles + `)`
)

// syncTables are in the order in which rows refer to each other.
var syncTables = []syncTable{
	{name: "workspace", keys: []string{"id"}, local: []string{"device_id"}, owned: `device_id = ?1`},
	{name: "project", keys: []string{"id"}, local: []string{"device_id"}, owned: `device_id = ?1`},
	{name: "project_link", keys: []string{"a", "b"}, owned: `a IN (SELECT id FROM project WHERE device_id = ?1)`},
	{name: "role", keys: []string{"id"}, local: []string{"device_id"}, owned: `device_id = ?1`, stays: true},
	{name: "peer", keys: []string{"id"}, local: []string{"blocked"}, owned: `id IN (SELECT peer_id FROM channel WHERE id IN ` + ownedChannels + `)`, stays: true},
	{name: "channel", keys: []string{"id"}, owned: `id IN ` + ownedChannels, stays: true},
	{name: "side", keys: []string{"channel_id", "role_id"}, owned: `role_id IN ` + ownedRoles, stays: true},
	{name: "session", keys: []string{"id"}, owned: `role_id IN ` + ownedRoles},
	{name: "message", keys: []string{"id"}, owned: `channel_id IN ` + ownedChannels},
	{name: "reminder", keys: []string{"id"}, owned: `message_id IN (SELECT id FROM message WHERE channel_id IN ` + ownedChannels + `)`},
	{name: "attachment", keys: []string{"id"}, local: []string{"here"}, owned: `message_id <> '' AND channel_id IN ` + ownedChannels},
	{name: "job", keys: []string{"id"}, local: []string{"device_id"}, owned: `device_id = ?1`},
	{name: "job_log", keys: []string{"id"}, owned: `job_id IN (SELECT id FROM job WHERE device_id = ?1)`},
}

func (t syncTable) read(ctx context.Context, q querier, device string) (map[string]map[string]any, error) {
	rows, err := q.QueryContext(ctx, `SELECT * FROM `+t.name+` WHERE `+t.owned, device)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, col := range cols {
			if !slices.Contains(t.local, col) {
				row[col] = vals[i]
			}
		}
		out[t.key(row)] = row
	}
	return out, rows.Err()
}

func (t syncTable) key(row map[string]any) string {
	parts := make([]string, len(t.keys))
	for i, k := range t.keys {
		parts[i] = fmt.Sprint(row[k])
	}
	return strings.Join(parts, "|")
}

func hashRow(data []byte) string {
	h := sha256.Sum256(data)
	return base64.RawStdEncoding.EncodeToString(h[:9])
}

// SyncState is what this device has of another one, as a hash for each row.
func (c *Core) SyncState(ctx context.Context, device string) (map[string]string, error) {
	have := map[string]string{}
	for _, t := range syncTables {
		rows, err := t.read(ctx, c.db, device)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", t.name, err)
		}
		for key, row := range rows {
			have[t.name+"/"+key] = hashRow([]byte(toJSON(row)))
		}
	}
	return have, nil
}

// SyncDiff lists what another device lacks of this one and updates have.
//
// shortcut: it hashes every own row each time, keep a change log if that gets
// slow with many thousand messages.
func (c *Core) SyncDiff(ctx context.Context, have map[string]string) ([]Row, error) {
	var out []Row
	left := maps.Clone(have)
	for _, t := range syncTables {
		rows, err := t.read(ctx, c.db, "")
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", t.name, err)
		}
		for _, key := range slices.Sorted(maps.Keys(rows)) {
			data := []byte(toJSON(rows[key]))
			name, hash := t.name+"/"+key, hashRow(data)
			delete(left, name)
			if have[name] != hash {
				have[name] = hash
				out = append(out, Row{Table: t.name, Key: key, Data: data})
			}
		}
	}
	for _, t := range slices.Backward(syncTables) {
		for _, name := range slices.Sorted(maps.Keys(left)) {
			if key, ok := strings.CutPrefix(name, t.name+"/"); ok {
				delete(have, name)
				if !t.stays {
					out = append(out, Row{Table: t.name, Key: key})
				}
			}
		}
	}
	return out, nil
}

// SyncApply stores what another device of the user sent about itself.
func (c *Core) SyncApply(ctx context.Context, device string, rows []Row) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		for _, r := range rows {
			i := slices.IndexFunc(syncTables, func(t syncTable) bool { return t.name == r.Table })
			if i < 0 {
				continue // a newer Kandoo may know more
			}
			if err := applyRow(ctx, tx, syncTables[i], device, r); err != nil {
				return fmt.Errorf("%s %s: %w", r.Table, r.Key, err)
			}
		}
		return nil
	})
}

func applyRow(ctx context.Context, tx *sql.Tx, t syncTable, device string, r Row) error {
	var where []string
	args := []any{device}
	for i, part := range strings.SplitN(r.Key, "|", len(t.keys)) {
		where = append(where, fmt.Sprintf("%s = ?%d", t.keys[i], i+2))
		args = append(args, part)
	}
	if len(where) != len(t.keys) {
		return fmt.Errorf("key %q: %w", r.Key, ErrInvalid)
	}
	if r.Data == nil {
		if t.stays {
			return nil
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM `+t.name+` WHERE `+strings.Join(where, " AND ")+` AND `+t.owned, args...)
		return err
	}
	var row map[string]any
	dec := json.NewDecoder(bytes.NewReader(r.Data))
	dec.UseNumber()
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if t.key(row) != r.Key {
		return fmt.Errorf("the key does not fit the row: %w", ErrInvalid)
	}
	cols, err := list(ctx, tx, scanString, `SELECT name FROM pragma_table_info(?)`, t.name)
	if err != nil {
		return err
	}
	var names, marks, sets []string
	var vals []any
	add := func(col string, v any) {
		names, vals = append(names, col), append(vals, v)
		marks = append(marks, "?")
		if !slices.Contains(t.keys, col) {
			sets = append(sets, col+" = excluded."+col)
		}
	}
	for _, col := range cols {
		v, ok := row[col]
		if col == "device_id" {
			add(col, device)
			continue
		}
		if !ok || slices.Contains(t.local, col) {
			continue
		}
		if n, isNumber := v.(json.Number); isNumber {
			if v, err = n.Int64(); err != nil {
				return fmt.Errorf("%s: %w", col, ErrInvalid)
			}
		}
		add(col, v)
	}
	query := `INSERT INTO ` + t.name + ` (` + strings.Join(names, ", ") + `) VALUES (` + strings.Join(marks, ", ") + `)
		ON CONFLICT (` + strings.Join(t.keys, ", ") + `) DO `
	if len(sets) == 0 {
		query += `NOTHING` // the key is all there is
	} else {
		query += `UPDATE SET ` + strings.Join(sets, ", ")
	}
	if slices.Contains(t.local, "device_id") {
		query += ` WHERE device_id = excluded.device_id` // never over a row of another device
	}
	_, err = tx.ExecContext(ctx, query, vals...)
	return err
}
