// Package link keeps the encrypted connections to the Kandoos of other people
// and moves the outbox of the core over them.
package link

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
)

// What this version speaks. A newer one keeps minProtocol low enough to talk to
// the versions before it.
const (
	protocol    = core.ProtocolInvites
	minProtocol = 1
)

// Network reaches other Kandoos. A Kandoo that was shared by somebody can be
// dialed but cannot dial back, so an address may be known on one end only.
type Network interface {
	Node() string // the own address, "" while there is none
	Listen(ctx context.Context) (net.Listener, error)
	Dial(ctx context.Context, node string) (net.Conn, error)
}

type Hub struct {
	core    *core.Core
	net     Network
	log     *slog.Logger
	version string

	// Handle answers a call from another device of the user.
	Handle func(ctx context.Context, method string, args json.RawMessage) (any, error)
	// Hear takes what the device of another person says about a call. The next
	// frame waits for it.
	Hear func(ctx context.Context, personID, deviceID string, body json.RawMessage)

	mu     sync.Mutex
	conns  map[string]*conn // by device
	offers map[string]*offer
	joins  map[string]time.Time // codes for new devices, with their end
	next   map[string]attempt   // when to dial a device again
}

type attempt struct {
	at      time.Time
	wait    time.Duration
	running bool
	said    string // the last failure in the log
}

func NewHub(c *core.Core, n Network, version string, log *slog.Logger) *Hub {
	return &Hub{core: c, net: n, version: version, log: log, conns: map[string]*conn{}, offers: map[string]*offer{}, joins: map[string]time.Time{}, next: map[string]attempt{}}
}

// Online says whether a device is connected right now.
func (h *Hub) Online(deviceID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[deviceID] != nil
}

// Settled says whether every device with an address is connected and has told its
// news. With gone set, one that has not been reached does not count any more.
// shortcut: nobody says that this was all, so a pause counts as the end. Give the
// protocol a word for it if the news of a slow line come too late.
func (h *Hub) Settled(ctx context.Context, gone bool) (bool, error) {
	all, err := h.core.Devices(ctx)
	if err != nil {
		return false, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range all {
		c := h.conns[d.ID]
		if c == nil && d.Node != "" && !gone || c != nil && time.Since(c.heard) < quiet {
			return false, nil
		}
	}
	return true, nil
}

// Lines lists the devices of a person that are connected and can take a call,
// each with its address in this network.
func (h *Hub) Lines(personID string) map[string]netip.Addr {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]netip.Addr{}
	for id, c := range h.conns {
		if c.person != personID || c.own() || c.protocol < core.ProtocolCalls {
			continue
		}
		if at, err := netip.ParseAddrPort(c.tls.RemoteAddr().String()); err == nil {
			out[id] = at.Addr().Unmap()
		}
	}
	return out
}

// TellsRinging says whether a device will tell that a call has reached it.
func (h *Hub) TellsRinging(deviceID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[deviceID]
	return c != nil && c.protocol >= core.ProtocolRings
}

