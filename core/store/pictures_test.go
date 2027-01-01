package store

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// space is a tiny MinIO: put, get, list and delete, and keys that stop working
// once they were deleted.
type space struct {
	mu      sync.Mutex
	objects map[string][]byte
	dead    map[string]bool // deleted keys
	// before sees each request first and can refuse it.
	before func(*http.Request) (refuse bool)
}

func (s *space) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.before != nil && s.before(r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	// Before the lock: what is written may be read from here at the same time.
	body, err := unchunk(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/minio/admin/") {
		if old := r.URL.Query().Get("accessKey"); old != "" {
			if s.dead == nil {
				s.dead = map[string]bool{}
			}
			s.dead[old] = true
		}
		return
	}
	_, who, _ := strings.Cut(r.Header.Get("Authorization"), "Credential=")
	if who, _, _ = strings.Cut(who, "/"); s.dead[who] {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.URL.Query().Get("list-type") == "2" {
		io.WriteString(w, `<ListBucketResult>`)
		for name, b := range s.objects {
			if name, ok := strings.CutPrefix(name, r.URL.Path); ok && strings.HasPrefix(name, r.URL.Query().Get("prefix")) {
				fmt.Fprintf(w, `<Contents><Key>%s</Key><Size>%d</Size></Contents>`, name, len(b))
			}
		}
		io.WriteString(w, `</ListBucketResult>`)
		return
	}
	if _, ok := r.URL.Query()["location"]; ok {
		io.WriteString(w, `<LocationConstraint></LocationConstraint>`)
		return
	}
	switch r.Method {
	case http.MethodPut:
		s.objects[r.URL.Path] = body
		w.Header().Set("ETag", `"x"`)
	case http.MethodGet, http.MethodHead:
		b, ok := s.objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", `"x"`)
		w.Header().Set("Last-Modified", "Mon, 28 Dec 2026 10:00:00 GMT")
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		w.Write(b)
	case http.MethodDelete:
		delete(s.objects, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}
}

// unchunk reads a body that the client signed in pieces: size;signature, bytes.
func unchunk(r *http.Request) ([]byte, error) {
	if !strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		return io.ReadAll(r.Body)
	}
	var out bytes.Buffer
	body := bufio.NewReader(r.Body)
	for {
		head, err := body.ReadString('\n')
		if err != nil {
			return nil, err
		}
		var n int64
		if _, err := fmt.Sscanf(head, "%x;", &n); err != nil {
			return nil, err
		}
		if n == 0 {
			return out.Bytes(), nil
		}
		if _, err := io.CopyN(&out, body, n); err != nil {
			return nil, err
		}
		if _, err := body.Discard(2); err != nil {
			return nil, err
		}
	}
}

func TestPicture_LiesSealedInTheSpaceUntilItIsDropped(t *testing.T) {
	t.Parallel()
	s := &space{objects: map[string][]byte{}}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	ali, _ := twoPeople(t)
	home, err := ali.core.PutStore(t.Context(), core.Store{Kind: "minio", Name: "home", Endpoint: srv.URL, Bucket: "mail", KeyID: "me"}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	put := func(want string) string {
		t.Helper()
		at, err := ali.m.PutPicture(t.Context(), home.ID, want)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	want := "data:image/jpeg;base64," + strings.Repeat("Zm9v", 50_000)
	at := put(want)
	for name, b := range s.objects {
		if !strings.HasPrefix(name, "/mail/kandoo-pictures/") || bytes.Contains(b, []byte("Zm9vZm9v")) {
			t.Errorf("object %s lies in the wrong place or can be read by anybody", name)
		}
	}
	if got, err := ali.m.Picture(t.Context(), at); err != nil || got != want {
		t.Errorf("read back %d characters, %v, want the %d written", len(got), err, len(want))
	}
	if err := ali.m.DropPicture(t.Context(), at); err != nil {
		t.Fatal(err)
	}
	if len(s.objects) != 0 {
		t.Errorf("%d objects left after the drop", len(s.objects))
	}

	if _, err := ali.core.SetAvatar(t.Context(), ali.role.ID, "mark:globe", put(want)); err != nil {
		t.Fatal(err)
	}
	if err := ali.m.Remove(t.Context(), home.ID); err != nil {
		t.Fatal(err)
	}
	r, err := ali.core.Role(t.Context(), ali.role.ID)
	if err != nil || r.Photo != "" || r.Avatar != "mark:globe" || len(s.objects) != 0 {
		t.Errorf("after the space was removed: photo %q, avatar %q, %d objects, %v", r.Photo, r.Avatar, len(s.objects), err)
	}
}

func TestPictures_GetABucketOfTheirOwnWhereChannelsShareNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answers map[string]string
		make    func(at string) provider
		want    []string
	}{
		"garage, first time": {
			answers: map[string]string{"GET /v2/ListKeys": `[{"id":"OWN","name":"kandoo-owner"}]`, "GET /v2/GetKeyInfo": `{"accessKeyId":"OWN","secretAccessKey":"own"}`,
				"POST /v2/CreateBucket": `{"id":"b-id"}`, "POST /v2/AllowBucketKey": `{}`},
			make: func(at string) provider { return garage{base{core.Store{Kind: "garage", Admin: at}, "secret"}} },
			want: []string{`CreateBucket  {"globalAlias":"kandoo-pictures"}`, `{"accessKeyId":"OWN","bucketId":"b-id","permissions":{"owner":false,"read":true,"write":true}}`},
		},
		"r2, first time": {
			answers: map[string]string{"POST /accounts/acc/r2/buckets": `{"result":{}}`},
			make: func(at string) provider {
				return r2{base{core.Store{Kind: "r2", Endpoint: "https://acc.r2.cloudflarestorage.com"}, "secret"}, at}
			},
			want: []string{`{"name":"kandoo-pictures"}`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			at, calls := service(t, tc.answers)
			bucket, err := tc.make(at).pictures(t.Context())
			if err != nil || bucket != "kandoo-pictures" {
				t.Fatalf("bucket %q, %v\n%s", bucket, err, calls())
			}
			for _, want := range tc.want {
				if !strings.Contains(calls(), want) {
					t.Errorf("want a call with %s, got\n%s", want, calls())
				}
			}
		})
	}
}
