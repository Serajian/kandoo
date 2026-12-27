package link

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
)

// The part of a connection that only two devices of the same person use.

func (c *conn) own() bool { return c.device.PeerID == "" }

const rowsPerFrame = 200

// share tells the other device what it lacks, now and after each change here.
func (h *Hub) share(ctx context.Context, c *conn) error {
	mine, err := h.core.SyncState(ctx, c.device.ID)
	if err != nil {
		return err
	}
	body, err := json.Marshal(mine)
	if err != nil {
		return err
	}
	if err := c.send(frame{Type: "have", Body: body}, nil); err != nil {
		return err
	}
	var have map[string]string
	select {
	case have = <-c.have:
	case <-ctx.Done():
		return nil
	}
	changed, stop := h.core.Watch()
	defer stop()
	for {
		rows, err := h.core.SyncDiff(ctx, have)
		if err != nil {
			return err
		}
		for len(rows) > 0 {
			n := min(rowsPerFrame, len(rows))
			body, err := json.Marshal(rows[:n])
			if err != nil {
				return err
			}
			if err := c.send(frame{Type: "rows", Body: body}, nil); err != nil {
				return err
			}
			rows = rows[n:]
		}
		select {
		case <-ctx.Done():
			return nil
		case <-changed:
		}
		select { // one change often comes with a few more
		case <-ctx.Done():
			return nil
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (h *Hub) receiveOwn(ctx context.Context, c *conn, f frame, wg *sync.WaitGroup) error {
	switch f.Type {
	case "have":
		have := map[string]string{}
		if err := json.Unmarshal(f.Body, &have); err != nil {
			return err
		}
		select {
		case c.have <- have:
		default:
		}
	case "rows":
		var rows []core.Row
		if err := json.Unmarshal(f.Body, &rows); err != nil {
			return err
		}
		return h.core.SyncApply(ctx, c.device.ID, rows)
	case "call":
		wg.Go(func() { // it may take long, and it may call back
			if err := h.answerCall(ctx, c, f); err != nil {
				c.stop(err)
			}
		})
	case "result":
		c.mu.Lock()
		wait := c.calls[f.ID]
		c.mu.Unlock()
		if wait != nil {
			wait <- f
		}
	}
	return nil
}

// Drop ends the connection of a device that was removed.
func (h *Hub) Drop(deviceID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.conns[deviceID]; c != nil {
		c.stop(errors.New("the device was removed"))
	}
}

type call struct {
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args"`
}

func (h *Hub) answerCall(ctx context.Context, c *conn, f frame) error {
	var in call
	var out any
	err := json.Unmarshal(f.Body, &in)
	var from core.Device
	if err == nil {
		from, err = h.core.Device(ctx, c.device.ID)
	}
	if err == nil {
		out, err = h.Handle(core.OnDevice(ctx, from.Name), in.Method, in.Args)
	}
	r := frame{Type: "result", ID: f.ID}
	if err != nil {
		r.Error = err.Error()
	} else if r.Body, err = json.Marshal(out); err != nil {
		r.Error = err.Error()
	}
	return c.send(r, nil)
}

// ErrDeviceOff means that another device of the user has to be on for this.
var ErrDeviceOff = errors.New("that device is not connected right now")

// Call runs a method on another device of the user.
func (h *Hub) Call(ctx context.Context, deviceID, method string, args json.RawMessage) (json.RawMessage, error) {
	h.mu.Lock()
	c := h.conns[deviceID]
	h.mu.Unlock()
	if c == nil || !c.own() {
		return nil, ErrDeviceOff
	}
	return c.call(ctx, method, args)
}

func (c *conn) call(ctx context.Context, method string, args json.RawMessage) (json.RawMessage, error) {
	body, err := json.Marshal(call{method, args})
	if err != nil {
		return nil, err
	}
	id, wait := rand.Text(), make(chan frame, 1)
	c.mu.Lock()
	c.calls[id] = wait
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.calls, id); c.mu.Unlock() }()
	if err := c.send(frame{Type: "call", ID: id, Body: body}, nil); err != nil {
		return nil, errors.Join(ErrDeviceOff, err)
	}
	ctx, cancel := context.WithTimeout(ctx, silence)
	defer cancel()
	select {
	case f := <-wait:
		if f.Error != "" {
			return nil, errors.New(f.Error)
		}
		return f.Body, nil
	case <-ctx.Done():
		return nil, errors.Join(ErrDeviceOff, ctx.Err())
	}
}

// sendCommands hands over what the user decided while the device was off. What
// the device refuses is too late, and dropped: its own state shows the reason.
func (h *Hub) sendCommands(ctx context.Context, c *conn) error {
	changed, stop := h.core.Watch()
	defer stop()
	for {
		all, err := h.core.Commands(ctx)
		if err != nil {
			return err
		}
		for _, x := range all {
			if x.DeviceID != c.device.ID {
				continue
			}
			_, err := c.call(ctx, x.Method, json.RawMessage(x.Args))
			if errors.Is(err, ErrDeviceOff) {
				return err
			}
			if err != nil {
				h.log.InfoContext(ctx, "a late decision was refused", "method", x.Method, "error", err)
			}
			if err := h.core.CommandDone(ctx, x.ID); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-changed:
		}
	}
}

// deviceInvite is what the link and the QR code for a new device hold.
type deviceInvite struct {
	Code   string `json:"c"`
	Node   string `json:"n"`
	Person string `json:"p"`
}

const devicePrefix = "kandoo://device/"

// NewDeviceLink lets one more computer of the user join, within ten minutes.
func (h *Hub) NewDeviceLink() (string, error) {
	if h.net.Node() == "" {
		return "", ErrOffline
	}
	i := deviceInvite{Code: rand.Text(), Node: h.net.Node(), Person: h.core.Identity().ID()}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.joins[i.Code] = time.Now().Add(inviteFor)
	return devicePrefix + encodeLink(i), nil
}

type joining struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Node string `json:"node"`
}

