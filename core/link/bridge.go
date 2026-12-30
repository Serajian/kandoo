package link

import (
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
)

// Bridge carries the packets of a call between the page, which knows nothing of
// the tailnet, and the other Kandoo. They are encrypted already: the two pages
// agreed on their keys over the connection of the Kandoos.
type Bridge struct {
	near, far net.PacketConn
	peer      netip.Addr
	to        atomic.Pointer[netip.AddrPort] // the other bridge
	page      atomic.Pointer[netip.AddrPort]
	wg        sync.WaitGroup
}

// NewBridge starts to carry between near, where the page is, and far, where the
// Kandoo at peer is. It closes both in the end. mine says which addresses may be
// those of the page.
func NewBridge(near, far net.PacketConn, peer netip.Addr, mine func(netip.Addr) bool) *Bridge {
	b := &Bridge{near: near, far: far, peer: peer}
	b.wg.Go(func() {
		carry(near, far, &b.to, func(from netip.AddrPort) bool {
			if !mine(from.Addr()) {
				return false
			}
			b.page.Store(&from)
			return true
		})
	})
	b.wg.Go(func() {
		carry(far, near, &b.page, func(from netip.AddrPort) bool { to := b.to.Load(); return to != nil && from == *to })
	})
	return b
}

// carry moves packets until in is closed. What cannot be sent is lost, as on any
// other way: the two pages deal with that.
func carry(in, out net.PacketConn, to *atomic.Pointer[netip.AddrPort], takes func(from netip.AddrPort) bool) {
	b := make([]byte, 2048) // more than fits through a tailnet
	for {
		n, addr, err := in.ReadFrom(b)
		if err != nil {
			return
		}
		from, err := netip.ParseAddrPort(addr.String())
		if err != nil || !takes(netip.AddrPortFrom(from.Addr().Unmap(), from.Port())) {
			continue
		}
		if at := to.Load(); at != nil {
			_, _ = out.WriteTo(b[:n], net.UDPAddrFromAddrPort(*at))
		}
	}
}

// Addr is where the page sends its packets.
func (b *Bridge) Addr() string { return b.near.LocalAddr().String() }

// Port is what the other Kandoo has to Reach.
func (b *Bridge) Port() uint16 {
	at, _ := netip.ParseAddrPort(b.far.LocalAddr().String()) // 0 reaches nobody
	return at.Port()
}

// Reach says at which port the other bridge is. Before that nothing gets through.
func (b *Bridge) Reach(port uint16) {
	to := netip.AddrPortFrom(b.peer, port)
	b.to.Store(&to)
}

func (b *Bridge) Close() {
	b.near.Close()
	b.far.Close()
	b.wg.Wait()
}
