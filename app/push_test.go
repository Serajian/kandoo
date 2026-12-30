package app

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

// bringer stands for the services that bring a notification to a phone.
type bringer struct {
	mu     sync.Mutex
	status int
	got    []*http.Request
}

func (b *bringer) RoundTrip(r *http.Request) (*http.Response, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.got = append(b.got, r)
	return &http.Response{StatusCode: b.status, Status: http.StatusText(b.status), Body: http.NoBody, Request: r}, nil
}

func (b *bringer) rang() int { b.mu.Lock(); defer b.mu.Unlock(); return len(b.got) }

const pushTo = "https://fcm.googleapis.com/fcm/send/secret-of-the-phone"

// push posts what the page posts, and gives the code of the answer.
func (h *handset) push(to string) string {
	h.t.Helper()
	var out Answer
	body, _ := json.Marshal(obj{"Endpoint": to})
	if err := json.NewDecoder(h.do("POST", "/push", string(body)).Body).Decode(&out); err != nil {
		h.t.Fatal(err)
	}
	return out.Code
}

func (h *handset) state() (s State) {
	h.t.Helper()
	if err := json.NewDecoder(h.do("GET", "/state", "").Body).Decode(&s); err != nil {
		h.t.Fatal(err)
	}
	return s
}

// send posts a file of a chat the way the page does.
func (h *handset) send(about obj, name, content string) Answer {
	h.t.Helper()
	return h.form("/chat", "chat", about, name, content)
}

func (h *handset) form(path, field string, about obj, name, content string) (out Answer) {
	h.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	b, _ := json.Marshal(about)
	form.WriteField(field, string(b))
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		h.t.Fatal(err)
	}
	io.WriteString(part, content)
	form.Close()
	resp := h.do("POST", path, body.String(), func(r *http.Request) { r.Header.Set("Content-Type", form.FormDataContentType()) })
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		h.t.Fatalf("%s: %v", resp.Status, err)
	}
	return out
}

func TestPush_RingsAPhoneThatDoesNotShowKandoo(t *testing.T) {
	ali, sara := callers(t)
	service := &bringer{status: http.StatusCreated}
	ali.app.phones.http = &http.Client{Transport: service}
	h := openDoor(ali)
	h.letIn()
	write := func() {
		t.Helper()
		before := len(must[ChatTalk](ali, "chat.list", obj{"ID": ali.person()}).Messages)
		must[any](sara, "chat.send", obj{"PeerID": sara.person(), "Body": "very private words"})
		eventually(t, "the words arrive", func() bool {
			return len(must[ChatTalk](ali, "chat.list", obj{"ID": ali.person()}).Messages) == before+1
		})
	}
	if s := h.state(); s.Phone.Push || s.Phone.PushKey == "" {
		t.Fatalf("want the key and no notifications yet, got %+v", s.Phone)
	}
	if code := h.push(pushTo); code != "" || !h.state().Phone.Push {
		t.Fatalf("want notifications on, got %q", code)
	}
	write()
	eventually(t, "the phone rings", func() bool { return service.rang() == 1 })
	if r := service.got[0]; r.URL.String() != pushTo || r.ContentLength != 0 || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
		t.Errorf("want a signed word to the phone and nothing in it, got %s %v, %d bytes", r.URL, r.Header, r.ContentLength)
	}

	stream := h.do("GET", "/events", "")
	bufio.NewReader(stream.Body).ReadString('\n')
	write()
	eventually(t, "the Mac tells it", func() bool {
		ali.shell.mu.Lock()
		defer ali.shell.mu.Unlock()
		return len(ali.shell.notes) > 0 && strings.HasPrefix(ali.shell.notes[len(ali.shell.notes)-1].Body, "2 new")
	})
	stream.Body.Close()
	eventually(t, "the page is closed", func() bool { return !ali.state().Phone.Phones[0].Open })
	if n := service.rang(); n != 1 {
		t.Errorf("rang %d times, want no notification while Kandoo is open on the phone", n)
	}

	service.mu.Lock()
	service.status = http.StatusGone
	service.mu.Unlock()
	write()
	eventually(t, "an address that is gone is forgotten", func() bool { return !h.state().Phone.Push })
}

// word is what the phone asks for when a notification comes.
func (h *handset) word() (w PushWord) {
	h.t.Helper()
	if err := json.NewDecoder(h.do("GET", "/word", "").Body).Decode(&w); err != nil {
		h.t.Fatal(err)
	}
	return w
}

func TestPush_RingsAPhoneAgainAndAgainWhileSomebodyCalls(t *testing.T) {
	for name, tc := range map[string]struct {
		end    func(ali, sara *desk, id string)
		missed bool
	}{
		"nobody answers":  {func(_, sara *desk, id string) { must[any](sara, "call.end", obj{"ID": id}) }, true},
		"the Mac does":    {func(ali, _ *desk, id string) { must[any](ali, "call.answer", obj{"ID": id}) }, false},
		"the Mac says no": {func(ali, _ *desk, id string) { must[any](ali, "call.end", obj{"ID": id}) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			ali, sara := callers(t)
			service := &bringer{status: http.StatusCreated}
			ali.app.phones.http = &http.Client{Transport: service}
			ali.app.phones.beat = 20 * time.Millisecond
			h := openDoor(ali)
			h.letIn()
			h.push(pushTo)
			if w := h.word(); w != (PushWord{}) {
				t.Errorf("want no word of a call before there is one, got %+v", w)
			}
			id := sara.ring(true)
			eventually(t, "the phone rings again and again", func() bool { return service.rang() > 3 })
			caller := ali.state().Peers[0].Name
			if w := h.word(); w != (PushWord{Who: caller, Video: true, Rings: true}) {
				t.Errorf("want who calls, got %+v", w)
			}
			service.mu.Lock()
			first := service.got[0]
			service.mu.Unlock()
			if first.ContentLength != 0 || first.Header.Get("TTL") != "45" {
				t.Errorf("want nothing in it, and no ring that comes too late, got %d bytes, TTL %q", first.ContentLength, first.Header.Get("TTL"))
			}

			tc.end(ali, sara, id)
			eventually(t, "the phone hears of the end", func() bool { return !h.word().Rings })
			if w := h.word(); w != (PushWord{Who: caller, Video: true, Missed: tc.missed}) {
				t.Errorf("want missed %v, got %+v", tc.missed, w)
			}
			time.Sleep(100 * time.Millisecond) // what is on its way arrives
			n := service.rang()
			time.Sleep(200 * time.Millisecond)
			if more := service.rang(); more != n {
				t.Errorf("rang %d times more after the end", more-n)
			}
			service.mu.Lock()
			defer service.mu.Unlock()
			for _, r := range service.got {
				if r.Header.Get("TTL") != "45" {
					t.Error("want the missed call told once, not also as something that waits")
				}
			}
		})
	}
}

