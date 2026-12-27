package tailnet_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
