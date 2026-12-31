package app

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Serajian/kandoo/core"
)

// handset is a phone in front of the door of a desk.
type handset struct {
	t      *testing.T
	d      *desk
	cookie string
}

// withPhone opens the door for the phone "p1" of the user.
func withPhone(t *testing.T) (*desk, *handset) {
	t.Helper()
	d := newDesk(t)
	return d, openDoor(d)
}

func openDoor(d *desk) *handset {
	d.t.Helper()
	t := d.t
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	d.net.mu.Lock()
	d.net.web = ln.Addr().String()
	d.net.mu.Unlock()
	d.net.come("p1")
	must[any](d, "setting", obj{"Key": "phone", "Value": "1"})
	eventually(t, "the door is open", func() bool { return strings.HasPrefix(d.state().Phone.Door.Link, "https://"+d.net.web+"/#") })
	return &handset{t: t, d: d}
}

func (l *loopback) come(id string) { l.mu.Lock(); defer l.mu.Unlock(); l.caller = id }

func (h *handset) do(method, path, body string, change ...func(*http.Request)) *http.Response {
	h.t.Helper()
	r, err := http.NewRequestWithContext(h.t.Context(), method, "http://"+h.d.net.web+path, strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	if h.cookie != "" {
		r.AddCookie(&http.Cookie{Name: phoneCookie, Value: h.cookie})
	}
	for _, f := range change {
		f(r)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { resp.Body.Close() })
	for _, c := range resp.Cookies() {
		if c.Name == phoneCookie {
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
				h.t.Errorf("the token is not kept safe: %s", c)
			}
			h.cookie = c.Value
		}
	}
	return resp
}

func (h *handset) pair(path string) (out Pairing) {
	h.t.Helper()
	if err := json.NewDecoder(h.do("POST", path, "").Body).Decode(&out); err != nil {
		h.t.Fatal(err)
	}
	return out
}

// letIn goes the whole way of a phone that comes for the first time.
func (h *handset) letIn() {
	h.t.Helper()
	h.pair("/pair")
	must[any](h.d, "phone.answer", obj{"ID": h.d.state().Phone.Asks[0].ID, "Yes": true})
	if !h.pair("/pair").In {
		h.t.Fatal("the phone is not in after a yes")
	}
}

func (h *handset) call(method string, args any) (out Answer) {
	h.t.Helper()
	body, err := json.Marshal(obj{"Method": method, "Args": args})
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.NewDecoder(h.do("POST", "/call", string(body)).Body).Decode(&out); err != nil {
		h.t.Fatal(err)
	}
	return out
}

func TestPhone_ComesInOnlyAfterAYesOnTheMac(t *testing.T) {
	d, h := withPhone(t)
	if got := h.do("GET", "/state", "").StatusCode; got != http.StatusUnauthorized {
		t.Errorf("before it asked: want 401, got %d", got)
	}
	first := h.pair("/pair")
	if again := h.pair("/pair"); first.In || first.Number < 10 || again != first {
		t.Errorf("want one number as long as it waits, got %+v and %+v", first, again)
	}
	asks := d.state().Phone.Asks
	if len(asks) != 1 || asks[0].Number != first.Number || asks[0].Name != "pixel" {
		t.Fatalf("want the same number on the Mac, got %+v", asks)
	}
	for _, path := range []string{"/state", "/events"} {
		if got := h.do("GET", path, "").StatusCode; got != http.StatusUnauthorized {
			t.Errorf("%s before the yes: want 401, got %d", path, got)
		}
	}
	if got := h.do("POST", "/call", `{"Method":"job.see","Args":{"ID":"1"}}`).StatusCode; got != http.StatusUnauthorized {
		t.Errorf("a call before the yes: want 401, got %d", got)
	}

	must[any](d, "phone.answer", obj{"ID": asks[0].ID, "Yes": true})
	if !h.pair("/pair").In {
		t.Error("want the phone in after the yes")
	}
	var s State
	resp := h.do("GET", "/state", "")
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil || resp.StatusCode != http.StatusOK || s.Version != "1.0.0" {
		t.Errorf("want the state, got %s, %+v, %v", resp.Status, s, err)
	}

	d.net.come("p2")
	if got := h.do("GET", "/state", "").StatusCode; got != http.StatusUnauthorized {
		t.Errorf("the token on another device: want 401, got %d", got)
	}
	d.net.come("p1")
	must[any](d, "phone.remove", obj{"ID": d.state().Phone.Phones[0].ID})
	if got := h.do("GET", "/state", "").StatusCode; got != http.StatusUnauthorized {
		t.Errorf("after it was removed: want 401, got %d", got)
	}
}

