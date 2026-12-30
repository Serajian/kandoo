package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// File is an attachment. Kandoo keeps its own copy under the id.
type File struct {
	ID     string
	Name   string
	Size   int64
	SHA256 string
	Here   bool // the copy is on this computer
}

func (c *Core) filePath(id string) string { return filepath.Join(c.dir, "files", id) }

// FilePath is where the copy of an attachment lies.
func (c *Core) FilePath(id string) string { return c.filePath(id) }

// NamedFile gives an attachment a path that ends in its own name, for programs
// that go by the ending.
func (c *Core) NamedFile(f File) (string, error) {
	if !f.Here {
		return "", fmt.Errorf("%s is not on this computer: %w", f.Name, ErrNotFound)
	}
	dir := filepath.Join(c.dir, "named", f.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, filepath.Base(f.Name))
	if err := os.Link(c.filePath(f.ID), path); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	return path, nil
}

// HandoverFile writes the text of a handover that is too long for a message, and
// gives the path. It goes when the conversation is cleared or Kandoo starts again.
func (c *Core) HandoverFile(id, text string) (string, error) {
	dir := filepath.Join(c.dir, "named", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "chat.txt")
	return path, os.WriteFile(path, []byte(text), 0o600)
}

// PastedFile writes what the user pasted, and gives the path to attach it by. It
// goes when Kandoo starts again.
func (c *Core) PastedFile(name string, data []byte) (string, error) {
	if len(data) > maxJobFileMB<<20 {
		return "", ErrTooBig
	}
	if name = filepath.Base(name); name == "." || name == ".." || name == string(filepath.Separator) {
		return "", fmt.Errorf("a file without a name: %w", ErrInvalid)
	}
	dir := filepath.Join(c.dir, "named", newID())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	return path, os.WriteFile(path, data, 0o600)
}

// takeFiles copies attachments into the data folder. An agent can only attach
// what lies in its own role folder: Kandoo reads with the rights of the user
// and must not fetch for an agent what the agent may not read itself.
func (c *Core) takeFiles(ctx context.Context, ch Channel, roleID string, n NewMessage) ([]File, error) {
	var out []File
	for _, path := range n.Files {
		f, err := c.takeFile(ctx, ch, roleID, path, n.Manual)
		if err != nil {
			c.removeFiles(out)
			return nil, fmt.Errorf("attach %s: %w", filepath.Base(path), err)
		}
		out = append(out, f)
	}
	return out, nil
}

func (c *Core) takeFile(ctx context.Context, ch Channel, roleID, path string, manual bool) (File, error) {
	if manual {
		return c.takeOwnFile(path, ch.FileCapMB)
	}
	src, err := c.openInRole(ctx, roleID, path)
	if err != nil {
		return File{}, err
	}
	return c.takeOpen(src, path, ch.FileCapMB)
}

// takeOwnFile is for a file the user picked.
func (c *Core) takeOwnFile(path string, capMB int) (File, error) {
	src, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	return c.takeOpen(src, path, capMB)
}

func (c *Core) takeOpen(src *os.File, path string, capMB int) (File, error) {
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return File{}, err
	}
	if !info.Mode().IsRegular() {
		return File{}, fmt.Errorf("not a file: %w", ErrInvalid)
	}
	return c.keepFile(File{ID: newID(), Name: filepath.Base(path), Size: info.Size()}, src, capMB)
}

func (c *Core) openInRole(ctx context.Context, roleID, path string) (*os.File, error) {
	r, err := c.Role(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.Folder, path)
	}
	// The folder of a role is stored with its links resolved.
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		path = filepath.Join(dir, filepath.Base(path))
	}
	rel, err := filepath.Rel(r.Folder, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("an agent can only use files of its own folder: %w", ErrNotAllowed)
	}
	root, err := os.OpenRoot(r.Folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(rel)
}

// keepFile writes a copy, counting and hashing on the way. A known size or hash
// in f must match.
func (c *Core) keepFile(f File, src io.Reader, capMB int) (File, error) {
	limit := int64(capMB) << 20
	if f.Size > limit {
		return File{}, ErrTooBig
	}
	tmp, err := os.CreateTemp(filepath.Join(c.dir, "files"), "part-*")
	if err != nil {
		return File{}, err
	}
	defer os.Remove(tmp.Name()) // fails after the rename, as it should
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, sum), io.LimitReader(src, limit+1))
	if err := errors.Join(err, tmp.Close()); err != nil {
		return File{}, err
	}
	hash := hex.EncodeToString(sum.Sum(nil))
	switch {
	case n > limit:
		return File{}, ErrTooBig
	case n != f.Size:
		return File{}, fmt.Errorf("file is %d bytes, not %d: %w", n, f.Size, ErrInvalid)
	case f.SHA256 != "" && f.SHA256 != hash:
		return File{}, fmt.Errorf("file arrived damaged: %w", ErrInvalid)
	}
	f.SHA256, f.Here = hash, true
	return f, os.Rename(tmp.Name(), c.filePath(f.ID))
}

// tidyFiles drops copies nobody points at any more: a message was deleted, or
// Kandoo stopped in the middle of a file.
func (c *Core) tidyFiles(ctx context.Context) error {
	if _, err := c.db.ExecContext(ctx, `DELETE FROM attachment WHERE message_id <> '' AND message_id NOT IN (SELECT id FROM message)`); err != nil {
		return err
	}
	keep, err := list(ctx, c.db, scanString, `SELECT id FROM attachment WHERE here UNION SELECT file_id FROM chat WHERE file_here
		UNION SELECT f.value ->> 'ID' FROM job, json_each(job.files) f
		UNION SELECT a.value FROM job, json_tree(job.ask) a WHERE a.key = 'ID'
		UNION SELECT f.value ->> 'ID' FROM job_wish, json_each(job_wish.body, '$.Files') f`)
	if err != nil {
		return err
	}
	far, err := list(ctx, c.db, func(scan func(...any) error) (string, error) {
		var peerID, id string
		err := scan(&peerID, &id)
		return theirFile(peerID, id), err
	}, `SELECT s.peer_id, f.value ->> 'id' FROM far_job j JOIN share s ON s.id = j.share_id, json_each(j.data, '$.files') f`)
	if err != nil {
		return err
	}
	keep = append(keep, far...)
	if err := os.RemoveAll(filepath.Join(c.dir, "named")); err != nil {
		return err
	}
	dir := filepath.Join(c.dir, "files")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !slices.Contains(keep, e.Name()) {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
