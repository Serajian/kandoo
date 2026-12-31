package app

import (
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/tailnet"
)

const (
	settingPhone  = "phone"  // "1" lets the user's own phones in
	settingPhones = "phones" // the ones that were let in, as JSON
	phoneCookie   = "__Host-kandoo"

	phoneAsks  = 2 * time.Minute  // how long a phone that says nothing more stays in the question
	phoneRetry = 20 * time.Second // after the door could not be opened
	phoneAway  = 15 * time.Second // how long a call lasts without the page of the phone
)

// phone is one that the user let in. Its token is known only to itself, and is
// worth nothing on another device.
type phone struct {
	ID, Name string
	Node     string // of the tailnet
	Hash     string // of the token
	At       time.Time
	Push     string `json:",omitempty"` // where a notification for it goes
}

// phoneAsk is a phone that waits for the user to say yes on the Mac.
type phoneAsk struct {
	phone
	number  int // the user compares it on both screens
	seen    time.Time
	refused bool
}

// phones is the door for the web version of Kandoo on the user's phones. It is
// open to the own devices in the tailnet only, and each of them has to be let in
// here once.
type phones struct {
	app  *App
	http *http.Client  // for the notifications
	away time.Duration // see phoneAway
	beat time.Duration // see ringBeat

	mu      sync.Mutex
	stop    context.CancelFunc // nil while the door is closed
	door    string             // what the phone opens, empty until it can
	trouble string
	asks    []*phoneAsk
	key     *ecdsa.PrivateKey        // see pushKey
	streams map[chan struct{}]string // the pages that are open, with the ID of their phone
	told    ringing
}

// PhoneView is what the settings show.
type PhoneView struct {
	NoHTTPS bool // it has to be switched on for the tailnet
	Door    LinkView
	Trouble string
	Asks    []PhoneAsk
	Phones  []PhoneRow

	// Only for the phone itself: what it needs for notifications, and whether it gets them.
	PushKey string
	Push    bool
}

type PhoneAsk struct {
	ID, Name string
	Number   int
}