func TestPhone_StaysOutAfterANoUntilTheUserTriesAgain(t *testing.T) {
	d, h := withPhone(t)
	h.pair("/pair")
	id := d.state().Phone.Asks[0].ID
	must[any](d, "phone.answer", obj{"ID": id, "Yes": false})
	if got := h.pair("/pair"); !got.Refused || got.In || len(d.state().Phone.Asks) != 0 {
		t.Errorf("want it refused and no question left, got %+v", got)
	}
	if _, err := call[any](d, "phone.answer", obj{"ID": id, "Yes": true}); err == nil {
		t.Error("a yes after the no: want an error")
	}
	if got := h.pair("/pair?again"); got.Refused || len(d.state().Phone.Asks) != 1 {
		t.Errorf("want a new question, got %+v", got)
	}
}

func TestPhone_ShutsOutEverybodyElse(t *testing.T) {
	d, h := withPhone(t)
	h.letIn()
	foreign := func(r *http.Request) { r.Host = "evil.example.org" }
	if got := h.do("GET", "/", "", foreign).StatusCode; got != http.StatusMisdirectedRequest {
		t.Errorf("under a foreign name: want 421, got %d", got)
	}
	site := func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }
	if got := h.do("POST", "/call", `{}`, site).StatusCode; got != http.StatusForbidden {
		t.Errorf("from another site: want 403, got %d", got)
	}
	d.net.come("")
	for _, path := range []string{"/", "/state", "/sw.js"} {
		if got := h.do("GET", path, "").StatusCode; got != http.StatusForbidden {
			t.Errorf("%s for a stranger: want 403, got %d", path, got)
		}
	}
}

func TestPhone_GetsTheSpeechModelsOnlyOnceItIsLetIn(t *testing.T) {
	d, h := withPhone(t)
	if err := os.MkdirAll(d.dir+" Speech", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.dir+" Speech", "en-fa.tzf.gz"), []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"/speech/en-fa.tzf.gz": "model", "/speech/engine/tinyasr.wasm": "engine"}
	for path := range files {
		if got := h.do("GET", path, "").StatusCode; got != http.StatusUnauthorized {
			t.Errorf("%s before the user said yes: want 401, got %d", path, got)
		}
	}
	h.letIn()
	for path, want := range files {
		resp := h.do("GET", path, "")
		if b, _ := io.ReadAll(resp.Body); string(b) != want || resp.ContentLength != int64(len(want)) {
			t.Errorf("%s: want %q and its size, got %d %q of %d", path, want, resp.StatusCode, b, resp.ContentLength)
		}
		if p := resp.Header.Get("Content-Security-Policy"); !strings.Contains(p, "script-src 'self' 'wasm-unsafe-eval';") || !strings.Contains(p, "media-src 'self' blob:;") { // the film of the start
			t.Errorf("%s: the engine may not run under %q", path, p)
		}
	}
	var s State
	if err := json.NewDecoder(h.do("GET", "/state", "").Body).Decode(&s); err != nil || len(s.Speech) == 0 {
		t.Errorf("want the languages in the state, got %d and %v", len(s.Speech), err)
	}
	if got := h.do("GET", "/speech/..%2Fkandoo.db", "").StatusCode; got == http.StatusOK {
		t.Error("a file outside the folder was given")
	}
	if got := h.call("setting", obj{"Key": "speech_lang", "Value": "en"}); got.Code != "" || d.state().Settings["speech_lang"] != "en" {
		t.Errorf("want the spoken language changed, got %+v", got)
	}
}

