package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

func TestAgentPhoto_LiesInTheSpaceOfTheUserOrIsOnlySmallWithoutOne(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	r, _, _ := d.twoRoles()
	var dot bytes.Buffer
	if err := errors.Join(png.Encode(&dot, image.NewGray(image.Rect(0, 0, 200, 200))), os.WriteFile(filepath.Join(r.Folder, "dot.png"), dot.Bytes(), 0o600)); err != nil {
		t.Fatal(err)
	}
	set := func() error {
		_, err := agent.NewClient(d.dir).Do(t.Context(), "role", agent.Request{Folder: r.Folder, Photo: "dot.png"})
		return err
	}
	eventually(t, "the socket for agents", func() bool { _, err := os.Stat(agent.SocketPath(d.dir)); return err == nil })
	if err := set(); err != nil {
		t.Fatal(err)
	}
	if got, err := d.app.core.Role(t.Context(), r.ID); err != nil || got.Photo != "" || !strings.HasPrefix(got.Avatar, "data:image/jpeg") {
		t.Errorf("without a space: want the small picture alone, got %.30q, %q, %v", got.Avatar, got.Photo, err)
	}

	puts := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.URL.Query()["location"]; ok {
			io.WriteString(w, `<LocationConstraint></LocationConstraint>`)
			return
		}
		io.Copy(io.Discard, r.Body)
		if r.Method == http.MethodPut {
			puts <- r.URL.Path
		}
		w.Header().Set("ETag", `"x"`)
		w.Header().Set("Last-Modified", "Mon, 28 Dec 2026 10:00:00 GMT")
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			w.Header().Set("Content-Length", "6")
			io.WriteString(w, "sealed")
		}
	}))
	t.Cleanup(srv.Close)
	space, err := d.app.core.PutStore(t.Context(), core.Store{Kind: "minio", Name: "home", Endpoint: srv.URL, Bucket: "mail", KeyID: "me"}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := set(); err != nil {
		t.Fatal(err)
	}
	if at := <-puts; !strings.HasPrefix(at, "/mail/kandoo-pictures/") {
		t.Errorf("the large picture went to %s", at)
	}
	got, err := d.app.core.Role(t.Context(), r.ID)
	if err != nil || !strings.HasPrefix(got.Photo, space.ID+"/") || !strings.HasPrefix(got.Avatar, "data:image/jpeg") {
		t.Errorf("want the small picture and where the large one is, got %.30q, %q, %v", got.Avatar, got.Photo, err)
	}

	// The picture goes along to another space of the user.
	next, err := d.app.core.PutStore(t.Context(), core.Store{Kind: "minio", Name: "next", Endpoint: srv.URL, Bucket: "other", KeyID: "me"}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.app.Call(t.Context(), "store.move", fmt.Appendf(nil, `{"From":%q,"To":%q,"Remove":true}`, space.ID, next.ID)); err != nil {
		t.Fatal(err)
	}
	if at := <-puts; !strings.HasPrefix(at, "/other/kandoo-pictures/") {
		t.Errorf("the large picture moved to %s", at)
	}
	if all, err := d.app.core.Stores(t.Context()); err != nil || len(all) != 1 || all[0].ID != next.ID {
		t.Errorf("want only the new space left, got %+v, %v", all, err)
	}
}
