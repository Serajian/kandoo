// Package tailnet makes Kandoo a device of its own in the user's Tailscale
// network. Only the port for messages is open on it, during a call the same one
// for its packets, and the one for HTTPS while the user has Kandoo on a phone.
package tailnet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
)

const port = "7474"

// State is what the user sees of the connection to Tailscale.
type State struct {
	Running  bool
	LoginURL string // the user has to open it in a browser
	Approval bool   // the admin of the tailnet has to approve this device
	Error    string

	DeviceID    string // the name of this device for the API of Tailscale
	Name, Login string
	Avatar      string // address of the picture
	Tailnet     string
	KeyExpiry   time.Time // when the user has to log in again, zero for never
	WebName     string    // the name of this device for HTTPS, empty while that is off in the tailnet
	node        string
	user        tailcfg.UserID
}

// Net is a link.Network over Tailscale.
type Net struct {
	Dir, Hostname string
	ControlURL    string // empty for the real Tailscale
	Log           *slog.Logger
	Changed       func() // called after each change of the state

	mu    sync.Mutex
	srv   *tsnet.Server
	state State
	again chan struct{}
}

// Run stays connected until ctx ends.
func (n *Net) Run(ctx context.Context) {
	// Tailscale would otherwise get the technical log of every Kandoo.
	envknob.SetNoLogsNoSupport()
	n.mu.Lock()
	n.again = make(chan struct{}, 1)
	n.mu.Unlock()
	last := ""
	for ctx.Err() == nil {
		began := time.Now()
		err := n.serve(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if err.Error() != last || time.Since(began) > time.Minute {
				n.Log.WarnContext(ctx, "tailscale", "error", err)
				last = err.Error()
			}
			n.set(State{Error: err.Error()})
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	}
}

// serve runs one server. It returns nil after a logout, to start afresh.
func (n *Net) serve(ctx context.Context) error {
	if err := os.MkdirAll(n.Dir, 0o700); err != nil {
		return err
	}
	srv := &tsnet.Server{Dir: n.Dir, Hostname: n.Hostname, ControlURL: n.ControlURL, UserLogf: func(string, ...any) {}}
	defer srv.Close()
	if err := srv.Start(); err != nil {
		return err
	}
	lc, err := srv.LocalClient()
	if err != nil {
		return err
	}
	defer n.use(nil)
	for {
		st, err := lc.Status(ctx)
		if err != nil {
			return err
		}
		s := stateOf(st)
		wait := time.Second // somebody may be logging in right now
		if s.Running {
			n.use(srv)
			wait = 15 * time.Second
		}
		n.set(s)
		select {
		case <-ctx.Done():
			return nil
		case <-n.again:
			return nil
		case <-time.After(wait):
		}
	}
}

func stateOf(st *ipnstate.Status) State {
	s := State{Running: st.BackendState == ipn.Running.String(), LoginURL: st.AuthURL, Approval: st.BackendState == ipn.NeedsMachineAuth.String()}
	if st.Self == nil || !s.Running {
		return s
	}
	s.LoginURL = ""
	s.DeviceID, s.user = string(st.Self.ID), st.Self.UserID
	if len(st.CertDomains) > 0 {
		s.WebName = st.CertDomains[0]
	}
	if len(st.TailscaleIPs) > 0 {
		s.node = address(s.DeviceID, st.TailscaleIPs[0])
	}
	if u, ok := st.User[st.Self.UserID]; ok {
		s.Name, s.Login, s.Avatar = u.DisplayName, u.LoginName, u.ProfilePicURL
	}
	if st.CurrentTailnet != nil {
		s.Tailnet = st.CurrentTailnet.Name
	}
	if st.Self.KeyExpiry != nil {
		s.KeyExpiry = *st.Self.KeyExpiry
	}
	return s
}

func (n *Net) use(srv *tsnet.Server) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.srv = srv
	if srv == nil {
		n.state.Running, n.state.node = false, ""
	}
}

func (n *Net) set(s State) {
	n.mu.Lock()
	same := n.state == s
	n.state = s
	n.mu.Unlock()
	if !same && n.Changed != nil {
		n.Changed()
	}
}

func (n *Net) State() State {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.state
}

// Logout takes this device out of the tailnet and forgets its keys. A new
// login starts right after it.
func (n *Net) Logout(ctx context.Context) error {
	n.mu.Lock()
	srv, again := n.srv, n.again
	n.mu.Unlock()
	if srv != nil {
		lc, err := srv.LocalClient()
		if err != nil {
			return err
		}
		if err := lc.Logout(ctx); err != nil {
			return fmt.Errorf("log out of Tailscale: %w", err)
		}
	}
	select {
	case again <- struct{}{}:
	default:
	}
	return nil
}