type PhoneRow struct {
	ID, Name string
	At       time.Time
	Open     bool // Kandoo is open on it right now
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func phonesOf(settings map[string]string) (out []phone, err error) {
	if v := settings[settingPhones]; v != "" {
		err = json.Unmarshal([]byte(v), &out)
	}
	return out, err
}

func (p *phones) list(ctx context.Context) ([]phone, error) {
	v, err := p.app.core.Setting(ctx, settingPhones)
	if err != nil {
		return nil, err
	}
	return phonesOf(map[string]string{settingPhones: v})
}

// change is the only way the list changes. The caller holds mu.
func (p *phones) change(ctx context.Context, f func([]phone) []phone) error {
	all, err := p.list(ctx)
	if err != nil {
		return err
	}
	b, err := json.Marshal(f(all))
	if err != nil {
		return err
	}
	return p.app.core.SetSetting(ctx, settingPhones, string(b))
}

func (p *phones) view(settings map[string]string, n tailnet.State) (PhoneView, error) {
	all, err := phonesOf(settings)
	if err != nil {
		return PhoneView{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v := PhoneView{NoHTTPS: n.Running && n.WebName == "", Trouble: p.trouble}
	if p.door != "" {
		v.Door = linkView(p.door + "#" + p.app.lang(settings))
	}
	for _, a := range p.waiting() {
		if !a.refused {
			v.Asks = append(v.Asks, PhoneAsk{ID: a.ID, Name: a.Name, Number: a.number})
		}
	}
	for _, x := range all {
		row := PhoneRow{ID: x.ID, Name: x.Name, At: x.At}
		for _, id := range p.streams {
			row.Open = row.Open || id == x.ID
		}
		v.Phones = append(v.Phones, row)
	}
	return v, nil
}

// waiting forgets the phones that went away. The caller holds mu.
func (p *phones) waiting() []*phoneAsk {
	p.asks = slices.DeleteFunc(p.asks, func(a *phoneAsk) bool { return time.Since(a.seen) > phoneAsks })
	return p.asks
}

// tend opens or closes the door after a change.
func (p *phones) tend(ctx context.Context) error {
	want, err := p.app.core.Setting(ctx, settingPhone)
	if err != nil {
		return err
	}
	n := p.app.net.State()
	open := want == "1" && n.Running && n.WebName != ""
	p.mu.Lock()
	defer p.mu.Unlock()
	if open == (p.stop != nil) {
		return nil
	}
	if !open {
		p.stop()
		p.stop, p.door, p.trouble, p.asks = nil, "", "", nil
		return nil
	}
	ctx, p.stop = context.WithCancel(ctx)
	p.app.wg.Go(func() { p.keepOpen(ctx, n.WebName) })
	return nil
}

func (p *phones) keepOpen(ctx context.Context, name string) {
	for ctx.Err() == nil {
		ln, err := p.app.net.ListenWeb(ctx)
		if err == nil {
			p.tell(ctx, name, nil)
			err = p.serve(ctx, ln, name)
		}
		if ctx.Err() != nil {
			return
		}
		p.app.Log.WarnContext(ctx, "the door for phones", "error", err)
		p.tell(ctx, name, err)
		select {
		case <-ctx.Done():
		case <-time.After(phoneRetry):
		}
	}
}

// tell shows the user whether a phone can come.
func (p *phones) tell(ctx context.Context, name string, trouble error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil {
		return // another door may be open already
	}
	p.door, p.trouble = "", ""
	if trouble != nil {
		p.trouble = trouble.Error()
	} else {
		p.door = "https://" + name + "/"
	}
	p.app.changed()
}

func (p *phones) serve(ctx context.Context, ln net.Listener, host string) error {
	srv := &http.Server{
		Handler:           p.handler(host),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
		BaseContext: func(net.Listener) context.Context { return ctx },
		ErrorLog:    log.New(io.Discard, "", 0), // a phone that gives up a connection is no news
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		srv.Close()
		return err
	case <-ctx.Done():
	}
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(last); err != nil {
		return srv.Close()
	}
	return nil
}

// changed wakes the pages that are open on a phone.
func (p *phones) changed() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for ch := range p.streams {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

/* ---------- what a phone can ask for ---------- */

// Messages come from other people, so the pages load nothing from outside and
// run no script but their own. Speech becomes text on the phone, in WebAssembly.
const phonePolicy = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func (p *phones) handler(host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pair", p.pair)
	mux.HandleFunc("GET /state", p.known(p.giveState))
	mux.HandleFunc("GET /events", p.known(p.events))
	mux.HandleFunc("POST /call", p.known(p.take))
	mux.HandleFunc("POST /leave", p.known(p.leave))
	mux.HandleFunc("POST /push", p.known(p.subscribe))
	mux.HandleFunc("GET /word", p.known(p.giveWord))
	mux.HandleFunc("POST /chat", p.known(p.sendFile))
	mux.HandleFunc("GET /chat/{file}", p.known(p.giveFile(p.app.core.ChatFile)))
	mux.HandleFunc("POST /message", p.known(p.sendFile))
	mux.HandleFunc("GET /message/{file}", p.known(p.giveFile(p.app.attachment)))
	mux.HandleFunc("GET /speech/engine/{file}", p.known(p.giveSpeech(p.app.Engine)))
	mux.HandleFunc("GET /speech/{file}", p.known(p.giveSpeech(os.DirFS(p.app.Speech.Dir))))
	mux.Handle("GET /", p.pages())
	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", phonePolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if r.Host != host { // a foreign name that points here
			http.Error(w, "not here", http.StatusMisdirectedRequest)
			return
		}
		own, err := p.app.net.Own(r.Context(), r.RemoteAddr)
		if err != nil {
			p.app.Log.InfoContext(r.Context(), "a device was not let in", "error", err)
			http.Error(w, "this page is private", http.StatusForbidden)
			return
		}
		guarded.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ownKey{}, own)))
	})
}

type ownKey struct{}

// ownOf is the device that asks. handler put it there.
func ownOf(r *http.Request) tailnet.Peer { return r.Context().Value(ownKey{}).(tailnet.Peer) }

// pages are the same for every phone and hold nothing of the user.
func (p *phones) pages() http.Handler {
	files := http.FileServerFS(p.app.Pages)
	tag := sync.OnceValue(func() string { return tagOf(p.app.Pages) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache") // it asks each time, and gets only what is new
		w.Header().Set("ETag", tag())
		switch path := r.URL.Path; {
		case path == "/":
			http.ServeFileFS(w, r, p.app.Pages, "phone/index.html")
		case path == "/sw.js": // only from the top it may answer for the whole site
			http.ServeFileFS(w, r, p.app.Pages, "phone/sw.js")
		case strings.HasSuffix(path, "/"):
			http.NotFound(w, r)
		default:
			if strings.HasSuffix(path, ".webmanifest") {
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			files.ServeHTTP(w, r)
		}
	})
}

// tagOf changes with any of the files.
func tagOf(files fs.FS) string {
	sum := sha256.New()
	_ = fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(files, path)
		fmt.Fprintf(sum, "%s %d ", path, len(b))
		sum.Write(b)
		return err
	})
	return fmt.Sprintf(`"%x"`, sum.Sum(nil)[:12])
}

