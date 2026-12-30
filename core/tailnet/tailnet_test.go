package tailnet_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core/tailnet"
	"tailscale.com/net/netns"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

func start(t *testing.T, control string) *tailnet.Net {
	t.Helper()
	n := &tailnet.Net{Dir: t.TempDir(), Hostname: "kandoo", ControlURL: control, Log: slog.New(slog.DiscardHandler)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); n.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return n
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

func TestNet_TwoDevicesReachEachOther(t *testing.T) {
	netns.SetEnabled(false)
	control := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), Logf: logger.Discard}
	control.HTTPTestServer = httptest.NewServer(control)
	t.Cleanup(control.HTTPTestServer.Close)
	a, b := start(t, control.HTTPTestServer.URL), start(t, control.HTTPTestServer.URL)
	wait(t, "both are connected", func() bool { return a.Node() != "" && b.Node() != "" })
	ln, err := a.Listen(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		io.WriteString(c, "salam")
		c.Close()
	}()
	var got []byte
	var last error
	defer func() { t.Log("last dial:", last) }()
	wait(t, "b reads from a", func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		c, err := b.Dial(ctx, a.Node())
		if last = err; err != nil {
			return false
		}
		defer c.Close()
		got, err = io.ReadAll(c)
		return err == nil
	})
	if string(got) != "salam" {
		t.Errorf("want salam, got %q", got)
	}

	at := func(n *tailnet.Net) netip.Addr {
		_, ip, _ := strings.Cut(n.Node(), "@")
		return netip.MustParseAddr(ip)
	}
	// Each of them has a user of its own here.
	if p, err := a.Own(t.Context(), netip.AddrPortFrom(at(b), 1).String()); !errors.Is(err, tailnet.ErrStranger) {
		t.Errorf("the device of somebody else: want ErrStranger, got %+v, %v", p, err)
	}
	ends := map[*tailnet.Net]net.PacketConn{}
	for n, other := range map[*tailnet.Net]*tailnet.Net{a: b, b: a} {
		pc, err := n.ListenPacket(t.Context(), at(other))
		if err != nil {
			t.Fatal(err)
		}
		defer pc.Close()
		ends[n] = pc
	}
	phone, err := a.ListenPhone(t.Context()) // during a call, so beside the other one
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	packet := make([]byte, 2000)
	wait(t, "a packet gets from b to a", func() bool {
		if _, err := ends[b].WriteTo([]byte("alo"), ends[a].LocalAddr()); err != nil {
			t.Fatal(err)
		}
		ends[a].SetReadDeadline(time.Now().Add(time.Second))
		n, from, err := ends[a].ReadFrom(packet)
		return err == nil && string(packet[:n]) == "alo" && from.String() == ends[b].LocalAddr().String()
	})
	wait(t, "a packet gets from b to the way of a phone", func() bool {
		if _, err := ends[b].WriteTo([]byte("salam"), phone.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		phone.SetReadDeadline(time.Now().Add(time.Second))
		n, _, err := phone.ReadFrom(packet)
		return err == nil && string(packet[:n]) == "salam"
	})
}

func TestOwn_KnowsTheOtherDevicesOfTheUser(t *testing.T) {
	netns.SetEnabled(false)
	control := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), Logf: logger.Discard, AllNodesSameUser: true}
	control.HTTPTestServer = httptest.NewServer(control)
	t.Cleanup(control.HTTPTestServer.Close)
	a, b := start(t, control.HTTPTestServer.URL), start(t, control.HTTPTestServer.URL)
	wait(t, "both are connected", func() bool { return a.Node() != "" && b.Node() != "" })
	id, ip, _ := strings.Cut(b.Node(), "@")
	var got tailnet.Peer
	var err error
	defer func() { t.Log("last answer:", got, err) }()
	wait(t, "a knows b", func() bool {
		got, err = a.Own(t.Context(), net.JoinHostPort(ip, "1"))
		return err == nil
	})
	if got.ID != id || !got.Has(netip.MustParseAddr(ip)) || got.Has(netip.MustParseAddr("100.64.99.99")) {
		t.Errorf("want device %s at %s only, got %+v", id, ip, got)
	}
}

