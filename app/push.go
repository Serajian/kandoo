package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/Serajian/kandoo/core"
)

// The services that bring a notification to a phone. A page may name no other
// address: Kandoo asks whatever stands there.
var pushHosts = []string{"web.push.apple.com", "fcm.googleapis.com", "updates.push.services.mozilla.com"}

const (
	pushKept    = 12 * time.Hour // a phone that is off hears of it later
	pushTimeout = 30 * time.Second
	ringBeat    = 6 * time.Second  // a phone makes one sound for a notification, so it gets several
	ringTold    = 15 * time.Second // how long the end of a call is the news
)

var errPushGone = errors.New("the phone takes no notifications any more")

// pushClient follows nobody to another address.
var pushClient = &http.Client{Timeout: pushTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// pushKey is what this Mac signs with, so that nobody else can ring its phones.
// The first phone makes it.
func (p *phones) pushKey() (*ecdsa.PrivateKey, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.key != nil {
		return p.key, nil
	}
	secrets := p.app.core.Secrets()
	v, err := secrets.Get(core.SecretPush)
	if errors.Is(err, core.ErrNotFound) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		b, err := k.Bytes()
		if err != nil {
			return nil, err
		}
		if err := secrets.Set(core.SecretPush, b64(b)); err != nil {
			return nil, err
		}
		p.key = k
		return k, nil
	}
	if err != nil {
		return nil, err
	}
	b, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		return nil, errors.New("the key of the notifications is damaged")
	}
	p.key, err = ecdsa.ParseRawPrivateKey(elliptic.P256(), b)
	return p.key, err
}

func pushAddress(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(pushHosts, u.Host) {
		return fmt.Errorf("the address for notifications: %w", core.ErrInvalid)
	}
	return nil
}

// subscribe keeps where the phone is reached, or forgets it.
func (p *phones) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct{ Endpoint string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if in.Endpoint != "" {
		if err := pushAddress(in.Endpoint); err != nil {
			p.give(w, r, Reply(nil, err))
			return
		}
	}
	id := phoneOf(r).ID
	p.mu.Lock()
	err := p.change(r.Context(), func(all []phone) []phone {
		for i := range all {
			if all[i].ID == id {
				all[i].Push = in.Endpoint
			}
		}
		return all
	})
	p.mu.Unlock()
	p.give(w, r, Reply(nil, err))
}

// ring tells the phones that something waits. One that shows Kandoo right now
// sees it there.
func (p *phones) ring(ctx context.Context, kept time.Duration) error {
	all, err := p.list(ctx)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stop == nil {
		return nil // the user let no phone in at the moment
	}
	open := map[string]bool{}
	for _, id := range p.streams {
		open[id] = true
	}
	for _, x := range all {
		if x.Push != "" && !open[x.ID] {
			p.app.wg.Go(func() { p.push(ctx, x, kept) })
		}
	}
	return nil
}

// PushWord is what a phone puts into a notification about a call. It gets it from
// this Mac, so the service that rings it learns nothing. Empty means anything else.
type PushWord struct {
	Who                  string
	Video, Rings, Missed bool
}

// ringing is the call that the phones were told of last.
type ringing struct {
	word  PushWord
	id    string
	ended time.Time
}

// calling rings the phones until the call is over or somebody took it.
func (p *phones) calling(ctx context.Context, id string, w PushWord) error {
	p.mu.Lock()
	w.Rings = true
	p.told = ringing{word: w, id: id}
	p.mu.Unlock()
	p.app.wg.Go(func() {
		beat := time.NewTicker(p.beat)
		defer beat.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-beat.C:
			}
			p.mu.Lock()
			over := p.told.id != id || !p.told.word.Rings
			p.mu.Unlock()
			if over {
				return
			}
			if err := p.ring(ctx, ringFor); err != nil && ctx.Err() == nil {
				p.app.Log.WarnContext(ctx, "ring the phones", "error", err)
				return
			}
		}
	})
	return p.ring(ctx, ringFor)
}

// called puts the end of a call in the place of its ring.
func (p *phones) called(ctx context.Context, missed bool) error {
	p.mu.Lock()
	p.told.word.Rings, p.told.word.Missed, p.told.ended = false, missed, time.Now()
	p.mu.Unlock()
	return p.ring(ctx, ringFor)
}

func (p *phones) giveWord(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	word := p.told.word
	if !word.Rings && time.Since(p.told.ended) > ringTold {
		word = PushWord{}
	}
	p.mu.Unlock()
	p.give(w, r, word)
}

// push does not try again.
// shortcut: a notification is lost while the Mac has no internet, keep it when users miss some.
func (p *phones) push(ctx context.Context, x phone, kept time.Duration) {
	key, err := p.pushKey()
	if err == nil {
		err = sendPush(ctx, p.http, key, x.Push, kept, time.Now())
	}
	if errors.Is(err, errPushGone) {
		p.mu.Lock()
		err = p.change(ctx, func(all []phone) []phone {
			for i := range all {
				if all[i].ID == x.ID && all[i].Push == x.Push {
					all[i].Push = ""
				}
			}
			return all
		})
		p.mu.Unlock()
	}
	if err != nil && ctx.Err() == nil {
		p.app.Log.WarnContext(ctx, "notify a phone", "id", x.ID, "error", err)
	}
}

// sendPush rings once. The notification carries no text at all: the service that
// brings it learns only that there is one.
func sendPush(ctx context.Context, client *http.Client, key *ecdsa.PrivateKey, to string, kept time.Duration, now time.Time) error {
	word, err := pushWord(key, to, now)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, nil)
	if err != nil {
		return errors.New("the address for notifications is damaged") // the error would hold it
	}
	req.Header.Set("Authorization", word)
	req.Header.Set("TTL", fmt.Sprint(int(kept.Seconds())))
	req.Header.Set("Urgency", "high")
	resp, err := client.Do(req)
	if err != nil {
		if u, ok := errors.AsType[*url.Error](err); ok {
			return u.Err // without the address, which is a secret of the phone
		}
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return errPushGone
	case resp.StatusCode/100 != 2:
		why, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("the service for notifications said %s: %q", resp.Status, why)
	}
	return nil
}

// pushWord is the signed word that this Mac is the one the phone said yes to (RFC 8292).
func pushWord(key *ecdsa.PrivateKey, to string, now time.Time) (string, error) {
	u, err := url.Parse(to)
	if err != nil {
		return "", errors.New("the address for notifications is damaged")
	}
	claims, err := json.Marshal(map[string]any{"aud": "https://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": "mailto:push@example.com"})
	if err != nil {
		return "", err
	}
	text := b64([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64(claims)
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return "", err
	}
	return "vapid t=" + text + "." + b64(sig) + ", k=" + b64(public), nil
}