type phoneKey struct{}

// known lets a phone through that the user said yes to.
func (p *phones) known(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		x, err := p.find(r)
		if errors.Is(err, core.ErrNotFound) {
			http.Error(w, "this phone is not connected", http.StatusUnauthorized)
			return
		}
		if err != nil {
			p.fail(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), phoneKey{}, x)))
	}
}

// phoneOf is the phone that asks. known put it there.
func phoneOf(r *http.Request) phone { return r.Context().Value(phoneKey{}).(phone) }

func (p *phones) find(r *http.Request) (phone, error) {
	c, err := r.Cookie(phoneCookie)
	if err != nil {
		return phone{}, core.ErrNotFound
	}
	all, err := p.list(r.Context())
	if err != nil {
		return phone{}, err
	}
	for _, x := range all {
		if same(x, c.Value, ownOf(r).ID) {
			return x, nil
		}
	}
	return phone{}, core.ErrNotFound
}

func same(x phone, token, node string) bool {
	return x.Node == node && subtle.ConstantTimeCompare([]byte(x.Hash), []byte(hashOf(token))) == 1
}

func (p *phones) fail(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil {
		p.app.Log.ErrorContext(r.Context(), "answer a phone", "path", r.URL.Path, "error", err)
	}
	http.Error(w, "Kandoo has a problem", http.StatusInternalServerError)
}

// give sends what may be long, so it goes small over a mobile network.
func (p *phones) give(w http.ResponseWriter, r *http.Request, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		p.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if len(b) < 1<<10 || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Write(b)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(w)
	z.Write(b)
	z.Close()
}

