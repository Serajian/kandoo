package link_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core/link"
)

func udp(t *testing.T) net.PacketConn {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	return pc
}

func post(t *testing.T, from net.PacketConn, to, text string) {
	t.Helper()
	if _, err := from.WriteTo([]byte(text), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(to))); err != nil {
		t.Fatal(err)
	}
}

func next(t *testing.T, at net.PacketConn) string {
	t.Helper()
	at.SetReadDeadline(time.Now().Add(5 * time.Second))
	b := make([]byte, 100)
	n, _, err := at.ReadFrom(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(b[:n])
}

func TestBridge_CarriesBothWaysAndTakesPacketsOnlyFromTheOtherBridge(t *testing.T) {
	t.Parallel()
	here := netip.MustParseAddr("127.0.0.1")
	var ends []*link.Bridge
	var fars []net.PacketConn
	for range 2 {
		far := udp(t)
		b := link.NewBridge(udp(t), far, here, func(netip.Addr) bool { return true })
		t.Cleanup(b.Close)
		ends, fars = append(ends, b), append(fars, far)
	}
	ends[0].Reach(ends[1].Port())
	ends[1].Reach(ends[0].Port())
	ali, sara, stranger := udp(t), udp(t), udp(t)
	post(t, sara, ends[1].Addr(), "lost") // makes the page of sara known, and nobody listens yet
	// The bridges work side by side: what comes before the page is known is lost.
	eventually(t, "sara hears salam", func() bool {
		post(t, ali, ends[0].Addr(), "salam")
		sara.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
		b := make([]byte, 100)
		n, _, _ := sara.ReadFrom(b)
		return string(b[:n]) == "salam"
	})
	post(t, stranger, fars[0].LocalAddr().String(), "I am sara")
	post(t, sara, ends[1].Addr(), "aleyk")
	if got := next(t, ali); got != "aleyk" && got != "lost" {
		t.Errorf("want only what sara said, got %q", got)
	}
}

func TestSignal_ArrivesWithThePersonAndTheDeviceItCameFrom(t *testing.T) {
	ali, sara := newKandoo(t, "Ali"), newKandoo(t, "Sara")
	type word struct{ person, device, text string }
	heard := make(chan word, 1)
	ali.hub.Hear = func(_ context.Context, person, device string, body json.RawMessage) {
		heard <- word{person, device, string(body)}
	}
	if err := sara.hub.Signal(ali.core.DeviceID(), "salam"); !errors.Is(err, link.ErrDeviceOff) {
		t.Errorf("not connected: want %v, got %v", link.ErrDeviceOff, err)
	}
	join(t, ali, sara)
	eventually(t, "sara can call ali", func() bool { return len(sara.hub.Lines(ali.core.Identity().ID())) == 1 })
	if got := sara.hub.Lines(ali.core.Identity().ID())[ali.core.DeviceID()]; got.String() != "127.0.0.1" {
		t.Errorf("want the address of ali, got %v", got)
	}
	if got := sara.hub.Lines("somebody"); len(got) != 0 {
		t.Errorf("want no line to a stranger, got %v", got)
	}
	if err := sara.hub.Signal(ali.core.DeviceID(), "salam"); err != nil {
		t.Fatal(err)
	}
	want := word{sara.core.Identity().ID(), sara.core.DeviceID(), `"salam"`}
	select {
	case got := <-heard:
		if got != want {
			t.Errorf("want %v, got %v", want, got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was heard")
	}
}

func TestBridge_TakesNoPageFromAnotherDevice(t *testing.T) {
	t.Parallel()
	here, far, other := netip.MustParseAddr("127.0.0.1"), udp(t), udp(t)
	b := link.NewBridge(udp(t), far, here, func(netip.Addr) bool { return false })
	t.Cleanup(b.Close)
	b.Reach(netip.MustParseAddrPort(other.LocalAddr().String()).Port())
	post(t, udp(t), b.Addr(), "I am the page")
	other.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, _, err := other.ReadFrom(make([]byte, 100)); err == nil {
		t.Errorf("want nothing from a stranger, got %d bytes", n)
	}
}