// Signal says something about a call to a device, now or never.
// shortcut: it waits while a file is on its way over the same connection, give
// calls their own connection if that is felt.
func (h *Hub) Signal(deviceID string, body any) error {
	h.mu.Lock()
	c := h.conns[deviceID]
	h.mu.Unlock()
	if c == nil {
		return ErrDeviceOff
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.send(frame{Type: "signal", Body: b}, nil)
}

// Run listens and dials until ctx ends, and returns when all connections are
// closed.
func (h *Hub) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() { h.listen(ctx, &wg) })
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		h.dialAll(ctx, &wg)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (h *Hub) listen(ctx context.Context, wg *sync.WaitGroup) {
	last := ""
	for ctx.Err() == nil {
		began := time.Now()
		err := h.accept(ctx, wg)
		if ctx.Err() != nil {
			return
		}
		// Offline, the same answer comes every five seconds: once is enough.
		if text := fmt.Sprint(err); text != last || time.Since(began) > time.Minute {
			h.log.WarnContext(ctx, "listen for other Kandoos", "error", err)
			last = text
		}
		wait := 5 * time.Second
		if h.net.Node() == "" {
			wait = time.Second // the network is just coming up, and the others are calling already
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func (h *Hub) accept(ctx context.Context, wg *sync.WaitGroup) error {
	ln, err := h.net.Listen(ctx)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	defer ln.Close()
	for {
		raw, err := ln.Accept()
		if err != nil {
			return err
		}
		wg.Go(func() {
			if err := h.answer(ctx, raw); err != nil && ctx.Err() == nil {
				h.log.InfoContext(ctx, "incoming connection ended", "error", err)
			}
		})
	}
}

// dialAll starts a connection to each device that has an address and none yet.
func (h *Hub) dialAll(ctx context.Context, wg *sync.WaitGroup) {
	if h.net.Node() == "" {
		return
	}
	all, err := h.core.Devices(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "read devices", "error", err)
		return
	}
	for _, d := range all {
		if d.Node == "" || !h.due(d.ID) {
			continue
		}
		wg.Go(func() {
			started := time.Now()
			err := h.dial(ctx, d)
			if h.dialed(d.ID, err, time.Since(started) > time.Minute) && ctx.Err() == nil {
				h.log.InfoContext(ctx, "connection ended", "device", d.ID, "error", err)
			}
		})
	}
}

func (h *Hub) due(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.next[id]
	if a.running || h.conns[id] != nil || time.Now().Before(a.at) {
		return false
	}
	a.running = true
	h.next[id] = a
	return true
}

// dialed plans the next try: soon after a good connection, later and later
// after failures, and never at the same moment for both ends. It reports whether
// the end is news: a device that is off gives the same answer all day.
func (h *Hub) dialed(id string, err error, good bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	wait := time.Second
	if !good {
		wait = min(max(2*h.next[id].wait, time.Second), 30*time.Second)
	}
	said := fmt.Sprint(err)
	news := good || said != h.next[id].said
	h.next[id] = attempt{wait: wait, at: time.Now().Add(wait/2 + rand.N(wait)), said: said}
	return news
}

// hello is the first thing both ends say.
type hello struct {
	Protocol int    `json:"protocol"`
	Min      int    `json:"min"`
	Version  string `json:"version"`
	Device   string `json:"device"`
	Node     string `json:"node,omitempty"`    // only for the own devices
	Purpose  string `json:"purpose,omitempty"` // of the end that dialed
}

const purposeLink, purposeAsk = "link", "ask"

var (
	errUpdateHere  = errors.New("this Kandoo is too old for the other one")
	errUpdateThere = errors.New("the other Kandoo is too old for this one")
)

// greet exchanges the first frames. The other hello is returned even when the
// versions do not match.
func (h *Hub) greet(c *conn, purpose string) (hello, error) {
	me := hello{Protocol: protocol, Min: minProtocol, Version: h.version, Device: h.core.DeviceID(), Purpose: purpose}
	if c.person == h.core.Identity().ID() {
		me.Node = h.net.Node()
	}
	body, err := json.Marshal(me)
	if err != nil {
		return hello{}, err
	}
	if err := c.send(frame{Type: "hello", Body: body}, nil); err != nil {
		return hello{}, err
	}
	var it hello
	f, err := c.read(maxFrame)
	if err != nil {
		return it, err
	}
	if err := json.Unmarshal(f.Body, &it); err != nil || f.Type != "hello" || it.Device == "" {
		return it, fmt.Errorf("no greeting: %w", core.ErrInvalid)
	}
	switch {
	case it.Min > protocol:
		return it, errUpdateHere
	case it.Protocol < minProtocol:
		return it, errUpdateThere
	}
	return it, nil
}

func (h *Hub) open(ctx context.Context, node, person, purpose string) (*conn, hello, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, err := h.net.Dial(dialCtx, node)
	if err != nil {
		return nil, hello{}, err
	}
	t, who, err := secure(ctx, raw, h.core.Identity(), true, person)
	if err != nil {
		return nil, hello{}, err
	}
	c := &conn{tls: t, person: who, dialer: h.core.DeviceID()}
	context.AfterFunc(ctx, func() { raw.Close() })
	it, err := h.greet(c, purpose)
	return c, it, err
}

func (h *Hub) dial(ctx context.Context, d core.Device) error {
	ctx, cancel := context.WithCancel(ctx) // closes the connection in the end
	defer cancel()
	person := d.PeerID
	if person == "" {
		person = h.core.Identity().ID()
	}
	c, it, err := h.open(ctx, d.Node, person, purposeLink)
	if c != nil {
		defer c.tls.Close()
	}
	if err != nil {
		return h.note(ctx, d.ID, it, err)
	}
	if it.Device != d.ID {
		return fmt.Errorf("device %s answered for %s", it.Device, d.ID)
	}
	c.device = d
	return h.run(ctx, c, it)
}

// note shows a mismatch of versions to the user.
func (h *Hub) note(ctx context.Context, deviceID string, it hello, err error) error {
	switch {
	case errors.Is(err, errUpdateHere):
		return errors.Join(err, h.core.SawDevice(ctx, deviceID, it.Version, it.Protocol, core.ProblemUpdateHere))
	case errors.Is(err, errUpdateThere):
		return errors.Join(err, h.core.SawDevice(ctx, deviceID, it.Version, it.Protocol, core.ProblemUpdateThere))
	}
	return err
}

func (h *Hub) answer(ctx context.Context, raw net.Conn) error {
	defer context.AfterFunc(ctx, func() { raw.Close() })()
	t, person, err := secure(ctx, raw, h.core.Identity(), false, "")
	if err != nil {
		return err
	}
	defer t.Close()
	c := &conn{tls: t, person: person}
	it, err := h.greet(c, "")
	c.dialer = it.Device
	if it.Purpose == purposeAsk {
		if err != nil {
			return err
		}
		return h.answerAsk(ctx, c, it)
	}
	d, known := h.core.Knows(ctx, person, it.Device)
	if known != nil {
		return errors.Join(err, known)
	}
	if err != nil {
		return h.note(ctx, d.ID, it, err)
	}
	c.device = d
	return h.run(ctx, c, it)
}

// ask opens a connection for one question, trying again until ctx ends or the
// other end has answered.
func (h *Hub) ask(ctx context.Context, node, person, what string, question, answer any) (core.Device, error) {
	body, err := json.Marshal(question)
	if err != nil {
		return core.Device{}, err
	}
	for {
		d, final, err := h.askOnce(ctx, node, person, frame{Type: what, Body: body}, answer)
		if err == nil || final {
			return d, err
		}
		h.log.InfoContext(ctx, "the other Kandoo does not answer yet", "error", err)
		select {
		case <-ctx.Done():
			return d, errors.Join(ctx.Err(), err)
		case <-time.After(2 * time.Second):
		}
	}
}

func (h *Hub) askOnce(ctx context.Context, node, person string, q frame, answer any) (d core.Device, final bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c, it, err := h.open(ctx, node, person, purposeAsk)
	if c != nil {
		defer c.tls.Close()
	}
	if err != nil {
		return d, errors.Is(err, errUpdateHere) || errors.Is(err, errUpdateThere), err
	}
	if err := c.send(q, nil); err != nil {
		return d, false, err
	}
	f, err := c.read(maxFrame)
	if err != nil {
		return d, false, err
	}
	if f.Error != "" {
		return d, f.Final, refusal(f.Error)
	}
	return core.Device{ID: it.Device, Version: it.Version}, false, json.Unmarshal(f.Body, answer)
}

// refusals that the user interface explains in its own words.
func refusal(text string) error {
	for _, known := range []error{ErrInvite, core.ErrBlocked} {
		if text == known.Error() {
			return known
		}
	}
	return errors.New(text)
}

func (h *Hub) answerAsk(ctx context.Context, c *conn, it hello) error {
	f, err := c.read(maxFrame)
	if err != nil {
		return err
	}
	var out any
	switch f.Type {
	case "redeem":
		var in introduction
		if err = json.Unmarshal(f.Body, &in); err == nil {
			out, err = h.redeem(ctx, c.person, core.Device{ID: it.Device, Version: it.Version}, in)
		}
	case "join":
		var in joining
		if err = json.Unmarshal(f.Body, &in); err == nil {
			out, err = h.letJoin(ctx, it, in)
		}
	default:
		err = fmt.Errorf("unknown question %q", f.Type)
	}
	if err != nil {
		return errors.Join(err, c.send(frame{Type: "answer", Error: err.Error(), Final: true}, nil))
	}
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return c.send(frame{Type: "answer", Body: body}, nil)
}

// join makes c the connection of its device. When both ends dialed at once they
// have to keep the same one: that of the smaller id. A second one from the same
// end means that the first is dead.
func (h *Hub) join(c *conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old := h.conns[c.device.ID]; old != nil {
		if old.dialer != c.dialer && old.dialer < c.dialer {
			return false
		}
		old.stop(errors.New("a newer connection took over"))
	}
	h.conns[c.device.ID], c.heard = c, time.Now()
	return true
}

func (h *Hub) leave(c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[c.device.ID] == c {
		delete(h.conns, c.device.ID)
	}
}

// run serves a connection until it breaks.
func (h *Hub) run(ctx context.Context, c *conn, it hello) error {
	outer := ctx
	ctx, c.stop = context.WithCancelCause(ctx)
	defer c.stop(nil)
	c.protocol = it.Protocol
	c.acks, c.have, c.calls, c.asked = make(chan frame, 1), make(chan map[string]string, 1), map[string]chan frame{}, make(chan struct{}, 1)
	if c.own() && it.Node != "" && it.Node != c.device.Node {
		c.device.Node = it.Node
		if err := h.core.AddDevice(ctx, c.device); err != nil {
			return err
		}
	}
	if !h.join(c) {
		return nil
	}
	closed := context.AfterFunc(ctx, func() { c.tls.NetConn().Close() })
	defer closed()
	if err := h.core.SawDevice(ctx, c.device.ID, it.Version, it.Protocol, ""); err != nil {
		h.leave(c)
		return err
	}
	var wg sync.WaitGroup
	wg.Go(func() { c.stop(h.empty(ctx, c)) })
	wg.Go(func() { c.stop(ping(ctx, c)) })
	if c.own() {
		wg.Go(func() { c.stop(h.share(ctx, c)) })
		wg.Go(func() { c.stop(h.sendCommands(ctx, c)) })
	}
	c.stop(h.receive(ctx, c, &wg))
	wg.Wait()
	h.leave(c)
	err := context.Cause(ctx)
	// The device is offline from now on, and the user wants to see that.
	if outer.Err() == nil {
		err = errors.Join(err, h.core.SawDevice(outer, c.device.ID, it.Version, it.Protocol, ""))
	}
	return err
}

func ping(ctx context.Context, c *conn) error {
	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if err := c.send(frame{Type: "ping"}, nil); err != nil {
				return err
			}
		}
	}
}

