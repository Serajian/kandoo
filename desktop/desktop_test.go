package desktop

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Serajian/kandoo/core"
)

func TestFirstLanguage_IsPersianOnlyWhenPersianIsFirst(t *testing.T) {
	for list, want := range map[string]string{
		"(\n    \"fa-IR\",\n    \"en-US\"\n)\n": "fa",
		"(\n    \"en-US\",\n    \"fa-IR\"\n)\n": "en",
		"(\n    fa\n)\n":                        "fa",
		"":                                      "en",
	} {
		if got := firstLanguage(list); got != want {
			t.Errorf("firstLanguage(%q) = %q, want %q", list, got, want)
		}
	}
}

func TestLaunchAgent_KeepsAnOddPathWhole(t *testing.T) {
	const exe = "/Applications/A & <B>/Kandoo"
	var list struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(launchAgent(exe), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Args) != 2 || list.Args[0] != exe || list.Args[1] != quietFlag {
		t.Errorf("arguments = %q", list.Args)
	}
}

func TestPartPage_TakesOnlyThePartsOfAProjectOrRole(t *testing.T) {
	for part, want := range map[string]bool{
		"project/01a2-c4/msg:0m-1":     true,
		"project/01a2/set:01a2/chan":   true,
		"role/0b/card:0b":              true,
		"":                             false,
		"prefs/01a2/msg:0m":            false,
		"project/01a2/page:01a2":       true,
		"project/01a2/job:0m":          true,
		"project/01a2/all:0m":          false,
		"project/01a2/msg:0m?x=1":      false,
		"project/../msg:0m":            false,
		"project/01a2/msg:0m\n":        false,
		"https://x.test/project/a/b:c": false,
	} {
		if got := partPage.MatchString(part); got != want {
			t.Errorf("%q: got %v, want %v", part, got, want)
		}
	}
}

func TestSendable_LeavesFoldersOut(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "order.json")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := sendable([]string{dir, file}); !slices.Equal(got.Files, []string{file}) || !got.Others {
		t.Errorf("a folder and a file: got %+v", got)
	}
	if got := sendable([]string{file}); got.Others {
		t.Errorf("a file alone: got %+v", got)
	}
}

// The name in the script is the only link between it and the service.
func TestAssets_CallTheServiceByItsRealName(t *testing.T) {
	js, err := fs.ReadFile(files, "ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), "'github.com/Serajian/kandoo/desktop.UI.'") {
		t.Error("app.js calls the service by another name")
	}
}

func TestAssets_ServePagesAndSpeechUnderTheSamePolicy(t *testing.T) {
	assets, err := Assets(fstest.MapFS{"tinyasr.wasm": {Data: []byte("engine")}}, fstest.MapFS{"en-fa.tzf.gz": {Data: []byte("model")}}, http.NotFoundHandler())
	if err != nil {
		t.Fatal(err)
	}
	h := assets.Middleware(assets.Handler)
	for path, want := range map[string]string{"/speech/engine/tinyasr.wasm": "engine", "/speech/en-fa.tzf.gz": "model", "/hear.js": "WebAssembly"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: status %d, without %q", path, w.Code, want)
		}
		if p := w.Header().Get("Content-Security-Policy"); !strings.Contains(p, "default-src 'self'; script-src 'self' 'wasm-unsafe-eval';") {
			t.Errorf("%s: policy %q", path, p)
		}
	}
}

func TestMacSound_EndsWithTheCall(t *testing.T) {
	call, hangUp := context.WithCancel(t.Context())
	listen := func(ctx context.Context) (io.ReadCloser, int, error) {
		r, w := io.Pipe()
		context.AfterFunc(ctx, func() { w.CloseWithError(ctx.Err()) })
		go func() {
			_, _ = w.Write([]byte("a tone"))
			hangUp()
		}()
		return r, 48000, nil
	}
	w := httptest.NewRecorder()
	macSound(listen, func() context.Context { return call }, slog.New(slog.DiscardHandler)).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/sound/mac", nil))
	if w.Body.String() != "a tone" || w.Header().Get("Sound-Rate") != "48000" {
		t.Errorf("got %q at the rate %q", w.Body, w.Header().Get("Sound-Rate"))
	}
}

func TestMacSound_IsNotHeardOutsideOfACall(t *testing.T) {
	listen := func(context.Context) (io.ReadCloser, int, error) {
		t.Error("it listened to the Mac")
		return nil, 0, errors.ErrUnsupported
	}
	s := &shell{}
	h := macSound(listen, s.during, slog.New(slog.DiscardHandler))
	try := func() {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/sound/mac", nil))
		if w.Code != http.StatusConflict {
			t.Errorf("status %d", w.Code)
		}
	}
	try()
	s.Calling(false, true)
	call := s.during()
	s.Calling(false, false)
	if call.Err() == nil {
		t.Error("the end of the call did not end what goes with it")
	}
	try()
}

func TestMarks_AreTheOnesTheInterfaceDraws(t *testing.T) {
	js, err := fs.ReadFile(files, "ui/marks.js")
	if err != nil {
		t.Fatal(err)
	}
	var drawn []string
	for _, m := range regexp.MustCompile(`(?m)^  ([a-z]+):\[`).FindAllStringSubmatch(string(js), -1) {
		drawn = append(drawn, m[1])
	}
	if !slices.Equal(drawn, core.Marks) {
		t.Errorf("marks.js draws %q, core.Marks has %q", drawn, core.Marks)
	}
}
