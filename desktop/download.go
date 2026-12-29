package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Serajian/kandoo/app"
)

// patient fetches over a slow or shaky line. It has no limit for the whole, as
// the client of the updater has: it gives up when nothing moves for a while,
// and goes on from the byte it reached. Who asks for a file
// checks what comes: the updater its digest and signature, speech its sum.
// shortcut: GitHub signs the address of a file for an hour, start from the first address when files take longer.
type patient struct {
	next  http.RoundTripper
	stall time.Duration // without a byte
	pause time.Duration // before another try, longer each time
	tries int           // in a row without a byte
}

// slowly is a client for large files.
func slowly() *http.Client {
	return &http.Client{Transport: patient{next: http.DefaultTransport, stall: 30 * time.Second, pause: 2 * time.Second, tries: 5}}
}

func (p patient) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.Header.Get("Range") != "" {
		return p.next.RoundTrip(r)
	}
	b := &patientBody{p: p, req: r}
	resp, err := b.open()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		b.whole = true
	}
	resp.Body = b
	return resp, nil
}

type patientBody struct {
	p      patient
	req    *http.Request
	body   io.ReadCloser
	cancel context.CancelFunc
	timer  *time.Timer
	at     int64 // bytes read
	failed int
	whole  bool // a plain file, which can be asked for from the middle
}

// open asks for the rest until something answers.
func (b *patientBody) open() (*http.Response, error) {
	for {
		ctx, cancel := context.WithCancel(b.req.Context())
		timer := time.AfterFunc(b.p.stall, cancel)
		r := b.req.Clone(ctx)
		if b.at > 0 {
			r.Header.Set("Range", fmt.Sprintf("bytes=%d-", b.at))
		}
		resp, err := b.p.next.RoundTrip(r)
		if err == nil && b.at > 0 && !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", b.at)) {
			resp.Body.Close()
			timer.Stop()
			cancel()
			return nil, fmt.Errorf("go on with a download: %s", resp.Status)
		}
		if err == nil {
			b.body, b.cancel, b.timer = resp.Body, cancel, timer
			return resp, nil
		}
		timer.Stop()
		cancel()
		if err := b.rest(err); err != nil {
			return nil, err
		}
	}
}

// rest waits before the next try, or returns why when there is none.
func (b *patientBody) rest(why error) error {
	b.failed++
	if b.failed >= b.p.tries || b.req.Context().Err() != nil {
		return why
	}
	select {
	case <-b.req.Context().Done():
		return why
	case <-time.After(time.Duration(b.failed) * b.p.pause):
		return nil
	}
}

func (b *patientBody) Read(buf []byte) (int, error) {
	for {
		b.timer.Reset(b.p.stall)
		n, err := b.body.Read(buf)
		b.timer.Stop() // the time the reader takes does not count
		b.at += int64(n)
		if n > 0 {
			b.failed = 0
			return n, nil // an error comes again with the next read
		}
		if err == nil || err == io.EOF || !b.whole {
			return 0, err
		}
		b.Close()
		if err := b.rest(err); err != nil {
			return 0, err
		}
		if _, err := b.open(); err != nil {
			return 0, err
		}
	}
}

func (b *patientBody) Close() error {
	b.timer.Stop()
	b.cancel()
	return b.body.Close()
}

// plain takes the address out of an error of net/http: the one of a file on
// GitHub holds a key for it.
func plain(err error) error {
	if u, ok := errors.AsType[*url.Error](err); ok {
		return fmt.Errorf("%w: %w", app.ErrDownload, u.Err)
	}
	return err
}