func TestPush_StaysSilentAboutACallWhileEverythingIsHeld(t *testing.T) {
	ali, sara := callers(t)
	service := &bringer{status: http.StatusCreated}
	ali.app.phones.http = &http.Client{Transport: service}
	h := openDoor(ali)
	h.letIn()
	h.push(pushTo)
	must[any](ali, "snooze", obj{"Scope": "all", "Until": time.Now().Add(time.Hour)})
	sara.ring(false)
	eventually(t, "the call is there", func() bool { return ali.state().Call.rings() })
	time.Sleep(200 * time.Millisecond)
	if n := service.rang(); n != 0 || h.word() != (PushWord{}) {
		t.Errorf("rang %d times with the word %+v, want nothing", n, h.word())
	}
}

func TestPush_TakesOnlyTheAddressOfAService(t *testing.T) {
	_, h := withPhone(t)
	h.letIn()
	for _, bad := range []string{"http://web.push.apple.com/x", "https://127.0.0.1/x", "https://web.push.apple.com:81/x", "https://a@web.push.apple.com/x", "https://web.push.apple.com.evil.org/x", "x"} {
		if code := h.push(bad); code != "invalid" {
			t.Errorf("%s: want invalid, got %q", bad, code)
		}
	}
	if h.push(pushTo); h.push("") != "" || h.state().Phone.Push {
		t.Error("want notifications off again")
	}
}

func TestPushWord_IsSignedWithTheKeyThePhoneKnows(t *testing.T) {
	d := newDesk(t)
	key, err := d.app.phones.pushKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	word, err := pushWord(key, pushTo, now)
	if err != nil {
		t.Fatal(err)
	}
	token, public, _ := strings.Cut(strings.TrimPrefix(word, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(&key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("the signature is wrong")
	}
	if want, _ := key.PublicKey.Bytes(); public != b64(want) {
		t.Errorf("the key beside it is %q", public)
	}
	var claims struct {
		Aud string
		Exp int64
	}
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if err := json.Unmarshal(b, &claims); err != nil || claims.Aud != "https://fcm.googleapis.com" || claims.Exp > now.Add(24*time.Hour).Unix() || claims.Exp <= now.Unix() {
		t.Errorf("claims = %s", b)
	}
	d.app.phones.key = nil // as after a new start
	if again, err := d.app.phones.pushKey(); err != nil || !again.Equal(key) {
		t.Errorf("want the same key from the keychain, got %v", err)
	}
}

func TestPhone_SendsAndSavesFilesOfAChat(t *testing.T) {
	ali, sara := callers(t)
	h := openDoor(ali)
	h.letIn()
	if got := h.send(obj{"PeerID": ali.person(), "Body": "look", "File": "/etc/passwd"}, "plan <1>.html", "<script>1</script>"); got.Code != "" {
		t.Fatalf("want it sent, got %+v", got)
	}
	if got := h.send(obj{"PeerID": ali.person(), "Voice": 3}, "blob", "\x00\x00\x00\x20ftypM4A sound"); got.Code != "" {
		t.Fatalf("want the recording sent, got %+v", got)
	}
	var there []core.Chat
	eventually(t, "both arrive", func() bool {
		there = must[ChatTalk](sara, "chat.list", obj{"ID": sara.person()}).Messages
		return len(there) == 2
	})
	if f := there[0].File; f == nil || f.Name != "plan <1>.html" || there[0].Body != "look" || there[1].Voice != 3 {
		t.Fatalf("want the file with its words and the recording, got %+v", there)
	}
	mine := must[ChatTalk](ali, "chat.list", obj{"ID": ali.person()}).Messages
	resp := h.do("GET", "/chat/"+mine[0].File.ID, "")
	if b, _ := io.ReadAll(resp.Body); string(b) != "<script>1</script>" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || resp.Header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("want the file to be saved and never shown, got %q %v", b, resp.Header)
	}
	if got := h.do("GET", "/chat/nothing", "").StatusCode; got != http.StatusNotFound {
		t.Errorf("no such file: want 404, got %d", got)
	}
	if got := h.send(obj{"PeerID": "nobody"}, "a.txt", "a"); got.Code == "" {
		t.Error("to nobody: want an error")
	}
	if got := h.send(obj{"PeerID": ali.person()}, "large.bin", strings.Repeat("x", core.ChatFileMB<<20+1<<17)); got.Code != "too_big" {
		t.Errorf("a file that is too large: want too_big, got %+v", got)
	}
}
