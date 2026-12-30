package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/app/changes"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"
)

// Reads the manifest the way the app does, so every Mac is seen to get its own build.
func TestRun_OffersEachKindOfMacItsOwnSignedZip(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "k", "update.key")
	var public, out bytes.Buffer
	if err := run([]string{"-key", key, "-new"}, &public); err != nil {
		t.Fatal(err)
	}
	pub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(public.String()))
	zips := map[string]string{"arm64": "Kandoo-Apple.zip", "amd64": "Kandoo-Intel.zip"}
	args := []string{"-key", key, "-version", newest(t), "-url", "https://example.org/v1"}
	for arch, name := range zips {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("the app for "+arch), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, arch+"="+filepath.Join(dir, name))
	}
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(out.Bytes()) }))
	defer server.Close()
	from, err := endpoint.New(endpoint.Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	for arch, name := range zips {
		got, err := from.Check(t.Context(), updater.CheckRequest{CurrentVersion: "1.0.0", Platform: "darwin", Arch: arch})
		if err != nil || got == nil {
			t.Fatalf("%s: release = %v, err = %v", arch, got, err)
		}
		digest := sha256.Sum256([]byte("the app for " + arch))
		if got.Version != newest(t) || len(changes.Since(got.Notes, "1.0.0")) == 0 || got.Metadata["endpoint.artifact.url"] != "https://example.org/v1/"+name || got.Artifact.Size != int64(len("the app for "+arch)) {
			t.Errorf("%s is offered %+v", arch, got)
		}
		if v := got.Verification; !bytes.Equal(v.Digest, digest[:]) || !ed25519.Verify(pub, digest[:], v.Signature) {
			t.Errorf("%s: the signature does not fit the zip", arch)
		}
	}
}

func TestRun_RefusesAZipThatDoesNotSayForWhichMac(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "update.key")
	if err := run([]string{"-key", key, "-new"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-key", key, "-version", newest(t), "-url", "https://example.org", "Kandoo.zip"}, &bytes.Buffer{}); err == nil {
		t.Error("a zip for no kind of Mac was taken")
	}
}

// GitHub has the zip and says what it is; the signature has to be the same.
func TestRun_SignsAZipItIsOnlyToldAboutLikeOneItHas(t *testing.T) {
	dir := t.TempDir()
	key, zip := filepath.Join(dir, "update.key"), filepath.Join(dir, "Kandoo-Apple.zip")
	if err := run([]string{"-key", key, "-new"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zip, []byte("the app"), 0o600); err != nil {
		t.Fatal(err)
	}
	artifacts := func(zip string) (string, error) {
		var out bytes.Buffer
		err := run([]string{"-key", key, "-version", newest(t), "-url", "https://example.org", "arm64=" + zip}, &out)
		_, list, _ := strings.Cut(out.String(), `"artifacts"`) // what comes before holds the time
		return list, err
	}
	want, err := artifacts(zip)
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("the app")))
	if got, err := artifacts("Kandoo-Apple.zip,7," + sum); err != nil || got != want {
		t.Errorf("got %s, err = %v, want %s", got, err, want)
	}
	for _, bad := range []string{"Kandoo-Apple.zip,7", "Kandoo-Apple.zip,," + sum, "Kandoo-Apple.zip,0," + sum, "Kandoo-Apple.zip,7,", "Kandoo-Apple.zip,7," + sum[2:]} {
		if _, err := artifacts(bad); err == nil {
			t.Errorf("%q was signed", bad)
		}
	}
}

func TestRun_NeverOverwritesAKey(t *testing.T) {
	key := filepath.Join(t.TempDir(), "update.key")
	if err := os.WriteFile(key, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-key", key, "-new"}, &bytes.Buffer{}); !errors.Is(err, fs.ErrExist) {
		t.Errorf("err = %v, want ErrExist", err)
	}
	if got, _ := os.ReadFile(key); string(got) != "old" {
		t.Error("the old key is gone")
	}
}

func TestRun_RefusesAVersionNobodyWroteAbout(t *testing.T) {
	key := filepath.Join(t.TempDir(), "update.key")
	if err := run([]string{"-key", key, "-new"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	args := []string{"-key", key, "-version", "999.0.0", "-url", "https://example.org", "arm64=Kandoo-Apple.zip,7," + strings.Repeat("0", 64)}
	if err := run(args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "changes.json") {
		t.Errorf("err = %v, want one that names the file to write in", err)
	}
}

// newest is a version that can be released.
func newest(t *testing.T) string {
	t.Helper()
	all, err := changes.All()
	if err != nil {
		t.Fatal(err)
	}
	return all[0].Version
}
