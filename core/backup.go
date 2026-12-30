package core

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
)

// Names of the secrets that others keep next to those of the core.
const (
	SecretTailscale = "tailscale"
	SecretPush      = "push" // signs the notifications for the phones of the user
)

func SecretGit(service string) string    { return "git/" + service }
func SecretGitRole(roleID string) string { return "git-role/" + roleID }

// GitServices are the hosts a repository can live on.
var GitServices = []string{"github", "gitlab", "hamgit"}

// secretNames lists every secret Kandoo may have; the keychain cannot be asked.
func (c *Core) secretNames(ctx context.Context) ([]string, error) {
	names := []string{identitySecret, SecretTailscale, SecretPush}
	for _, s := range GitServices {
		names = append(names, SecretGit(s))
	}
	for query, name := range map[string][]func(string) string{
		`SELECT id FROM role`:    {SecretGitRole},
		`SELECT id FROM store`:   {storeSecret},
		`SELECT id FROM channel`: {accessSecret, newAccessSecret},
	} {
		ids, err := list(ctx, c.db, scanString, query)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			for _, f := range name {
				names = append(names, f(id))
			}
		}
	}
	return names, nil
}

// tailscaleDir holds the keys of this device in the tailnet. With them a
// restored Kandoo keeps the address its peers know.
const tailscaleDir = "tailscale"

const (
	backupSecrets = "secrets.json"
	backupDB      = "kandoo.db"
)

// Backup writes everything but attachments into one file that only the
// password opens.
func (c *Core) Backup(ctx context.Context, w io.Writer, password string) error {
	if len([]rune(password)) < 8 {
		return fmt.Errorf("the password needs 8 characters: %w", ErrInvalid)
	}
	box, err := age.NewScryptRecipient(password)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(c.dir, "backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	copied := filepath.Join(tmp, backupDB)
	if _, err := c.db.ExecContext(ctx, `VACUUM INTO ?`, copied); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	names, err := c.secretNames(ctx)
	if err != nil {
		return err
	}
	kept := map[string]string{}
	for _, n := range names {
		v, err := c.secrets.Get(n)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read the keys: %w", err)
		}
		kept[n] = v
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	enc, err := age.Encrypt(w, box)
	if err != nil {
		return err
	}
	t := tar.NewWriter(enc)
	if err := t.WriteHeader(&tar.Header{Name: backupSecrets, Mode: 0o600, Size: int64(len(raw))}); err != nil {
		return err
	}
	if _, err := t.Write(raw); err != nil {
		return err
	}
	if err := addFile(t, backupDB, copied); err != nil {
		return err
	}
	err = filepath.WalkDir(filepath.Join(c.dir, tailscaleDir), func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(c.dir, path)
		if err != nil {
			return err
		}
		return addFile(t, filepath.ToSlash(rel), path)
	})
	return errors.Join(err, t.Close(), enc.Close())
}

func addFile(t *tar.Writer, name, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := t.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(b))}); err != nil {
		return err
	}
	_, err = t.Write(b)
	return err
}

// ErrPassword means that a backup does not open with this password.
var ErrPassword = errors.New("the password does not fit this backup")

// Restore puts a backup into an empty data folder. No Core may be open on it.
// Nothing is changed when the backup is damaged.
func Restore(dir string, secrets Secrets, r io.Reader, password string) error {
	box, err := age.NewScryptIdentity(password)
	if err != nil {
		return err
	}
	dec, err := age.Decrypt(r, box)
	if _, wrong := errors.AsType[*age.NoIdentityMatchError](err); wrong {
		return ErrPassword
	}
	if err != nil {
		return fmt.Errorf("this is no backup of Kandoo: %w", errors.Join(ErrInvalid, err))
	}
	fresh := strings.TrimSuffix(dir, "/") + ".restore"
	if err := os.RemoveAll(fresh); err != nil {
		return err
	}
	if err := os.MkdirAll(fresh, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	root, err := os.OpenRoot(fresh) // no name in the archive leads out of it
	if err != nil {
		return err
	}
	defer root.Close()
	kept := map[string]string{}
	t := tar.NewReader(dec)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read the backup: %w", err)
		}
		if h.Name == backupSecrets {
			if err := json.NewDecoder(t).Decode(&kept); err != nil {
				return fmt.Errorf("read the keys: %w", err)
			}
			continue
		}
		if err := root.MkdirAll(filepath.Dir(h.Name), 0o700); err != nil {
			return err
		}
		f, err := root.OpenFile(h.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, t)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	if _, err := io.Copy(io.Discard, dec); err != nil { // proves that nothing was cut off
		return fmt.Errorf("read the backup: %w", err)
	}
	if _, err := os.Stat(filepath.Join(fresh, backupDB)); err != nil || kept[identitySecret] == "" {
		return fmt.Errorf("the backup is incomplete: %w", ErrInvalid)
	}
	for name, v := range kept {
		if err := secrets.Set(name, v); err != nil {
			return fmt.Errorf("keep the keys: %w", err)
		}
	}
	// The old folder stays next to the new one, in case this was a mistake.
	if _, err := os.Stat(dir); err == nil {
		old := strings.TrimSuffix(dir, "/") + ".before-restore"
		if err := os.RemoveAll(old); err != nil {
			return err
		}
		if err := os.Rename(dir, old); err != nil {
			return err
		}
	}
	return os.Rename(fresh, dir)
}

// Erase deletes all messages, channels and keys of this Kandoo. The core is
// closed afterwards.
func (c *Core) Erase(ctx context.Context) error {
	names, err := c.secretNames(ctx)
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := c.forgetSecret(n); err != nil {
			return fmt.Errorf("delete the keys: %w", err)
		}
	}
	return errors.Join(c.Close(), os.RemoveAll(c.dir))
}
