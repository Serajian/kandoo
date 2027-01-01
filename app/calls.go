package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/link"
	"github.com/Serajian/kandoo/core/tailnet"
)

const (
	ringFor  = 45 * time.Second
	callText = 64 << 10 // what the pages say to each other to begin
	callSaid = 8        // and how often
)

var errInCall = errors.New("there is a call already")

// Why a call is over, for the words of the interface. Whatever else comes from
// the other end counts as whyEnded.
const (
	whyEnded     = ""
	whyDeclined  = "declined"
	whyBusy      = "busy"
	whyNobody    = "nobody"    // it rang for too long
	whyLost      = "lost"      // the pages found no way to each other any more
	whyElsewhere = "elsewhere" // another device of the same person has it
)

// Why the voice of the user does not go out.
const (
	micHidden = "hidden" // the Mac gives a new microphone only to a window that is seen
	micNone   = "none"   // there is no other one
)

// liveCall is the one that rings or goes on. The sound and the picture are the work
// of the page; Go rings, carries the packets and remembers.
type liveCall struct {
	CallView
	devices map[string]bool // those it rings at, or the only one after the answer
	bridge  *link.Bridge
	page    *tailnet.Peer // the phone that has the page of the call, nil for the window
	timer   *time.Timer
	out     chan telling  // closed at the end
	told    chan struct{} // closed when out is empty after that
}

// CallView is a call as the page needs it.
type CallView struct {
	ID      string
	PeerID  string
	Video   bool
	Mine    bool      // the user called
	Reached bool      // a call of the user rings over there
	Since   time.Time // zero while it rings
	Bridge  string    // where the packets go
	Said    []string  // what the page at the other end said, in its order
	Phone   string    // the phone of the user that has this call, empty for the Mac
	Unheard string    // why nobody hears the user: micHidden, micNone, or empty while all is well
}

// CallOver is the last call that ended.
type CallOver struct {
	ID, PeerID, Why string
	Missed          bool // it rang here, and the user does not know
}

// callSignal is what two Kandoos say about a call. An open with a port is also
// the answer to a ring.
type callSignal struct {
	Kind  string `json:"kind"` // ring, rings, open, say, end
	ID    string `json:"id"`
	Video bool   `json:"video,omitempty"`
	Port  uint16 `json:"port,omitempty"`
	Text  string `json:"text,omitempty"`
	Why   string `json:"why,omitempty"`
}

type telling struct {
	device string
	signal callSignal
}

func (c *liveCall) view() *CallView {
	if c == nil {
		return nil
	}
	v := c.CallView
	v.Said = slices.Clone(v.Said)
	return &v
}

func (v *CallView) rings() bool { return v != nil && !v.Mine && v.Since.IsZero() }

// newCall begins a call. Only its goroutine talks to the devices, so everything
// arrives in its order and nobody waits for the network. dropCall ends it.
func (a *App) newCall(v CallView, devices []string, ring time.Duration) *liveCall {
	c := &liveCall{CallView: v, devices: map[string]bool{}, out: make(chan telling, 64), told: make(chan struct{})}
	for _, d := range devices {
		c.devices[d] = true
	}
	c.timer = time.AfterFunc(ring, func() { a.finish(v.ID, whyNobody, true) })
	go func() {
		defer close(c.told)
		for t := range c.out {
			if err := a.hub.Signal(t.device, t.signal); err != nil {
				a.Log.Info("tell about a call", "kind", t.signal.Kind, "device", t.device, "error", err)
			}
		}
	}()
	return c
}

// tell needs a.mu, so that out is still open.
func (c *liveCall) tell(s callSignal) {
	s.ID = c.ID
	for d := range c.devices {
		select {
		case c.out <- telling{d, s}:
		default: // the connection hangs, and the pages will notice
		}
	}
}

// mayCall says whether the user and a person may call each other.
func (a *App) mayCall(ctx context.Context, peerID string) error {
	p, err := a.core.Peer(ctx, peerID)
	if err != nil {
		return err
	}
	rooms, err := a.core.ChatRooms(ctx)
	if err != nil {
		return err
	}
	if p.Blocked {
		return core.ErrBlocked
	}
	if !slices.ContainsFunc(rooms, func(r core.ChatRoom) bool { return r.PeerID == peerID && r.Open }) {
		return core.ErrClosed
	}
	return nil
}

