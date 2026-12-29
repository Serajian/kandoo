package speech

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

const model = "a model of two languages"

func init() {
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	voices = file{"voices.gz", 6, sum("voices")}
	packs = []pack{{"en-fa", []string{"en", "fa"}, int64(len(model)), sum(model), false}, {"ku", []string{"ku-Sorani"}, 4, sum("kurd"), true}}
}

// store has a server that answers with files, by name.
func store(t *testing.T, files map[string]string) *Store {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		switch {
		case !ok:
			http.NotFound(w, r)
		case text == "hang":
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("a mo"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			w.Write([]byte(text))
		}
	}))
	t.Cleanup(srv.Close)
	return &Store{Dir: filepath.Join(t.TempDir(), "Speech"), HTTP: srv.Client(), URL: srv.URL}
}

func install(t *testing.T, s *Store, id string) error {
	t.Helper()
	done := make(chan error, 1)
	if err := s.Install(t.Context(), id, func(err error) { done <- err }); err != nil {
		return err
	}
	return <-done
}

func TestInstall_BringsAModelAndRemoveTakesItAway(t *testing.T) {
	s := store(t, map[string]string{"voices.gz": "voices", "en-fa.tzf.gz": model})
	if p := s.Packs()[0]; p.Here || p.Size != int64(len(model)+6) {
		t.Errorf("before: %+v, want one that is not here and needs both files", p)
	}
	if err := install(t, s, "en-fa"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(s.Dir, "en-fa.tzf.gz"))
	if err != nil || string(got) != model {
		t.Errorf("the file holds %q, %v", got, err)
	}
	if p := s.Packs()[0]; !p.Here || p.Busy || p.Size != int64(len(model)) {
		t.Errorf("after: %+v, want one that is here", p)
	}
	if p := s.Packs()[1]; p.Here || p.Size != 4 {
		t.Errorf("the other model: %+v, want it to need only its own file now", p)
	}
	if err := s.Remove("en-fa"); err != nil {
		t.Fatal(err)
	}
	if s.Packs()[0].Here || s.Remove("en-fa") != nil {
		t.Error("the model is still here, or a second removal fails")
	}
}

func TestInstall_KeepsNothingOfAFileThatIsNotTheRightOne(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"other content": {"voices.gz": "voices", "en-fa.tzf.gz": strings.Repeat("x", len(model))},
		"too long":      {"voices.gz": "voices", "en-fa.tzf.gz": model + "x"},
		"cut":           {"voices.gz": "voices", "en-fa.tzf.gz": model[:5]},
		"not there":     {"voices.gz": "voices"},
	} {
		t.Run(name, func(t *testing.T) {
			s := store(t, files)
			if err := install(t, s, "en-fa"); !errors.Is(err, ErrDownload) {
				t.Errorf("want ErrDownload, got %v", err)
			}
			if p := s.Packs()[0]; p.Here || p.Busy || !p.Broke || p.Error == "" {
				t.Errorf("%+v, want one that says that the line broke", p)
			}
			left, err := os.ReadDir(s.Dir)
			if err != nil || len(left) != 1 || left[0].Name() != "voices.gz" {
				t.Errorf("left behind: %v, %v", left, err)
			}
			files["en-fa.tzf.gz"] = model
			if err := install(t, s, "en-fa"); err != nil || s.Packs()[0].Error != "" {
				t.Errorf("another try: %v, %+v", err, s.Packs()[0])
			}
		})
	}
}

func TestRemove_StopsAModelOnItsWay(t *testing.T) {
	s := store(t, map[string]string{"voices.gz": "voices", "en-fa.tzf.gz": "hang"})
	done := make(chan error)
	if err := s.Install(t.Context(), "en-fa", func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	for range 1000 {
		if s.Packs()[0].Got == 10 { // the voices and what came of the model
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if p := s.Packs()[0]; !p.Busy || p.Got != 10 {
		t.Errorf("on its way: %+v, want 10 bytes", p)
	}
	if err := install(t, s, "en-fa"); !errors.Is(err, core.ErrConflict) {
		t.Errorf("a second one at the same time: %v, want ErrConflict", err)
	}
	if err := s.Remove("en-fa"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("the download ended with %v", err)
	}
	if p := s.Packs()[0]; p.Here || p.Busy || p.Error != "" {
		t.Errorf("%+v, want one as if nothing had happened", p)
	}
}

func TestInstall_KnowsOnlyTheModelsOfTheList(t *testing.T) {
	if err := install(t, store(t, nil), "../x"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}
