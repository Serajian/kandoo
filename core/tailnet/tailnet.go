// Package tailnet makes Kandoo a device of its own in the user's Tailscale
// network. Only the port for messages is open on it, and during a call the same
// one for its packets.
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
	"strings"
	"sync"
	"time"

	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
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
	node        string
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
	s.DeviceID = string(st.Self.ID)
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