type callStart struct {
	PeerID string
	Video  bool

	phone string // the user calls from there
	page  *tailnet.Peer
}

func (a *App) startCall(ctx context.Context, in callStart) (any, error) {
	if err := a.mayCall(ctx, in.PeerID); err != nil {
		return nil, err
	}
	devices := slices.Collect(maps.Keys(a.hub.Lines(in.PeerID)))
	if len(devices) == 0 {
		return nil, link.ErrDeviceOff
	}
	v := CallView{ID: rand.Text(), PeerID: in.PeerID, Video: in.Video, Mine: true, Phone: in.phone}
	// An older Kandoo does not tell, so nobody would ever know.
	v.Reached = slices.ContainsFunc(devices, func(d string) bool { return !a.hub.TellsRinging(d) })
	a.mu.Lock()
	if a.calling != nil {
		a.mu.Unlock()
		return nil, errInCall
	}
	a.calling = a.newCall(v, devices, ringFor)
	a.calling.page = in.page
	a.calling.tell(callSignal{Kind: "ring", Video: in.Video})
	a.mu.Unlock()
	a.callChanged(ctx)
	return byID{v.ID}, nil
}

// callChanged shows a call at once. The follow-up of every change is too slow for it.
func (a *App) callChanged(ctx context.Context) {
	a.callMu.Lock()
	defer a.callMu.Unlock()
	a.mu.Lock()
	v := a.calling.view()
	a.mu.Unlock()
	rings := v.rings()
	if rings {
		held, err := a.core.Snoozes(ctx)
		_, all := held[core.SnoozeAll]
		rings = err == nil && !all
	}
	a.Shell.Calling(rings, v != nil)
	a.Changed()
	a.changed() // for the notification
}

type callAnswer struct {
	ID string

	phone string // the user answers there
	page  *tailnet.Peer
}

func (a *App) answerCall(ctx context.Context, in callAnswer) error {
	a.mu.Lock()
	c := a.calling
	if c == nil || c.ID != in.ID || !c.rings() {
		a.mu.Unlock()
		return core.ErrWrongStatus
	}
	c.Phone, c.page = in.phone, in.page
	var device string
	for device = range c.devices { // it came from one
	}
	err := a.connect(ctx, c, device)
	a.mu.Unlock()
	if err != nil {
		a.finish(in.ID, whyLost, true)
		return err
	}
	a.callChanged(ctx)
	return nil
}

// connect opens the way for the packets, and tells the device where. It needs a.mu.
func (a *App) connect(ctx context.Context, c *liveCall, device string) error {
	at, ok := a.hub.Lines(c.PeerID)[device]
	if !ok {
		return link.ErrDeviceOff
	}
	far, err := a.net.ListenPacket(ctx, at)
	if err != nil {
		return err
	}
	near, mine, err := a.nearEnd(ctx, c.page)
	if err != nil {
		far.Close()
		return err
	}
	c.bridge = link.NewBridge(near, far, at, mine)
	c.timer.Stop()
	c.Since, c.Bridge = time.Now(), c.bridge.Addr()
	c.devices = map[string]bool{device: true}
	c.tell(callSignal{Kind: "open", Port: c.bridge.Port()})
	return nil
}

// nearEnd is where the page of a call sends its packets: this computer only, or
// the phone it is on.
func (a *App) nearEnd(ctx context.Context, page *tailnet.Peer) (net.PacketConn, func(netip.Addr) bool, error) {
	if page == nil {
		near, err := net.ListenPacket("udp4", "127.0.0.1:0")
		// Nobody else reaches it, and the page sends from any address of this Mac.
		return near, func(netip.Addr) bool { return true }, err
	}
	near, err := a.net.ListenPhone(ctx)
	return near, page.Has, err
}

// phoneGone ends the call of a phone that left its page.
func (a *App) phoneGone(phone string) {
	a.mu.Lock()
	id := ""
	if c := a.calling; c != nil && c.Phone == phone {
		id = c.ID
	}
	a.mu.Unlock()
	if id != "" {
		a.finish(id, whyLost, true)
	}
}

