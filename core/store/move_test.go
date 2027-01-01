package store

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// twoSpaces is a user with a channel over the first space, and a second one.
// They may be the same server and bucket.
type twoSpaces struct {
	ali, sara person
	a, b      *space
	from, to  core.Store
}

func newTwoSpaces(t *testing.T, same bool) *twoSpaces {
	t.Helper()
	x := &twoSpaces{}
	x.ali, x.sara = twoPeople(t)
	x.ali.m.settle = 0
	add := func(s *space, srv *httptest.Server, name string) core.Store {
		t.Helper()
		out, err := x.ali.core.PutStore(t.Context(), core.Store{Kind: "minio", Name: name, Endpoint: srv.URL, Bucket: "mail", KeyID: "me", Keep: true}, "secret")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	serve := func(s *space) *httptest.Server {
		srv := httptest.NewServer(s)
		t.Cleanup(srv.Close)
		return srv
	}
	x.a = &space{objects: map[string][]byte{}}
	at := serve(x.a)
	x.from = add(x.a, at, "old")
	if x.b = x.a; !same {
		x.b = &space{objects: map[string][]byte{}}
		at = serve(x.b)
	}
	x.to = add(x.b, at, "new")
	if err := x.ali.m.Use(t.Context(), x.from.ID, "c1"); err != nil {
		t.Fatal(err)
	}
	carry(t, x.ali, x.sara)
	return x
}

// fileOf is what lies in the file of a message: enough to go up in parts for
// one that is called large.
func fileOf(title string) []byte {
	if title == "large" {
		return bytes.Repeat([]byte(title), 4_000_000)
	}
	return []byte(title)
}

// leave is a message with a file that Sara leaves in the space of Ali.
func (x *twoSpaces) leave(t *testing.T, title string) core.Message {
	t.Helper()
	if err := os.WriteFile(filepath.Join(x.sara.role.Folder, "a.txt"), fileOf(title), 0o600); err != nil {
		t.Fatal(err)
	}
	msg, err := x.sara.core.Send(t.Context(), core.NewMessage{ChannelID: "c1", FromRole: x.sara.role.ID, Kind: core.Notice, Title: title, Files: []string{"a.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := x.sara.m.Push(t.Context()); err != nil {
		t.Fatal(err)
	}
	return msg
}

func (x *twoSpaces) arrived(t *testing.T, msg core.Message) {
	t.Helper()
	got, err := x.ali.core.Message(t.Context(), msg.ID)
	if err != nil {
		t.Errorf("%q is lost: %v", msg.Title, err)
		return
	}
	if b, err := os.ReadFile(x.ali.core.FilePath(got.Files[0].ID)); err != nil || !bytes.Equal(b, fileOf(msg.Title)) {
		t.Errorf("file of %q: got %d bytes, %v", msg.Title, len(b), err)
	}
}

// kept counts the copies that the data and the server know of.
func (x *twoSpaces) kept(t *testing.T, storeID string, on *space) (known, there int) {
	t.Helper()
	all, err := x.ali.core.Kept(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range all {
		if k.StoreID == storeID {
			known++
			for name := range on.objects {
				if strings.HasSuffix(name, "/"+k.ID) {
					there++
				}
			}
		}
	}
	return known, there
}

func TestMove_TakesEverythingToTheOtherSpace(t *testing.T) {
	t.Parallel()
	for name, same := range map[string]bool{"another server": false, "the same bucket once more": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			x := newTwoSpaces(t, same)
			first := x.leave(t, "read and kept")
			if err := x.ali.m.Pull(t.Context(), x.from.ID); err != nil {
				t.Fatal(err)
			}
			picture := "data:image/jpeg;base64,Zm9v"
			at, err := x.ali.m.PutPicture(t.Context(), x.from.ID, picture)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := x.ali.core.SetAvatar(t.Context(), x.ali.role.ID, "mark:globe", at); err != nil {
				t.Fatal(err)
			}
			waiting := x.leave(t, "still waiting")
			var late core.Message
			x.a.before = func(r *http.Request) bool {
				if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/minio/admin/") && late.ID == "" {
					late.ID = "on its way"
					late = x.leave(t, "just before the key goes")
					if err := x.ali.m.Remove(t.Context(), x.to.ID); !errors.Is(err, errMoving) {
						t.Errorf("remove the new space during the move: want errMoving, got %v", err)
					}
				}
				return false
			}

			if err := x.ali.m.Move(t.Context(), x.from.ID, x.to.ID, true); err != nil {
				t.Fatal(err)
			}
			for _, msg := range []core.Message{first, waiting, late} {
				x.arrived(t, msg)
			}
			if known, there := x.kept(t, x.to.ID, x.b); known != 6 || there != 6 {
				t.Errorf("want 3 messages and 3 files kept in the new space, got %d known and %d there", known, there)
			}
			if want := 7; len(x.b.objects) != want {
				t.Errorf("want %d objects with the picture, got %d", want, len(x.b.objects))
			}
			if !same && len(x.a.objects) != 0 {
				t.Errorf("want the old space empty, got %d objects", len(x.a.objects))
			}
			if r, err := x.ali.core.Role(t.Context(), x.ali.role.ID); err != nil {
				t.Error(err)
			} else if got, err := x.ali.m.Picture(t.Context(), r.Photo); err != nil || got != picture {
				t.Errorf("picture: got %q, %v", got, err)
			}
			if all, err := x.ali.core.Stores(t.Context()); err != nil || len(all) != 1 || all[0].ID != x.to.ID {
				t.Errorf("want only the new space left, got %+v, %v", all, err)
			}

			// Sara goes on over the new space, after a yes when it is elsewhere.
			carry(t, x.ali, x.sara)
			if !same {
				if err := x.sara.core.AnswerAccess(t.Context(), "c1", true); err != nil {
					t.Fatal(err)
				}
			}
			next := x.leave(t, "over the new space")
			if err := x.ali.m.Pull(t.Context(), x.to.ID); err != nil {
				t.Fatal(err)
			}
			x.arrived(t, next)
		})
	}
}

func TestMove_ThatFailsHalfWayLosesNothingAndGoesOnLater(t *testing.T) {
	t.Parallel()
	x := newTwoSpaces(t, false)
	first := x.leave(t, "read and kept")
	if err := x.ali.m.Pull(t.Context(), x.from.ID); err != nil {
		t.Fatal(err)
	}
	puts := 0
	x.b.before = func(r *http.Request) bool {
		if r.Method == http.MethodPut && !strings.HasPrefix(r.URL.Path, "/minio/") {
			puts++
		}
		return puts == 3 && r.Method == http.MethodPut // the check, the first copy, and then no more
	}
	if err := x.ali.m.Move(t.Context(), x.from.ID, x.to.ID, true); err == nil {
		t.Fatal("want an error when the new space refuses a copy, got nil")
	}
	if known, there := x.kept(t, x.from.ID, x.a); known != 2 || there != 2 || len(x.b.objects) != 0 {
		t.Errorf("want both copies in the old space and none in the new one, got %d known, %d there, %d in the new", known, there, len(x.b.objects))
	}
	between := x.leave(t, "after the failure") // the old key still works

	x.b.before = nil
	if err := x.ali.m.Move(t.Context(), x.from.ID, x.to.ID, true); err != nil {
		t.Fatal(err)
	}
	x.arrived(t, first)
	x.arrived(t, between)
	if known, there := x.kept(t, x.to.ID, x.b); known != 4 || there != 4 || len(x.a.objects) != 0 {
		t.Errorf("want 4 copies in the new space, got %d known, %d there, %d left in the old", known, there, len(x.a.objects))
	}
}

func TestMove_PassesOverACopyThatSomebodyDeletedByHand(t *testing.T) {
	t.Parallel()
	x := newTwoSpaces(t, false)
	x.leave(t, "read and kept")
	if err := x.ali.m.Pull(t.Context(), x.from.ID); err != nil {
		t.Fatal(err)
	}
	clear(x.a.objects)
	if err := x.ali.m.Move(t.Context(), x.from.ID, x.to.ID, false); err != nil {
		t.Fatal(err)
	}
	if all, err := x.ali.core.Kept(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("want nothing noted as kept, got %+v, %v", all, err)
	}
	if all, err := x.ali.core.Stores(t.Context()); err != nil || len(all) != 2 {
		t.Errorf("want the old space to stay, got %d spaces, %v", len(all), err)
	}
}

func TestMove_ReadsWhatCameInAtTheVeryLastMoment(t *testing.T) {
	t.Parallel()
	x := newTwoSpaces(t, false)
	// An upload that began before the key was deleted ends after the last look.
	var late core.Message
	closed, lists := false, 0
	x.a.before = func(r *http.Request) bool {
		switch {
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/minio/admin/"):
			closed = true
		case closed && r.URL.Query().Get("list-type") == "2":
			if lists++; lists == 2 {
				x.a.mu.Lock()
				x.a.dead = nil
				x.a.mu.Unlock()
				late = x.leave(t, "at the very last moment")
			}
		}
		return false
	}
	if err := x.ali.m.Move(t.Context(), x.from.ID, x.to.ID, true); err != nil {
		t.Fatal(err)
	}
	if late.ID == "" {
		t.Fatal("the late message was never sent: the test is out of step")
	}
	x.arrived(t, late)
	if len(x.a.objects) != 0 {
		t.Errorf("want the old space empty, got %d objects", len(x.a.objects))
	}
}

// TestGarage moves between two real servers, there and back again.
// KANDOO_TEST_GARAGE is address,admin address,token of each, with a space
// between the two.
func TestGarage_MovesToAnotherServerAndBack(t *testing.T) {
	servers := strings.Fields(os.Getenv("KANDOO_TEST_GARAGE"))
	if len(servers) != 2 {
		t.Skip("KANDOO_TEST_GARAGE is not set")
	}
	x := &twoSpaces{}
	x.ali, x.sara = twoPeople(t)
	add := func(server string) core.Store {
		t.Helper()
		conf := strings.Split(server, ",")
		s := core.Store{Kind: "garage", Name: "garage", Endpoint: conf[0], Admin: conf[1], Keep: true}
		if err := x.ali.m.Check(t.Context(), s, conf[2]); err != nil {
			t.Fatalf("check: %v", err)
		}
		s, err := x.ali.core.PutStore(t.Context(), s, conf[2])
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	from, to := add(servers[0]), add(servers[1])
	if err := x.ali.m.Use(t.Context(), from.ID, "c1"); err != nil {
		t.Fatal(err)
	}
	carry(t, x.ali, x.sara)
	sent := []core.Message{x.leave(t, "large")}
	if err := x.ali.m.Pull(t.Context(), from.ID); err != nil {
		t.Fatal(err)
	}
	picture := "data:image/jpeg;base64," + strings.Repeat("Zm9v", 50_000)
	at, err := x.ali.m.PutPicture(t.Context(), from.ID, picture)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.ali.core.SetAvatar(t.Context(), x.ali.role.ID, "mark:globe", at); err != nil {
		t.Fatal(err)
	}
	// The way back reads every copy from the second server: one that is not
	// there would be forgotten, and the count would be wrong.
	for _, way := range [][2]string{{from.ID, to.ID}, {to.ID, from.ID}} {
		sent = append(sent, x.leave(t, "waiting"))
		old, err := x.ali.core.Place(t.Context(), "c1")
		if err != nil {
			t.Fatal(err)
		}
		if err := x.ali.m.Move(t.Context(), way[0], way[1], way[0] == to.ID); err != nil {
			t.Fatal(err)
		}
		for _, msg := range sent {
			x.arrived(t, msg)
		}
		if all, err := x.ali.core.Kept(t.Context()); err != nil || len(all) != 2*len(sent) || all[0].StoreID != way[1] {
			t.Errorf("want %d copies in the new space, got %d, %v", 2*len(sent), len(all), err)
		}
		r, err := x.ali.core.Role(t.Context(), x.ali.role.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := x.ali.m.Picture(t.Context(), r.Photo); err != nil || got != picture || !strings.HasPrefix(r.Photo, way[1]) {
			t.Errorf("picture at %s: got %d characters, %v", r.Photo, len(got), err)
		}
		if way[0] == from.ID {
			_, p, err := x.ali.m.open(t.Context(), from.ID)
			if err != nil {
				t.Fatal(err)
			}
			c, err := p.owner(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if there, err := c.BucketExists(t.Context(), old.Bucket); there {
				t.Errorf("want the old bucket gone, %v", err)
			}
		}
		carry(t, x.ali, x.sara)
		if err := x.sara.core.AnswerAccess(t.Context(), "c1", true); err != nil {
			t.Fatal(err)
		}
	}
}