func TestPhone_CallsOnlyWhatItsPagesNeed(t *testing.T) {
	d, h := withPhone(t)
	h.letIn()
	role, _, _ := d.twoRoles()
	if got := h.call("job.add", obj{"ProjectID": role.ProjectID, "RoleID": role.ID, "Title": "From the phone"}); got.Code != "" || len(d.state().Jobs) != 1 {
		t.Errorf("want the task on the board, got %+v", got)
	}
	if got := h.call("setting", obj{"Key": "aside", "Value": `["x"]`}); got.Code != "" {
		t.Errorf("want a project set aside, got %+v", got)
	}
	if got := h.call("file.look", obj{"Key": "no-such-file"}); got.Code != "not_found" {
		t.Errorf("want a picture looked for by its id, got %+v", got)
	}
	for method, args := range map[string]obj{
		"job.add":       {"ProjectID": role.ProjectID, "Title": "x", "Files": []string{"/etc/passwd"}},
		"setting":       {"Key": "phone", "Value": "1"},
		"repo.token":    {"RoleID": role.ID, "Token": "x"},
		"phone.answer":  {"ID": "x", "Yes": true},
		"file.look":     {"Key": "/etc/passwd"},
		"chat.send":     {"PeerID": "x", "File": "/etc/passwd"},
		"chat.show":     {"ID": "x"},
		"pick.files":    {},
		"url.open":      {"URL": "https://example.org"},
		"nothing":       {},
		"role.write":    {"ID": role.ID, "Kind": "question", "Title": "x", "Files": []string{"/etc/passwd"}},
		"message.write": {"RemoteID": "x", "Kind": "question", "Title": "x", "Files": []string{"/etc/passwd"}},
		"message.send":  {"FromRole": role.ID, "Kind": "question", "Title": "x"},
	} {
		if got := h.call(method, args); got.Code != "not_allowed" {
			t.Errorf("%s(%v): want not_allowed, got %+v", method, args, got)
		}
	}
}

func TestPhone_GetsOnlyTheMessagesItShows(t *testing.T) {
	got := phoneMessages([]core.Message{{ID: "old", Status: core.Delivered}, {ID: "asks", Status: core.Waiting}, {ID: "sends", Status: core.Held}, {ID: "work", Status: core.Delivered}, {ID: "asked", Status: core.Delivered}},
		[]core.Job{{MessageID: "work", Waits: []core.Wait{{Message: "asked"}}}}, nil)
	var ids []string
	for _, m := range got {
		ids = append(ids, m.ID)
	}
	if want := []string{"asks", "sends", "work", "asked"}; !slices.Equal(ids, want) {
		t.Errorf("want %v, got %v", want, ids)
	}
}

func TestPhone_GetsTheNewestMessagesBetweenTheUserAndRoles(t *testing.T) {
	var all []core.Message
	for i := range personalMessages + 5 {
		m := core.Message{ID: strconv.Itoa(i), Status: core.Done, FromRole: "me", ToRole: "r"}
		if i%2 > 0 {
			m.FromRole, m.ToRole = m.ToRole, m.FromRole
		}
		all = append(all, m)
	}
	all = append(all, core.Message{ID: "others", Status: core.Done, FromRole: "r", ToRole: "r2"})
	got := phoneMessages(all, nil, []RoleView{{Role: core.Role{ID: "me", Person: true}}, {Role: core.Role{ID: "r"}}, {Role: core.Role{ID: "r2"}}})
	if len(got) != personalMessages || got[0].ID != "0" || got[len(got)-1].ID != strconv.Itoa(personalMessages-1) {
		t.Errorf("want the first %d, got %d", personalMessages, len(got))
	}
}

