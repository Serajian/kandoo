package core

import (
	"cmp"
	"context"
	"fmt"
	"time"
)

// Device is another computer with Kandoo, of a peer or of the user.
type Device struct {
	ID       string
	PeerID   string // empty for the user's own
	Name     string
	Node     string // its address; empty when only that device can dial
	Version  string
	Problem  string // why the two cannot talk, see the Problem constants
	LastSeen time.Time
}

// The two versions have no protocol in common, and one side has to update.
const (
	ProblemUpdateHere  = "update.here"
	ProblemUpdateThere = "update.there"
)

const settingDeviceID = "device_id"

// DeviceID names this computer for all others.
func (c *Core) DeviceID() string { return c.deviceID }

func (c *Core) loadDeviceID(ctx context.Context) error {
	id, err := c.Setting(ctx, settingDeviceID)
	if err != nil {
		return err
	}
	if id == "" {
		id = newID()
		if err := c.SetSetting(ctx, settingDeviceID, id); err != nil {
			return err
		}
	}
	c.deviceID = id
	return nil
}

func (c *Core) Devices(ctx context.Context) ([]Device, error) { return devices(ctx, c.db, ``) }

func (c *Core) Device(ctx context.Context, id string) (Device, error) {
	all, err := devices(ctx, c.db, `WHERE id = ?`, id)
	return one(all, err, "device")
}

func devices(ctx context.Context, q querier, where string, args ...any) ([]Device, error) {
	return list(ctx, q, func(scan func(...any) error) (Device, error) {
		var d Device
		var seen int64
		err := scan(&d.ID, &d.PeerID, &d.Name, &d.Node, &d.Version, &d.Problem, &seen)
		if seen > 0 {
			d.LastSeen = time.UnixMilli(seen)
		}
		return d, err
	}, `SELECT id, COALESCE(peer_id, ''), name, node, version, problem, last_seen FROM device `+where, args...)
}

// saveDevice keeps an address that is known when the new entry brings none. An
// id that belongs to somebody else already is refused.
func saveDevice(ctx context.Context, q querier, d Device) error {
	known, err := devices(ctx, q, `WHERE id = ?`, d.ID)
	if err != nil {
		return err
	}
	if len(known) > 0 {
		if known[0].PeerID != d.PeerID {
			return fmt.Errorf("device of somebody else: %w", ErrNotAllowed)
		}
		d.Name, d.Node, d.Version = cmp.Or(d.Name, known[0].Name), cmp.Or(d.Node, known[0].Node), cmp.Or(d.Version, known[0].Version)
	}
	_, err = q.ExecContext(ctx, `INSERT INTO device (id, peer_id, name, node, version) VALUES (?, NULLIF(?, ''), ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, node = excluded.node, version = excluded.version`, d.ID, d.PeerID, d.Name, d.Node, d.Version)
	return err
}

// SawDevice notes the last contact with a device, and what stood in the way.
func (c *Core) SawDevice(ctx context.Context, id, version, problem string) error {
	return c.update(ctx, `UPDATE device SET last_seen = ?, version = ?, problem = ? WHERE id = ?`, c.now().UnixMilli(), version, problem, id)
}

// Knows finds a device that may talk to this one. Somebody who is blocked still
// may: they have to learn that their channels are closed.
func (c *Core) Knows(ctx context.Context, personID, deviceID string) (Device, error) {
	d, err := c.Device(ctx, deviceID)
	if err != nil {
		return d, err
	}
	if d.PeerID == "" {
		if personID != c.Identity().ID() {
			return d, fmt.Errorf("device of the user: %w", ErrNotAllowed)
		}
		return d, nil
	}
	if d.PeerID != personID {
		return d, fmt.Errorf("device of somebody else: %w", ErrNotAllowed)
	}
	return d, nil
}
