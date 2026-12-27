package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_SignsTheZipWithTheKeyItMade(t *testing.T) {
	dir := t.TempDir()
	key, zip := filepath.Join(dir, "k", "update.key"), filepath.Join(dir, "Kandoo.zip")
	if err := os.WriteFile(zip, []byte("the app"), 0o600); err != nil {
		t.Fatal(err)
	}
	var public, out bytes.Buffer
	if err := run([]string{"-key", key, "-new"}, &public); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-key", key, "-version", "1.2.0", "-url", "https://example.org/Kandoo.zip", zip}, &out); err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	pub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(public.String()))
	sig, _ := base64.StdEncoding.DecodeString(m.Artifacts[0].Signature)
	digest := sha256.Sum256([]byte("the app"))
	if m.Version != "1.2.0" || m.Artifacts[0].Size != 7 || !ed25519.Verify(pub, digest[:], sig) {
		t.Errorf("manifest does not fit the zip: %s", out.String())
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