func TestPhone_WritesToARoleAndHearsItsAnswer(t *testing.T) {
	d, h := withPhone(t)
	service := &bringer{status: http.StatusCreated}
	d.app.phones.http = &http.Client{Transport: service}
	h.letIn()
	h.push(pushTo)
	role, other, _ := d.twoRoles()
	if got := h.call("setting", obj{"Key": "aside", "Value": `["` + role.ProjectID + `"]`}); got.Code != "" {
		t.Fatalf("want the project set aside, got %+v", got)
	}
	if got := h.call("role.write", obj{"ID": role.ID, "Kind": "question", "Title": "Is it done?"}); got.Code != "" {
		t.Fatalf("want it sent, got %+v", got)
	}
	if got := h.form("/message", "message", obj{"ID": role.ID, "Kind": "question", "Title": "And this?", "Files": []string{"/etc/passwd"}}, "a.txt", "one"); got.Code != "" {
		t.Fatalf("want it sent with its file, got %+v", got)
	}
	mine := h.state().Messages
	if len(mine) != 2 || mine[1].Title != "Is it done?" || mine[0].ToRole != role.ID || len(mine[0].Files) != 1 || mine[0].Files[0].Name != "a.txt" {
		t.Fatalf("want both on the phone and only the file it sent, got %+v", mine)
	}
	if b, _ := io.ReadAll(h.do("GET", "/message/"+mine[0].Files[0].ID, "").Body); string(b) != "one" {
		t.Errorf("want the file back, got %q", b)
	}
	if _, err := d.app.core.Send(t.Context(), core.NewMessage{ChannelID: mine[0].ChannelID, FromRole: role.ID, Kind: core.Answer, ReplyTo: mine[1].ID, Title: "Yes"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the phone rings although the project is set aside", func() bool { return service.rang() == 1 })
	if got := h.form("/message", "message", obj{"ID": "nothing", "Kind": "question", "Title": "x"}, "a.txt", "one"); got.Code != "not_found" {
		t.Errorf("to nobody: %+v", got)
	}
	if got := h.form("/message", "message", obj{"RemoteID": other.ID, "Kind": "question", "Title": "x"}, "a.txt", "one"); got.Code != "not_allowed" {
		t.Errorf("to a role nobody shares: %+v", got)
	}
}

func TestPhone_CanLeaveByItself(t *testing.T) {
	d, h := withPhone(t)
	h.letIn()
	if got := h.do("POST", "/leave", "").StatusCode; got != http.StatusNoContent {
		t.Errorf("want 204, got %d", got)
	}
	if got := h.do("GET", "/state", "").StatusCode; got != http.StatusUnauthorized || len(d.state().Phone.Phones) != 0 {
		t.Errorf("want it out and forgotten, got %d", got)
	}
}

func TestPhone_HearsOfAChangeUntilItIsRemoved(t *testing.T) {
	d, h := withPhone(t)
	h.letIn()
	stream := bufio.NewScanner(h.do("GET", "/events", "").Body)
	next := func() bool {
		for stream.Scan() {
			if stream.Text() == "data: 1" {
				return true
			}
		}
		return false
	}
	if !next() {
		t.Fatal("want a word at once, so that nothing is missed while it connects")
	}
	eventually(t, "the Mac sees that it is open", func() bool { return d.state().Phone.Phones[0].Open })
	d.project("Shop", "")
	if !next() {
		t.Fatal("want a word after a change")
	}
	must[any](d, "phone.remove", obj{"ID": d.state().Phone.Phones[0].ID})
	for next() {
		// what was on its way
	}
	if err := stream.Err(); err != nil && err != io.ErrUnexpectedEOF {
		t.Errorf("want the end of the stream, got %v", err)
	}
	eventually(t, "nobody is there any more", func() bool { return len(d.state().Phone.Phones) == 0 })
}

func TestPhone_FindsTheDoorClosedWhenTheUserSwitchesItOff(t *testing.T) {
	d, h := withPhone(t)
	h.letIn()
	must[any](d, "setting", obj{"Key": "phone", "Value": "0"})
	eventually(t, "nobody listens", func() bool {
		c, err := net.Dial("tcp", d.net.web)
		if err == nil {
			c.Close()
		}
		return err != nil
	})
	if got := d.state().Phone; got.Door.Link != "" || len(got.Phones) != 1 {
		t.Errorf("want no link and the phone still known, got %+v", got)
	}
}

func TestPages_AreSentAgainOnlyWhenTheyChanged(t *testing.T) {
	d, h := withPhone(t)
	_ = d
	resp := h.do("GET", "/", "")
	if b, _ := io.ReadAll(resp.Body); string(b) != "<p>phone</p>" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("want the page of the phone and its policy, got %q %v", b, resp.Header)
	}
	known := func(r *http.Request) { r.Header.Set("If-None-Match", resp.Header.Get("ETag")) }
	if got := h.do("GET", "/sw.js", "", known).StatusCode; got != http.StatusNotModified {
		t.Errorf("what the phone has: want 304, got %d", got)
	}
	if got := h.do("GET", "/phone/", "").StatusCode; got != http.StatusNotFound {
		t.Errorf("a folder: want 404, got %d", got)
	}
	if a, b := tagOf(fstest.MapFS{"a": {Data: []byte("1")}}), tagOf(fstest.MapFS{"a": {Data: []byte("2")}}); a == b {
		t.Error("other files have the same tag")
	}
}

var phoneEngine = fstest.MapFS{"tinyasr.wasm": {Data: []byte("engine")}}

var phonePages = fstest.MapFS{"phone/index.html": {Data: []byte("<p>phone</p>")}, "phone/sw.js": {Data: []byte("1")}}

// On the Mac the same methods are settings too.
func TestPhone_SaysYesOnlyToWhatWaitsForOne(t *testing.T) {
	ali, sara := newDesk(t), newDesk(t)
	h := openDoor(ali)
	h.letIn()
	ws := must[core.Workspace](ali, "workspace.add", obj{"Name": "Work"})
	project := ali.project("Shop", ws.ID)
	role := func(d *desk, name string) core.Role {
		return must[[]core.Role](d, "roles.add", obj{"ProjectID": project, "Folders": []obj{{"Path": t.TempDir(), "Agents": []string{"claude"}, "Name": name}}})[0]
	}
	backend := role(ali, "backend")
	must[any](sara, "invite.accept", obj{"Link": must[struct{ Link string }](ali, "share.new", obj{"WorkspaceID": ws.ID, "Here": true}).Link})
	must[any](sara, "ask.new", obj{"RoleID": role(sara, "frontend").ID, "RemoteID": backend.ID})
	eventually(t, "the request", func() bool { s := ali.state().Shares; return len(s) == 1 && len(s[0].Asks) == 1 })

	share := ali.state().Shares[0]
	if got := h.call("ask.accept", obj{"ID": share.Asks[0].ID, "Side": obj{"AskIn": false}}); got.Code != "invalid" {
		t.Errorf("want no settings from a phone, got %+v", got)
	}
	if got := h.call("ask.accept", obj{"ID": share.Asks[0].ID}); got.Code != "" {
		t.Fatalf("want the channel open, got %+v", got)
	}
	if c := ali.state().Channels; len(c) != 1 || !c[0].Sides[0].AskIn {
		t.Errorf("want what is usual for the role, got %+v", c)
	}
	if got := h.call("share.board", obj{"ID": share.ID, "On": share.Board != core.BoardOn}); got.Code != "too_late" {
		t.Errorf("the board is settled: want no change from a phone, got %+v", got)
	}
	if got := h.call("role.card", obj{"ID": backend.ID, "Card": "mine"}); got.Code != "too_late" {
		t.Errorf("no card waits: want none written from a phone, got %+v", got)
	}
	if _, err := ali.app.core.ProposeCard(t.Context(), backend.ID, "the server"); err != nil {
		t.Fatal(err)
	}
	if got := h.call("role.card", obj{"ID": backend.ID, "Card": "mine"}); got.Code != "too_late" {
		t.Errorf("want only the card that waits, got %+v", got)
	}
	if got := h.call("role.card", obj{"ID": backend.ID, "Card": "the server"}); got.Code != "" || ali.role(backend.ID).Card != "the server" {
		t.Errorf("want the card of the agent, got %+v, %q", got, ali.role(backend.ID).Card)
	}
}
