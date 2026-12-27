package core_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/secrets"
)

func TestBackup_BringsEverythingBackOnAnotherComputer(t *testing.T) {
	t.Parallel()
	x := newTwo(t)
	m, err := x.ali.Send(t.Context(), core.NewMessage{ChannelID: x.ch, FromRole: x.aliRole.ID, Kind: core.Notice, Title: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(x.ali.Dir(), "tailscale", "tailscaled.state")
	if err := os.MkdirAll(filepath.Dir(node), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(node, []byte("node key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := x.ali.Secrets().Set(core.SecretTailscale, "token"); err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	if err := x.ali.Backup(t.Context(), &file, "short"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("short password: want ErrInvalid, got %v", err)
	}
	file.Reset()
	if err := x.ali.Backup(t.Context(), &file, "a long password"); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file.Bytes(), []byte("token")) || bytes.Contains(file.Bytes(), []byte("node key")) {
		t.Error("want nothing readable in the file")
	}

	dir, keys := filepath.Join(t.TempDir(), "Kandoo"), &secrets.Memory{}
	if err := core.Restore(dir, keys, bytes.NewReader(file.Bytes()), "another password"); !errors.Is(err, core.ErrPassword) {
		t.Fatalf("wrong password: want ErrPassword, got %v", err)
	}
	if err := core.Restore(dir, keys, bytes.NewReader(file.Bytes()[:file.Len()-10]), "a long password"); err == nil {
		t.Fatal("cut file: want an error, got nil")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("want no folder after a failed restore, got %v", err)
	}
	if err := core.Restore(dir, keys, &file, "a long password"); err != nil {
		t.Fatal(err)
	}
	c := openWith(t, dir, keys)
	if c.Identity().ID() != x.ali.Identity().ID() || c.DeviceID() != x.ali.DeviceID() {
		t.Error("want the same person and device")
	}
	if got := get(t, c, m.ID); got.Title != "hi" {
		t.Errorf("want the message back, got %+v", got)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "tailscale", "tailscaled.state")); err != nil || string(b) != "node key" {
		t.Errorf("want the address of the device back, got %q, %v", b, err)
	}
	if v, err := keys.Get(core.SecretTailscale); err != nil || v != "token" {
		t.Errorf("want the token back, got %q, %v", v, err)
	}

	if err := c.Erase(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("want the folder gone, got %v", err)
	}
	if _, err := keys.Get("identity"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("want the keys gone, got %v", err)
	}
}
