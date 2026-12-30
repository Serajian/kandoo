package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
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
	Protocol int    // what its Kandoo spoke last
	Problem  string // why the two cannot talk, see the Problem constants
	LastSeen time.Time
}

// The two versions have no protocol in common, and one side has to update.
const (
	ProblemUpdateHere  = "update.here"
	ProblemUpdateThere = "update.there"
)

// The first protocol with a chat in it, the first with topics in the chat, the
// first with calls, the first that says when it rings, the first with a shared
// board, the first that sends the files of tasks, the first in which a person can
// write without a role, and the first that shares without a link.
const (
	ProtocolChat    = 2
	ProtocolTopics  = 3
	ProtocolCalls   = 4
	ProtocolRings   = 5
	ProtocolBoard   = 6
	ProtocolFiles   = 7
	ProtocolLines   = 8
	ProtocolInvites = 9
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
		err := scan(&d.ID, &d.PeerID, &d.Name, &d.Node, &d.Version, &d.Problem, &d.Protocol, &seen)
		if seen > 0 {
			d.LastSeen = time.UnixMilli(seen)
		}
		return d, err
	}, `SELECT id, COALESCE(peer_id, ''), name, node, version, problem, protocol, last_seen FROM device `+where, args...)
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

// SawDevice notes the last contact with a device, what it speaks and what stood
// in the way.
func (c *Core) SawDevice(ctx context.Context, id, version string, protocol int, problem string) error {
	return c.update(ctx, `UPDATE device SET last_seen = ?, version = ?, protocol = ?, problem = ? WHERE id = ?`, c.now().UnixMilli(), version, protocol, problem, id)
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

// ErrElsewhere means that another device of the user owns the thing, and only
// that one can change it.
var ErrElsewhere = errors.New("this belongs to another device of yours")

type decidingDevice struct{}

// OnDevice notes on which device of the user a decision was made, when it is
// not this one.
func OnDevice(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, decidingDevice{}, name)
}

func (c *Core) deciding(ctx context.Context) string {
	if name, ok := ctx.Value(decidingDevice{}).(string); ok && name != "" {
		return name
	}
	return deviceName(ctx, c.db)
}

// AddDevice makes another computer one of the user's own.
func (c *Core) AddDevice(ctx context.Context, d Device) error {
	d.PeerID = ""
	if d.ID == "" || d.ID == c.deviceID {
		return fmt.Errorf("this is no other device: %w", ErrInvalid)
	}
	return c.inTx(ctx, func(tx *sql.Tx) error {
		known, err := devices(ctx, tx, `WHERE id = ?`, d.ID)
		if err != nil {
			return err
		}
		if err := saveDevice(ctx, tx, d); err != nil || len(known) > 0 {
			return err
		}
		return c.record(ctx, tx, DeviceTopic, "device.added", "", d.Name)
	})
}

// OwnerOf finds the device that owns a role, channel, message, project or
// workspace. It is "" for this one.
func (c *Core) OwnerOf(ctx context.Context, id string) (string, error) {
	if _, ok := c.looseJob(id); ok {
		return "", nil
	}
	all, err := list(ctx, c.db, scanString, `SELECT device_id FROM role WHERE id = ?1 UNION ALL SELECT device_id FROM project WHERE id = ?1
		UNION ALL SELECT device_id FROM workspace WHERE id = ?1
		UNION ALL SELECT r.device_id FROM side s JOIN role r ON r.id = s.role_id WHERE s.channel_id = ?1
		UNION ALL SELECT r.device_id FROM message m JOIN side s ON s.channel_id = m.channel_id JOIN role r ON r.id = s.role_id WHERE m.id = ?1
		UNION ALL SELECT device_id FROM job WHERE id = ?1
		UNION ALL SELECT '' FROM far_job WHERE id = ?1
		UNION ALL SELECT '' FROM job_wish WHERE id = ?1 OR job_id = ?1`, id)
	return one(all, err, "owner")
}

// Adopt makes this computer a device of somebody who has a Kandoo already.
func (c *Core) Adopt(ctx context.Context, id Identity, p Profile, others []Device) error {
	peers, err := c.Peers(ctx)
	if err != nil {
		return err
	}
	if len(peers) > 0 {
		// They know this user under the key that would be lost.
		return fmt.Errorf("this Kandoo has channels with other people under a profile of its own: %w", ErrConflict)
	}
	if err := c.SetIdentity(id); err != nil {
		return err
	}
	if err := c.SetProfile(ctx, p.Name, p.Email, p.Avatar); err != nil {
		return err
	}
	for _, d := range others {
		if d.ID == c.deviceID {
			continue
		}
		if err := c.AddDevice(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

// RemoveDevice forgets a device that was lost. Its projects move to the device
// heir, "" for this one, and its roles are gone with their folders.
func (c *Core) RemoveDevice(ctx context.Context, id, heir string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		all, err := devices(ctx, tx, `WHERE id = ?`, id)
		d, err := one(all, err, "device")
		if err != nil {
			return err
		}
		if d.PeerID != "" {
			return fmt.Errorf("device of somebody else: %w", ErrNotAllowed)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel SET status = 'closed' WHERE id IN
				(SELECT s.channel_id FROM side s JOIN role r ON r.id = s.role_id WHERE r.device_id = ?1);
			DELETE FROM session WHERE role_id IN (SELECT id FROM role WHERE device_id = ?1);
			UPDATE role SET removed = 1, device_id = ?2 WHERE device_id = ?1;
			UPDATE project SET device_id = ?2 WHERE device_id = ?1;
			UPDATE workspace SET device_id = ?2 WHERE device_id = ?1;
			DELETE FROM device WHERE id = ?1`, id, heir); err != nil {
			return err
		}
		return c.record(ctx, tx, DeviceTopic, "device.removed", "", d.Name)
	})
}

// Command is a decision for a device that is off.
type Command struct {
	ID, DeviceID, Method, Args string
	About                      string // the message it decides on
}

func (c *Core) AddCommand(ctx context.Context, x Command) error {
	return c.update(ctx, `INSERT INTO command (id, device_id, method, args, about) VALUES (?, ?, ?, ?, ?)`, newID(), x.DeviceID, x.Method, x.Args, x.About)
}

func (c *Core) Commands(ctx context.Context) ([]Command, error) {
	return list(ctx, c.db, func(scan func(...any) error) (Command, error) {
		var x Command
		return x, scan(&x.ID, &x.DeviceID, &x.Method, &x.Args, &x.About)
	}, `SELECT id, device_id, method, args, about FROM command ORDER BY id`)
}

func (c *Core) CommandDone(ctx context.Context, id string) error {
	return c.update(ctx, `DELETE FROM command WHERE id = ?`, id)
}
