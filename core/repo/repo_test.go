package repo

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestParse_ReadsEveryFormOfAnAddress(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Repo{
		"git@github.com:ali/shop.git":               {"github", "ali/shop"},
		"https://github.com/ali/shop":               {"github", "ali/shop"},
		"ssh://git@gitlab.com:22/team/sub/shop.git": {"gitlab", "team/sub/shop"},
		"hamgit.ir/ali/shop/":                       {"hamgit", "ali/shop"},
	} {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v, want %v", in, got, err, want)
		}
	}
}

func TestParse_RefusesHostsThatWouldGetTheToken(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", "https://github.com.evil.org/a/b", "https://evil.org/github.com/a", "https://github.com/a", "https://github.com/a/../b", "https://github.com/a/b/c"} {
		if got, err := Parse(in); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("Parse(%q) = %v, %v, want ErrInvalid", in, got, err)
		}
	}
}

func TestRemote_LeavesAPasswordOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://ali:secret@github.com/ali/shop.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git: %v %s", err, out)
		}
	}
	if got := Remote(t.Context(), dir); got != "https://github.com/ali/shop.git" {
		t.Errorf("Remote() = %q", got)
	}
}

func TestNews_TellsOnlyWhatCameAfterTheFirstLook(t *testing.T) {
	t.Parallel()
	push := func(id int, at string) string {
		return fmt.Sprintf(`{"id":%d,"after":"abc","ref":"refs/heads/main","timestamp":"2026-12-27T%sZ","activity_type":"push","actor":{"login":"ali"}}`, id, at)
	}
	pushes, tag := push(1, "10:00:00"), `"one"`
	asked := 0
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path == "/repos/ali/shop/actions/runs" {
			fmt.Fprint(w, `{"workflow_runs":[]}`)
			return
		}
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		asked++
		w.Header().Set("ETag", tag)
		fmt.Fprint(w, "["+pushes+"]")
	}))
	defer ts.Close()
	c := Client{Token: "token", BaseURL: ts.URL, HTTP: ts.Client()}
	var seen Seen
	news := func() []Item {
		t.Helper()
		got, _, err := c.News(t.Context(), Repo{"github", "ali/shop"}, &seen)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := news(); len(got) != 0 {
		t.Errorf("first look = %v, want no news", got)
	}
	if got := news(); len(got) != 0 || asked != 1 {
		t.Errorf("nothing changed = %v after %d full answers", got, asked)
	}
	// The second push came within the same second as the first.
	pushes, tag = push(3, "10:00:05")+","+push(2, "10:00:00")+","+pushes, `"two"`
	if got := news(); len(got) != 2 || got[0].ID != "2" || got[1].ID != "3" || got[1].Ref != "main" || got[1].By != "ali" {
		t.Errorf("news = %+v, want the pushes 2 and 3", got)
	}
}

func TestNews_ToldApartByWhatTheServiceRefuses(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]error{http.StatusUnauthorized: ErrToken, http.StatusNotFound: ErrAccess, http.StatusForbidden: ErrAccess} {
		ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		_, _, err := Client{BaseURL: ts.URL, HTTP: ts.Client()}.News(t.Context(), Repo{"gitlab", "a/b"}, new(Seen))
		if !errors.Is(err, want) {
			t.Errorf("status %d = %v, want %v", status, err, want)
		}
		ts.Close()
	}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer ts.Close()
	_, _, err := Client{BaseURL: ts.URL, HTTP: ts.Client()}.News(t.Context(), Repo{"gitlab", "a/b"}, new(Seen))
	if e, ok := errors.AsType[RateError](err); !ok || e.Until.IsZero() {
		t.Errorf("too many requests = %v, want a RateError", err)
	}
}