func (a *App) sayInCall(_ context.Context, in struct{ ID, Text string }) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.calling == nil || a.calling.ID != in.ID {
		return core.ErrWrongStatus
	}
	a.calling.tell(callSignal{Kind: "say", Text: in.Text})
	return nil
}

// unheard is what the page says when the microphone went away, and with an empty
// Why when it is back. The notifier tells the user.
func (a *App) unheard(ctx context.Context, in struct{ ID, Why string }) error {
	if in.Why != "" && in.Why != micHidden && in.Why != micNone {
		return core.ErrInvalid
	}
	a.mu.Lock()
	if a.calling == nil || a.calling.ID != in.ID {
		a.mu.Unlock()
		return core.ErrWrongStatus
	}
	a.calling.Unheard = in.Why
	a.mu.Unlock()
	a.callChanged(ctx)
	return nil
}

func (a *App) endCall(_ context.Context, in struct{ ID, Why string }) error {
	if in.Why != whyLost {
		in.Why = whyEnded
	}
	a.finish(in.ID, in.Why, true)
	return nil
}

// callReport is how the sound and the pictures of a call went at this end.
type callReport struct {
	Camera, TheirCamera bool
	Shown               bool // the picture of the other one was playing
	ShownWidth          int
	Trouble             string // why there was no microphone, camera or picture
	MicGone             int    // how often the microphone went away
	MicQuiet            int    // seconds that an open microphone gave no sound
	Lines               []callLine
}

// callLine is one sound or picture, coming in or going out.
type callLine struct {
	In                           bool
	Kind, Codec                  string
	Packets, Lost, Frames, Width int
}

func (a *App) reportCall(ctx context.Context, in callReport) error {
	long := slices.ContainsFunc(in.Lines, func(l callLine) bool { return len(l.Kind) > 60 || len(l.Codec) > 60 })
	if long || len(in.Trouble) > 60 || len(in.Lines) > 12 {
		return core.ErrInvalid
	}
	a.Log.InfoContext(ctx, "call carried", "camera", in.Camera, "their_camera", in.TheirCamera, "shown", in.Shown, "shown_width", in.ShownWidth, "trouble", in.Trouble, "mic_gone", in.MicGone, "mic_quiet", in.MicQuiet, "lines", in.Lines)
	return nil
}

// finish ends a call, if it is still the one, and leaves it in the chat. tell
// says it to the other end too.
func (a *App) finish(id, why string, tell bool) {
	ctx := context.Background() // what happened is noted, also while the app closes
	a.mu.Lock()
	c := a.calling
	if c == nil || c.ID != id {
		a.mu.Unlock()
		return
	}
	rang := c.rings()
	if tell {
		s := callSignal{Kind: "end"}
		if rang && why == whyEnded {
			s.Why = whyDeclined
		}
		c.tell(s)
	}
	missed := rang && why != whyElsewhere && !(tell && why == whyEnded)
	a.dropCall(why)
	a.callOver.Missed = missed
	a.mu.Unlock()
	if c.bridge != nil {
		c.bridge.Close()
	}
	var talked time.Duration
	if !c.Since.IsZero() {
		talked = max(time.Since(c.Since), time.Second)
	}
	if why != whyElsewhere {
		if err := a.core.NoteCall(ctx, c.PeerID, kindOf(c.Video), c.Mine, talked, missed); err != nil {
			a.Log.Error("note a call", "error", err)
		}
	}
	a.Log.Info("call ended", "why", why, "mine", c.Mine, "video", c.Video, "seconds", int(talked.Seconds()))
	a.callChanged(ctx)
}

// dropCall forgets the call. It needs a.mu.
func (a *App) dropCall(why string) {
	c := a.calling
	c.timer.Stop()
	close(c.out)
	a.calling, a.callOver = nil, CallOver{ID: c.ID, PeerID: c.PeerID, Why: why}
}

// hangUp ends the call before the app closes, and gives the other end a moment
// to hear of it.
func (a *App) hangUp() {
	a.mu.Lock()
	c := a.calling
	a.mu.Unlock()
	if c == nil {
		return
	}
	a.finish(c.ID, whyEnded, true)
	select {
	case <-c.told:
	case <-time.After(time.Second):
	}
}