func setToken(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: phoneCookie, Value: token, Path: "/", MaxAge: 400 * 24 * 60 * 60, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// Pairing is how far a phone is with coming in.
type Pairing struct {
	In      bool
	Refused bool
	Number  int
	Lang    string // of the Mac, until the phone has its own
}

// pair is asked again and again while the phone waits.
func (p *phones) pair(w http.ResponseWriter, r *http.Request) {
	own := ownOf(r)
	switch _, err := p.find(r); {
	case err == nil:
		p.give(w, r, Pairing{In: true})
		return
	case !errors.Is(err, core.ErrNotFound):
		p.fail(w, r, err)
		return
	}
	settings, err := p.app.core.Settings(r.Context())
	if err != nil {
		p.fail(w, r, err)
		return
	}
	lang, again := p.app.lang(settings), r.URL.Query().Has("again")
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, err := r.Cookie(phoneCookie); err == nil {
		for _, a := range p.waiting() {
			if same(a.phone, c.Value, own.ID) && !(a.refused && again) {
				a.seen = time.Now()
				p.give(w, r, Pairing{Refused: a.refused, Number: a.number, Lang: lang})
				return
			}
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(90))
	if err != nil {
		p.fail(w, r, err)
		return
	}
	token := rand.Text()
	a := &phoneAsk{phone: phone{ID: rand.Text(), Name: own.Name, Node: own.ID, Hash: hashOf(token)}, number: 10 + int(n.Int64()), seen: time.Now()}
	p.asks = append(slices.DeleteFunc(p.asks, func(old *phoneAsk) bool { return old.Node == own.ID }), a)
	setToken(w, token)
	p.give(w, r, Pairing{Number: a.number, Lang: lang})
	p.app.changed()
}

// allow lets a phone in that waits, or sends it away.
func (p *phones) allow(ctx context.Context, id string, yes bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.waiting(), func(a *phoneAsk) bool { return a.ID == id && !a.refused })
	if i < 0 {
		return core.ErrNotFound
	}
	defer p.app.changed()
	if !yes {
		p.asks[i].refused = true
		return nil
	}
	in := p.asks[i].phone
	in.At = time.Now()
	// The same phone may come once more, after its page was deleted from it.
	err := p.change(ctx, func(all []phone) []phone {
		return append(slices.DeleteFunc(all, func(x phone) bool { return x.Node == in.Node }), in)
	})
	if err == nil {
		p.asks = slices.Delete(p.asks, i, i+1)
		p.app.Log.InfoContext(ctx, "a phone was let in", "id", in.ID)
	}
	return err
}

func (p *phones) remove(ctx context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.app.Log.InfoContext(ctx, "a phone was removed", "id", id)
	return p.change(ctx, func(all []phone) []phone {
		return slices.DeleteFunc(all, func(x phone) bool { return x.ID == id })
	})
}

func (p *phones) giveState(w http.ResponseWriter, r *http.Request) {
	s, err := p.app.State(r.Context())
	if err != nil {
		p.fail(w, r, err)
		return
	}
	own := PhoneView{Push: phoneOf(r).Push != ""}
	if s.Call != nil && !s.Call.rings() && s.Call.Phone != phoneOf(r).ID {
		s.Call = nil
	}
	if key, err := p.pushKey(); err != nil { // everything else works without it
		p.app.Log.ErrorContext(r.Context(), "the key of the notifications", "error", err)
	} else if b, err := key.PublicKey.Bytes(); err == nil {
		own.PushKey = b64(b)
	}
	// What only the settings of the Mac show stays there.
	s.Homes, s.Git, s.SignedOut, s.Stores, s.Kept, s.Events, s.Changes, s.Phone = nil, nil, nil, nil, nil, nil, nil, own
	s.Speech = p.app.Speech.Packs()
	s.Messages = phoneMessages(s.Messages, s.Jobs, s.Roles)
	if c, err := r.Cookie(phoneCookie); err == nil {
		setToken(w, c.Value) // a browser forgets one that is never renewed
	}
	p.give(w, r, s)
}

// personalMessages is how many messages between the user and roles a phone gets.
// shortcut: the newest of all roles together, older ones stand on the Mac. Send a
// conversation when it is opened once somebody misses them.
const personalMessages = 400

// phoneMessages are those that wait for the user, those the board speaks of and
// those between the user and a role. The rest is long, and a phone shows none of it.
func phoneMessages(all []core.Message, jobs []core.Job, roles []RoleView) []core.Message {
	named, me, left := map[string]bool{}, map[string]bool{}, personalMessages
	for _, r := range roles {
		me[r.ID] = r.Person
	}
	for _, j := range jobs {
		named[j.MessageID] = true
		for _, w := range j.Waits {
			named[w.Message] = true
		}
	}
	return slices.DeleteFunc(all, func(m core.Message) bool { // the newest come first
		if me[m.FromRole] || me[m.ToRole] {
			left--
			if left >= 0 {
				return false
			}
		}
		return m.Status != core.Waiting && m.Status != core.Held && !named[m.ID]
	})
}

func (p *phones) leave(w http.ResponseWriter, r *http.Request) {
	if err := p.remove(r.Context(), phoneOf(r).ID); err != nil {
		p.fail(w, r, err)
		return
	}
	p.app.changed()
	w.WriteHeader(http.StatusNoContent)
}

func (p *phones) isOpen(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, of := range p.streams {
		if of == id {
			return true
		}
	}
	return false
}

// events tells a page that something changed, for as long as it is open.
func (p *phones) events(w http.ResponseWriter, r *http.Request) {
	id, ch := phoneOf(r).ID, make(chan struct{}, 1)
	p.mu.Lock()
	p.streams[ch] = id
	p.mu.Unlock()
	p.app.changed()
	defer func() {
		p.mu.Lock()
		delete(p.streams, ch)
		away := p.away
		p.mu.Unlock()
		p.app.changed()
		time.AfterFunc(away, func() {
			if !p.isOpen(id) {
				p.app.phoneGone(id)
			}
		})
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for text := "data: 1\n\n"; ; {
		if err := out.SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil {
			return
		}
		if _, err := io.WriteString(w, text); err != nil || out.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if _, err := p.find(r); err != nil {
				return // it was removed
			}
			text = "data: 1\n\n"
		case <-beat.C:
			text = ": \n\n"
		}
	}
}

// phoneMethods are what a phone may call: what its pages have a button for.
// Nothing here takes a path or a token, or shows a file on the Mac.
var phoneMethods = []string{
	"message.approve", "message.reject",
	"job.add", "job.ask", "job.raise", "job.move", "job.note", "job.answer", "job.review", "job.see", "wish.answer", "wish.forget",
	"chat.list", "chat.media", "chat.heard",
	"call.start", "call.answer", "call.say", "call.end", "call.report",
	"role.open", // work that is started needs its agent
	"command.run", "command.told", "screen.press", "screen.aside",
	"channel.defaults", "ask.accept", "ask.decline", "share.answer", "share.board", "role.card", "role.cardReject", "channel.capAnswer", "channel.accessAnswer", // all that waits for a yes
}

func phoneMay(method string, args json.RawMessage) error {
	switch method {
	case "setting":
		if in, err := decode[struct{ Key, Value string }](args); err != nil || in.Key != settingAside && in.Key != settingSpeech {
			return core.ErrNotAllowed
		}
		return nil
	case "job.add":
		if in, err := decode[core.NewJob](args); err != nil || len(in.Files) > 0 {
			return core.ErrNotAllowed
		}
	case "message.write", "role.write": // a file comes another way
		if in, err := decode[toRole](args); err != nil || len(in.Files) > 0 {
			return core.ErrNotAllowed
		}
		return nil
	case "chat.send":
		if in, err := decode[core.NewChat](args); err != nil || in.File != "" || len(in.Sound) > 0 {
			return core.ErrNotAllowed
		}
		return nil
	case "chat.look":
		return nil
	case "command.list": // only what it can run
		if in, err := decode[struct{ RoleID string }](args); err != nil || in.RoleID == "" {
			return core.ErrNotAllowed
		}
		return nil
	case "file.look": // a picture of a card or a message, by its id
		if in, err := decode[struct{ Key string }](args); err != nil || filepath.IsAbs(in.Key) {
			return core.ErrNotAllowed
		}
		return nil
	}
	if !slices.Contains(phoneMethods, method) {
		return core.ErrNotAllowed
	}
	return nil
}

func (p *phones) take(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Method string
		Args   json.RawMessage
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := phoneMay(in.Method, in.Args); err != nil {
		p.give(w, r, Reply(nil, fmt.Errorf("%q from a phone: %w", in.Method, err)))
		return
	}
	v, err := p.call(r, in.Method, in.Args)
	logFailed(r.Context(), p.app.Log, in.Method, err)
	p.give(w, r, Reply(v, err))
}

func (p *phones) call(r *http.Request, method string, args json.RawMessage) (any, error) {
	switch method {
	case "chat.look": // it is seen, but what is in front of the user on the Mac is something else
		in, err := decode[byID](args)
		if err != nil {
			return nil, err
		}
		return nil, p.app.core.SeeChat(r.Context(), in.ID)
	case "call.start":
		in, err := decode[callStart](args)
		if err != nil {
			return nil, err
		}
		own := ownOf(r)
		in.phone, in.page = phoneOf(r).ID, &own
		return p.app.startCall(r.Context(), in)
	case "call.answer":
		in, err := decode[callAnswer](args)
		if err != nil {
			return nil, err
		}
		own := ownOf(r)
		in.phone, in.page = phoneOf(r).ID, &own
		return nil, p.app.answerCall(r.Context(), in)
	case "role.open": // nobody is there to answer what a new session asks first
		in, err := decode[openRole](args)
		if err != nil {
			return nil, err
		}
		in.phone = true
		return p.app.openRole(r.Context(), in)
	case "command.run":
		in, err := decode[runCommand](args)
		if err != nil {
			return nil, err
		}
		in.phone = true
		return p.app.runCommand(r.Context(), in)
	case "ask.accept", "role.card", "share.board":
		return p.yes(r.Context(), method, args)
	}
	return p.app.Call(r.Context(), method, args)
}

// yes answers what waits for one. On the Mac the same methods also change what
// is settled already; a phone gets no further than the answer.
func (p *phones) yes(ctx context.Context, method string, args json.RawMessage) (any, error) {
	in, err := decode[struct {
		ID, Card string
		On       bool
	}](args)
	if err != nil {
		return nil, err
	}
	c := p.app.core
	if method == "role.card" {
		r, err := c.Role(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if r.CardNew == "" || in.Card != r.CardNew { // the agent wrote another one meanwhile
			return nil, core.ErrWrongStatus
		}
		return p.app.Call(ctx, method, args)
	}
	all, err := c.Shares(ctx)
	if err != nil {
		return nil, err
	}
	if method == "share.board" {
		if !slices.ContainsFunc(all, func(s core.Share) bool { return s.ID == in.ID && s.Board == core.BoardUnasked }) {
			return nil, core.ErrWrongStatus
		}
		return p.app.Call(ctx, method, args)
	}
	for _, s := range all { // a channel, with what is usual for the role
		for _, a := range s.Asks {
			if a.ID != in.ID {
				continue
			}
			side, _, err := c.Defaults(ctx, a.RoleID)
			if err != nil {
				return nil, err
			}
			return c.AcceptAsk(ctx, in.ID, side)
		}
	}
	return nil, core.ErrNotFound
}

// slow gives a request the time that a file needs over a mobile network.
func slow(w http.ResponseWriter) {
	c, until := http.NewResponseController(w), time.Now().Add(15*time.Minute)
	_ = c.SetReadDeadline(until)
	_ = c.SetWriteDeadline(until)
}

// giveSpeech gives what turns speech into text, so that no sound has to leave the phone.
func (p *phones) giveSpeech(files fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slow(w)
		w.Header().Set("Cache-Control", "no-cache") // the page keeps it itself
		http.ServeFileFS(w, r, files, r.PathValue("file"))
	}
}

// sendFile sends a picture, a file or a recording in a chat. The form holds a
// core.NewChat as "chat" and the content as "file".
func (p *phones) sendFile(w http.ResponseWriter, r *http.Request) {
	slow(w)
	r.Body = http.MaxBytesReader(w, r.Body, core.ChatFileMB<<20+1<<16)
	err := r.ParseMultipartForm(1 << 20)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
		p.give(w, r, Reply(nil, core.ErrTooBig))
		return
	}
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	take := p.takeFile
	if r.URL.Path == "/message" {
		take = p.takeAttachments
	}
	v, err := take(r)
	logFailed(r.Context(), p.app.Log, "send a file", err)
	p.give(w, r, Reply(v, err))
}