// An address holds the lasting id of a device next to its IP, because a shared
// device can have another IP in the network of the other person.
func address(id string, ip netip.Addr) string { return id + "@" + ip.String() }

// DeviceOf is the id of a device for the API of Tailscale.
func DeviceOf(node string) string { id, _, _ := strings.Cut(node, "@"); return id }

// Node is the address others dial.
func (n *Net) Node() string { return n.State().node }

var errNotConnected = errors.New("not connected to Tailscale")

func (n *Net) server() (*tsnet.Server, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.srv == nil {
		return nil, errNotConnected
	}
	return n.srv, nil
}

func (n *Net) Listen(context.Context) (net.Listener, error) {
	srv, err := n.server()
	if err != nil {
		return nil, err
	}
	return srv.Listen("tcp", ":"+port)
}

func (n *Net) Dial(ctx context.Context, node string) (net.Conn, error) {
	srv, err := n.server()
	if err != nil {
		return nil, err
	}
	lc, err := srv.LocalClient()
	if err != nil {
		return nil, err
	}
	st, err := lc.Status(ctx)
	if err != nil {
		return nil, err
	}
	id, ip, _ := strings.Cut(node, "@")
	for _, p := range st.Peer {
		if string(p.ID) == id && len(p.TailscaleIPs) > 0 {
			ip = p.TailscaleIPs[0].String()
		}
	}
	if _, err := netip.ParseAddr(ip); err != nil {
		return nil, fmt.Errorf("address %q: %w", node, err)
	}
	return srv.Dial(ctx, "tcp", net.JoinHostPort(ip, port))
}

// ListenPacket opens the way for the sound and the picture of a call with the
// device at peer.
func (n *Net) ListenPacket(_ context.Context, peer netip.Addr) (net.PacketConn, error) {
	srv, err := n.server()
	if err != nil {
		return nil, err
	}
	own, six := srv.TailscaleIPs()
	if peer.Is6() {
		own = six
	}
	return srv.ListenPacket("udp", net.JoinHostPort(own.String(), port))
}

// ListenPhone opens the way for a call that a browser of the user has. The port
// of ListenPacket is taken at that time, by the other end of the same call.
func (n *Net) ListenPhone(context.Context) (net.PacketConn, error) {
	srv, err := n.server()
	if err != nil {
		return nil, err
	}
	own, _ := srv.TailscaleIPs() // every device has one, whichever the page came with
	return srv.ListenPacket("udp", net.JoinHostPort(own.String(), "0"))
}

// ErrStranger means that a device is not one of the user's own.
var ErrStranger = errors.New("not a device of the user")

// Peer is a device that called.
type Peer struct {
	ID, Name string
	Addrs    []netip.Prefix
}

// Has says whether a packet from addr came from this device. It can use another
// of its addresses each time.
func (p Peer) Has(addr netip.Addr) bool {
	return slices.ContainsFunc(p.Addrs, func(x netip.Prefix) bool { return x.Contains(addr) })
}

// ListenWeb opens the door for the browsers of the user's own devices, with a
// certificate they trust. To get the first one takes up to a minute.
func (n *Net) ListenWeb(ctx context.Context) (net.Listener, error) {
	srv, err := n.server()
	if err != nil {
		return nil, err
	}
	lc, err := srv.LocalClient()
	if err != nil {
		return nil, err
	}
	name := n.State().WebName
	if name == "" {
		return nil, errors.New("HTTPS is off in the tailnet")
	}
	if _, _, err := lc.CertPair(ctx, name); err != nil {
		return nil, fmt.Errorf("get a certificate: %w", err)
	}
	return srv.ListenTLS("tcp", ":443")
}

// Own tells which device of the user calls from remote. One that somebody shared,
// or that belongs to a machine and not to a person, is a stranger.
func (n *Net) Own(ctx context.Context, remote string) (Peer, error) {
	srv, err := n.server()
	if err != nil {
		return Peer{}, err
	}
	lc, err := srv.LocalClient()
	if err != nil {
		return Peer{}, err
	}
	who, err := lc.WhoIs(ctx, remote)
	if err != nil {
		return Peer{}, err
	}
	if user := n.State().user; who.Node == nil || who.UserProfile == nil || user == 0 || who.UserProfile.ID != user || who.Node.IsTagged() {
		return Peer{}, ErrStranger
	}
	return Peer{ID: string(who.Node.StableID), Name: who.Node.DisplayName(false), Addrs: who.Node.Addresses}, nil
}

// Forget deletes the keys of this device from the disk. Net must not run.
func (n *Net) Forget() error {
	entries, err := filepath.Glob(filepath.Join(n.Dir, "tailscaled*"))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(e); err != nil {
			return err
		}
	}
	return nil
}
