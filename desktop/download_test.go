package desktop

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Serajian/kandoo/app"
)

// line is a server with a connection that lets through 1000 bytes at a time.
func line(t *testing.T, file []byte, stalls, ranges bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if !ranges {
			r.Header.Del("Range")
		}
		http.ServeContent(&cut{ResponseWriter: w, left: 1000, stall: stalls, r: r}, r, "f", time.Time{}, bytes.NewReader(file))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

type cut struct {
	http.ResponseWriter
	left  int
	stall bool
	r     *http.Request
}

func (c *cut) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p[:min(len(p), c.left)])
	if c.left -= n; c.left > 0 || err != nil {
		return n, err
	}
	c.ResponseWriter.(http.Flusher).Flush()
	if c.stall {
		<-c.r.Context().Done()
	}
	panic(http.ErrAbortHandler)
}

func fetch(srv *httptest.Server) ([]byte, error) {
	c := srv.Client()
	c.Transport = patient{next: c.Transport, stall: 100 * time.Millisecond, pause: time.Millisecond, tries: 3}
	resp, err := c.Get(srv.URL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func TestPatient_GoesOnWhereABrokenOrSilentLineStopped(t *testing.T) {
	t.Parallel()
	file := []byte(strings.Repeat("0123456789abcdef", 300)) // more pieces than tries
	for name, stalls := range map[string]bool{"broken": false, "silent": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv, asked := line(t, file, stalls, true)
			got, err := fetch(srv)
			if err != nil || !bytes.Equal(got, file) {
				t.Errorf("want the whole file, got %d of %d bytes, %v", len(got), len(file), err)
			}
			if n := asked.Load(); n != 5 {
				t.Errorf("want 5 pieces, got %d", n)
			}
		})
	}
}

func TestPatient_FailsRatherThanMixUpAFileThatStartsAgain(t *testing.T) {
	t.Parallel()
	srv, _ := line(t, make([]byte, 5000), false, false)
	if got, err := fetch(srv); err == nil || len(got) != 1000 {
		t.Errorf("want an error after 1000 bytes, got %d bytes, %v", len(got), err)
	}
}

func TestPatient_GivesUpOnASilentServer(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(srv.Close)
	_, err := fetch(srv)
	if err == nil {
		t.Fatal("want an error, got none")
	}
	if got := plain(err); !errors.Is(got, app.ErrDownload) || strings.Contains(got.Error(), srv.URL) {
		t.Errorf("want a sentence without the address, got %v", got)
	}
}