// empty sends the outbox of a device, one envelope after the other, and the news
// about shares.
func (h *Hub) empty(ctx context.Context, c *conn) error {
	changed, stop := h.core.Watch()
	defer stop()
	var pause <-chan time.Time
	var told, invited []byte
	boards, asked := map[string]map[string]string{}, map[string]bool{}
	for {
		if pause == nil {
			// Read before the shares and sent after them: a message on a channel that
			// was just accepted must not arrive before the yes.
			out, err := h.core.Outbox(ctx, c.device.ID)
			if err != nil {
				return err
			}
			// The same with an invite that has become a share: the other end drops it
			// once it is not among the invites any more, so the share goes first.
			invites, err := h.core.InviteNews(ctx, c.device.ID)
			if err != nil {
				return err
			}
			if told, err = h.tellShares(ctx, c, told); err != nil {
				return err
			}
			if invited, err = tellInvites(c, invites, invited); err != nil {
				return err
			}
			if err := h.tellBoards(ctx, c, boards); err != nil {
				return err
			}
			if err := h.askFiles(ctx, c, asked); err != nil {
				return err
			}
			for _, o := range out {
				ack, err := c.deliver(ctx, o)
				if err != nil {
					return err
				}
				switch {
				case ack.Error == "":
					err = h.core.Arrived(ctx, o.ID)
				case ack.Final:
					err = h.core.Refused(ctx, o.ID, ack.Error)
				default:
					err = h.core.SendFailed(ctx, c.device.ID, ack.Error)
					pause = time.After(10 * time.Second)
				}
				if err != nil {
					return err
				}
				if pause != nil {
					break
				}
			}
			if pause == nil {
				if sent, err := h.sendFile(ctx, c); err != nil {
					return err
				} else if sent {
					continue // what is new goes before the next file
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-pause:
			pause = nil
		case <-c.asked:
		case <-changed:
		}
	}
}

// tellShares sends the news about the shares with a peer when it differs from
// what this connection has carried already.
func (h *Hub) tellShares(ctx context.Context, c *conn, told []byte) ([]byte, error) {
	news, err := h.core.ShareNews(ctx, c.device.ID)
	if err != nil || len(news) == 0 {
		return told, err
	}
	body, err := json.Marshal(news)
	if err != nil || bytes.Equal(body, told) {
		return told, err
	}
	return body, c.send(frame{Type: "shares", Body: body}, nil)
}

// tellInvites sends the invites like tellShares does, an empty list too: that is
// how the other end learns that one was taken back.
func tellInvites(c *conn, news core.InviteNews, told []byte) ([]byte, error) {
	if c.own() || c.protocol < core.ProtocolInvites {
		return told, nil
	}
	body, err := json.Marshal(news)
	if err != nil || bytes.Equal(body, told) {
		return told, err
	}
	return body, c.send(frame{Type: "invites", Body: body}, nil)
}

func (h *Hub) receiveInvites(ctx context.Context, c *conn, f frame) {
	var news core.InviteNews
	err := json.Unmarshal(f.Body, &news)
	if err == nil {
		err = h.core.ReceiveInvites(ctx, c.person, c.device.ID, news)
	}
	if err != nil { // the messages go on without it
		h.log.WarnContext(ctx, "refused the invites", "device", c.device.ID, "error", err)
	}
}

// boardFrame carries cards of one share. All names every card there is, in the
// last frame of a change.
type boardFrame struct {
	Share string            `json:"share"`
	Cards []json.RawMessage `json:"cards,omitempty"`
	All   []string          `json:"all"`
}

// tellBoards sends the tasks a peer may see, after the shares because they name
// the projects. told is what this connection has carried, by share and card.
func (h *Hub) tellBoards(ctx context.Context, c *conn, told map[string]map[string]string) error {
	if c.own() || c.protocol < core.ProtocolBoard {
		return nil
	}
	boards, err := h.core.Boards(ctx, c.device.ID)
	if err != nil {
		return err
	}
	for _, b := range boards {
		changed, all, now := b.Diff(told[b.ShareID])
		if told[b.ShareID] != nil && len(changed) == 0 && len(now) == len(told[b.ShareID]) {
			continue
		}
		f, size := boardFrame{Share: b.ShareID}, 0
		flush := func() error {
			body, err := json.Marshal(f)
			f.Cards, size = nil, 0
			if err != nil {
				return err
			}
			return c.send(frame{Type: "board", Body: body}, nil)
		}
		for _, id := range changed {
			if size > 0 && size+len(b.Jobs[id]) > maxFrame/4 {
				if err := flush(); err != nil {
					return err
				}
			}
			f.Cards, size = append(f.Cards, b.Jobs[id]), size+len(b.Jobs[id])
		}
		f.All = all
		if err := flush(); err != nil {
			return err
		}
		told[b.ShareID] = now
	}
	return nil
}

func (h *Hub) receiveBoard(ctx context.Context, c *conn, f frame) {
	var b boardFrame
	err := json.Unmarshal(f.Body, &b)
	if err == nil {
		err = h.core.ReceiveBoard(ctx, c.person, b.Share, b.Cards, b.All)
	}
	if err != nil { // the messages go on without it
		h.log.WarnContext(ctx, "refused the board of a share", "device", c.device.ID, "error", err)
	}
}

func (h *Hub) receiveShares(ctx context.Context, c *conn, f frame) {
	var news []core.ShareNews
	err := json.Unmarshal(f.Body, &news)
	if err == nil {
		err = h.core.ReceiveShares(ctx, c.person, news)
	}
	if err != nil { // the messages go on without it
		h.log.WarnContext(ctx, "refused the news about shares", "device", c.device.ID, "error", err)
	}
}

func (h *Hub) receive(ctx context.Context, c *conn, wg *sync.WaitGroup) error {
	for {
		f, err := c.read(maxFrame)
		if err != nil {
			return err
		}
		switch f.Type {
		case "envelope":
			if err := h.store(ctx, c, f); err != nil {
				return err
			}
		case "ack":
			select {
			case c.acks <- f:
			default: // nobody waits for it
			}
		case "shares":
			h.receiveShares(ctx, c, f)
		case "invites":
			if !c.own() {
				h.receiveInvites(ctx, c, f)
			}
		case "board":
			if !c.own() {
				h.receiveBoard(ctx, c, f)
			}
		case "want":
			if !c.own() {
				if err := c.wants(f); err != nil {
					return err
				}
			}
		case "file":
			if err := h.receiveFile(ctx, c, f); err != nil {
				return err
			}
		case "signal":
			if h.Hear != nil && !c.own() {
				h.Hear(ctx, c.person, c.device.ID, f.Body)
			}
		case "have", "rows", "call", "result":
			if !c.own() {
				return fmt.Errorf("%s from another person: %w", f.Type, core.ErrNotAllowed)
			}
			if err := h.receiveOwn(ctx, c, f, wg); err != nil {
				return err
			}
		}
		if f.Type != "ping" {
			h.mu.Lock()
			c.heard = time.Now()
			h.mu.Unlock()
		}
	}
}

func (h *Hub) store(ctx context.Context, c *conn, f frame) error {
	file := &io.LimitedReader{R: c.tls, N: max(f.Size, 0)}
	var e core.Envelope
	err := json.Unmarshal(f.Body, &e)
	if err != nil {
		err = errors.Join(core.ErrInvalid, err)
	} else {
		err = h.core.Receive(ctx, c.person, e, file, "")
	}
	// What was not read of a refused file still stands before the next frame.
	if _, err := io.Copy(io.Discard, file); err != nil {
		return err
	}
	ack := frame{Type: "ack", ID: f.ID}
	if err != nil {
		h.log.WarnContext(ctx, "refused an envelope", "device", c.device.ID, "kind", e.Kind, "error", err)
		ack.Error, ack.Final = err.Error(), Permanent(err)
	}
	return c.send(ack, nil)
}

// Permanent tells a refusal from trouble that may pass.
func Permanent(err error) bool {
	for _, e := range []error{core.ErrInvalid, core.ErrNotAllowed, core.ErrTooBig, core.ErrNotFound} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}