func (p *phones) takeFile(r *http.Request) (any, error) {
	in, err := decode[core.NewChat](json.RawMessage(r.FormValue("chat")))
	if err != nil {
		return nil, err
	}
	src, about, err := r.FormFile("file")
	if err != nil {
		return nil, fmt.Errorf("a file is missing: %w", core.ErrInvalid)
	}
	defer src.Close()
	if in.File, in.Sound = "", nil; in.Voice > 0 {
		if in.Sound, err = io.ReadAll(src); err != nil {
			return nil, err
		}
		return p.app.core.SendChat(r.Context(), in)
	}
	dir, err := os.MkdirTemp("", "kandoo-phone-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if in.File, err = keepIn(dir, about.Filename, src); err != nil {
		return nil, err
	}
	return p.app.core.SendChat(r.Context(), in)
}

// toRole is a message of the user to an own role, by ID, or to one of a
// colleague, by RemoteID.
type toRole struct {
	ID, RemoteID string
	core.NewMessage
}

// takeAttachments sends a message with its files.
func (p *phones) takeAttachments(r *http.Request) (any, error) {
	in, err := decode[toRole](json.RawMessage(r.FormValue("message")))
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "kandoo-phone-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in.Files = nil
	for i, about := range r.MultipartForm.File["file"] {
		path, err := takeOne(filepath.Join(dir, strconv.Itoa(i)), about) // two may have the same name
		if err != nil {
			return nil, err
		}
		in.Files = append(in.Files, path)
	}
	if in.ID != "" {
		return p.app.core.WriteToOwn(r.Context(), in.ID, in.NewMessage)
	}
	return p.app.core.WriteTo(r.Context(), in.RemoteID, in.NewMessage)
}

func takeOne(dir string, about *multipart.FileHeader) (string, error) {
	src, err := about.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	return keepIn(dir, about.Filename, src)
}

// keepIn writes what a phone sent into dir, under the name it has there.
func keepIn(dir, name string, src io.Reader) (string, error) {
	name = filepath.Base(name)
	if name == "." || name == ".." || name == "/" {
		return "", fmt.Errorf("a file without a name: %w", core.ErrInvalid)
	}
	path := filepath.Join(dir, name)
	return path, copyTo(path, src)
}

func copyTo(path string, src io.Reader) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	return errors.Join(err, f.Close())
}

// giveFile lets the phone save a file of a chat or a message. It is never shown
// as a page: somebody else made it.
func (p *phones) giveFile(find func(context.Context, string) (core.File, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := find(r.Context(), r.PathValue("file"))
		if errors.Is(err, core.ErrNotFound) || err == nil && !f.Here {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			p.fail(w, r, err)
			return
		}
		src, err := os.Open(p.app.core.FilePath(f.ID))
		if err != nil {
			p.fail(w, r, err)
			return
		}
		defer src.Close()
		slow(w)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
		http.ServeContent(w, r, "", time.Time{}, src)
	}
}