// hear takes what another Kandoo says about a call.
func (a *App) hear(ctx context.Context, personID, deviceID string, body json.RawMessage) {
	var s callSignal
	if err := json.Unmarshal(body, &s); err != nil || s.ID == "" || len(s.ID) > 64 {
		a.Log.InfoContext(ctx, "unreadable word about a call", "device", deviceID)
		return
	}
	if s.Kind == "ring" {
		if err := a.ring(ctx, personID, deviceID, s); err != nil {
			a.Log.InfoContext(ctx, "refused a call", "device", deviceID, "error", err)
		}
		return
	}
	a.mu.Lock()
	c := a.calling
	if c == nil || c.ID != s.ID || !c.devices[deviceID] {
		a.mu.Unlock()
		return
	}
	switch s.Kind {
	case "rings":
		if c.Mine && c.Since.IsZero() && !c.Reached {
			c.Reached = true
			a.mu.Unlock()
			a.callChanged(ctx)
			return
		}
	case "open":
		var err error
		if c.Since.IsZero() {
			if !c.Mine {
				break // only the user answers a call
			}
			others := maps.Clone(c.devices)
			delete(others, deviceID)
			for d := range others {
				select {
				case c.out <- telling{d, callSignal{Kind: "end", ID: c.ID, Why: whyElsewhere}}:
				default:
				}
			}
			err = a.connect(ctx, c, deviceID)
		}
		if err != nil {
			a.mu.Unlock()
			a.Log.WarnContext(ctx, "open the way for a call", "error", err)
			a.finish(s.ID, whyLost, true)
			return
		}
		c.bridge.Reach(s.Port)
		a.mu.Unlock()
		a.callChanged(ctx)
		return
	case "say":
		if !c.Since.IsZero() && len(s.Text) <= callText && len(c.Said) < callSaid {
			c.Said = append(c.Said, s.Text)
			a.mu.Unlock()
			a.callChanged(ctx)
			return
		}
	case "end":
		if c.Mine && c.Since.IsZero() { // one of their devices has decided for all
			delete(c.devices, deviceID)
			c.tell(callSignal{Kind: "end", Why: whyElsewhere})
		}
		a.mu.Unlock()
		if !slices.Contains([]string{whyDeclined, whyBusy, whyElsewhere}, s.Why) {
			s.Why = whyEnded
		}
		a.finish(s.ID, s.Why, false)
		return
	}
	a.mu.Unlock()
}

// missed notes a call that came while the user was in another one.
func (a *App) missed(ctx context.Context, personID string, video bool) error {
	defer a.changed()
	return a.core.NoteCall(ctx, personID, kindOf(video), false, 0, true)
}

func kindOf(video bool) core.Call {
	if video {
		return core.VideoCall
	}
	return core.VoiceCall
}

// ring takes a call of somebody who has an open channel with the user.
func (a *App) ring(ctx context.Context, personID, deviceID string, s callSignal) error {
	if err := a.mayCall(ctx, personID); err != nil {
		return err
	}
	a.mu.Lock()
	if c := a.calling; c != nil && c.ID != s.ID && c.devices[deviceID] && !(c.Mine && c.Since.IsZero()) {
		// It has one call at a time, so the old one broke off there.
		a.mu.Unlock()
		a.finish(c.ID, whyLost, false)
		a.mu.Lock()
	}
	if c := a.calling; c != nil {
		// Both called at once. The same one has to stay at both ends.
		both := c.Mine && c.Since.IsZero() && c.PeerID == personID
		if both && a.core.DeviceID() < deviceID {
			a.mu.Unlock()
			return nil
		}
		if !both {
			same := c.ID == s.ID
			a.mu.Unlock()
			if same {
				return nil
			}
			return errors.Join(a.hub.Signal(deviceID, callSignal{Kind: "end", ID: s.ID, Why: whyBusy}), a.missed(ctx, personID, s.Video))
		}
		c.tell(callSignal{Kind: "end", Why: whyElsewhere}) // their other devices
		a.dropCall(whyElsewhere)
	}
	// A little longer than there, so that the end comes from the one who calls.
	a.calling = a.newCall(CallView{ID: s.ID, PeerID: personID, Video: s.Video}, []string{deviceID}, ringFor+5*time.Second)
	a.calling.tell(callSignal{Kind: "rings"})
	a.mu.Unlock()
	a.callChanged(ctx)
	return nil
}