// welcome hands the profile of the user, with its keys, to the new device.
type welcome struct {
	Identity string        `json:"identity"`
	Profile  core.Profile  `json:"profile"`
	Devices  []core.Device `json:"devices"`
}

func (h *Hub) letJoin(ctx context.Context, it hello, in joining) (welcome, error) {
	h.mu.Lock()
	end, ok := h.joins[in.Code]
	delete(h.joins, in.Code)
	h.mu.Unlock()
	if !ok || time.Now().After(end) {
		return welcome{}, ErrInvite
	}
	me, err := h.core.Profile(ctx)
	if err != nil {
		return welcome{}, err
	}
	all, err := h.core.Devices(ctx)
	if err != nil {
		return welcome{}, err
	}
	w := welcome{Identity: h.core.Identity().Export(), Profile: me,
		Devices: []core.Device{{ID: h.core.DeviceID(), Name: h.core.DeviceName(ctx), Node: h.net.Node()}}}
	for _, d := range all {
		if d.PeerID == "" {
			w.Devices = append(w.Devices, d)
		}
	}
	newcomer := core.Device{ID: it.Device, Name: in.Name, Node: in.Node, Version: it.Version}
	if err := h.core.AddDevice(ctx, newcomer); err != nil {
		return welcome{}, err
	}
	// The others have to know it before they let it in.
	args, err := json.Marshal(newcomer)
	if err != nil {
		return welcome{}, err
	}
	for _, d := range w.Devices[1:] {
		if err := h.core.AddCommand(ctx, core.Command{DeviceID: d.ID, Method: MethodAddDevice, Args: string(args)}); err != nil {
			return welcome{}, err
		}
	}
	return w, nil
}

// MethodAddDevice is the call that introduces a new device to the others.
const MethodAddDevice = "addDevice"

// Join makes this computer one more device of the user who made the link.
func (h *Hub) Join(ctx context.Context, link string) error {
	var i deviceInvite
	if err := decodeLink(link, devicePrefix, &i); err != nil {
		return err
	}
	if _, err := core.PublicKey(i.Person); err != nil || i.Code == "" || i.Node == "" {
		return fmt.Errorf("the link is incomplete: %w", core.ErrInvalid)
	}
	if h.net.Node() == "" {
		return ErrOffline
	}
	// Looked at first, because the code is good for one try.
	if peers, err := h.core.Peers(ctx); err != nil || len(peers) > 0 {
		return errors.Join(err, core.ErrConflict)
	}
	var w welcome
	if _, err := h.ask(ctx, i.Node, i.Person, "join", joining{Code: i.Code, Name: h.core.DeviceName(ctx), Node: h.net.Node()}, &w); err != nil {
		return err
	}
	id, err := core.ParseIdentity(w.Identity)
	if err != nil {
		return err
	}
	if id.ID() != i.Person {
		return fmt.Errorf("the profile belongs to somebody else: %w", core.ErrInvalid)
	}
	return h.core.Adopt(ctx, id, w.Profile, w.Devices)
}