func TestNet_ShowsWhereToLogIn(t *testing.T) {
	netns.SetEnabled(false)
	control := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), Logf: logger.Discard, RequireAuth: true}
	control.HTTPTestServer = httptest.NewServer(control)
	t.Cleanup(control.HTTPTestServer.Close)
	n := start(t, control.HTTPTestServer.URL)
	wait(t, "a login address", func() bool { return n.State().LoginURL != "" })
	if n.State().Running {
		t.Error("want not running before the login")
	}
	control.CompleteAuth(n.State().LoginURL)
	wait(t, "connected after the login", func() bool { return n.State().Running })
}

func api(t *testing.T, h http.HandlerFunc) tailnet.API {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	return tailnet.API{Token: "t", BaseURL: srv.URL, HTTP: srv.Client()}
}

func TestShare_AsksForOneUseWithoutAnExitNode(t *testing.T) {
	t.Parallel()
	a := api(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if got, want := r.Method+" "+r.URL.Path+" "+string(body), `POST /api/v2/device/n1CNTRL/device-invites [{"multiUse":false,"allowExitNode":false}]`; got != want {
			t.Errorf("want %s, got %s", want, got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer t" {
			t.Errorf("want the token, got %q", got)
		}
		io.WriteString(w, `[{"id":"1","inviteUrl":"https://login.tailscale.com/admin/invite/x"}]`)
	})
	if got, err := a.Share(t.Context(), "n1CNTRL"); err != nil || got != "https://login.tailscale.com/admin/invite/x" {
		t.Errorf("want the link, got %q, %v", got, err)
	}
}

func TestAPI_TellsABadTokenFromOtherTrouble(t *testing.T) {
	t.Parallel()
	status := http.StatusForbidden
	a := api(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, `{"message":"no such device"}`)
	})
	if err := a.Check(t.Context(), "n1"); !errors.Is(err, tailnet.ErrToken) {
		t.Errorf("403: want ErrToken, got %v", err)
	}
	status = http.StatusNotFound
	if err := a.Check(t.Context(), "n1"); err == nil || errors.Is(err, tailnet.ErrToken) {
		t.Errorf("404: want another error, got %v", err)
	}
	if err := a.Remove(t.Context(), "n1"); err != nil {
		t.Errorf("remove a device that is gone: want nil, got %v", err)
	}
}

func TestGuests_AreOnlyThoseWhoTookAnInvite(t *testing.T) {
	t.Parallel()
	a := api(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"id":"1","accepted":false},{"id":"2","accepted":true,"acceptedBy":{"id":3,"loginName":"sara@example.org"}},{"id":"3","accepted":true}]`)
	})
	got, err := a.Guests(t.Context(), "n1")
	if want := (tailnet.Guest{InviteID: "2", Login: "sara@example.org"}); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("want only %+v, got %+v %v", want, got, err)
	}
}

func TestEnds_AsksForTheIdAndNeverSendsTheSecretInTheAddress(t *testing.T) {
	t.Parallel()
	a := api(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.String(), "/api/v2/tailnet/-/keys/k1CNTRL"; got != want {
			t.Errorf("want %s, got %s", want, got)
		}
		io.WriteString(w, `{"id":"k1CNTRL","expires":"2027-03-01T10:00:00Z"}`)
	})
	a.Token = "tskey-api-k1CNTRL-secret"
	if got, err := a.Ends(t.Context()); err != nil || !got.Equal(time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("want the end of the token, got %v %v", got, err)
	}
	a.Token = "something-else"
	if got, err := a.Ends(t.Context()); err != nil || !got.IsZero() {
		t.Errorf("a token without an id: want no answer and no question, got %v %v", got, err)
	}
}
