package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// The files of tasks, and their way to another person. A card and a wish only
// name them. The end that has no copy asks for it, so a lost connection needs
// no repair, and a Kandoo that knows nothing of this is not sent anything.

const (
	maxJobFileMB = 100
	maxJobFiles  = 20
)

// theirFile is the name under which a file of a peer lies here, and the one it
// is asked for by. It is made of both ids, so that a peer cannot name a file
// that came from somewhere else.
func theirFile(peerID, id string) string {
	sum := sha256.Sum256([]byte(peerID + "/" + id))
	return hex.EncodeToString(sum[:])
}

func (c *Core) hasFile(id string) bool {
	if !validID(id) {
		return false
	}
	_, err := os.Stat(c.filePath(id))
	return err == nil
}

// look says of each file whether a copy is here.
func (c *Core) look(files []File) {
	for i, f := range files {
		files[i].Here = c.hasFile(f.ID)
	}
}

func (c *Core) lookAll(all []Job) {
	for _, j := range all {
		c.look(j.Files)
		for _, f := range j.Ask.Pictures() {
			f.Here = c.hasFile(f.ID)
		}
		for _, w := range j.Wishes {
			if w.Files != nil {
				c.look(*w.Files)
			}
		}
	}
}

// sound says whether what a peer writes about a file can be one.
func (f File) sound() bool {
	hash, err := hex.DecodeString(f.SHA256)
	return err == nil && len(hash) == sha256.Size && validID(f.ID) && f.Size >= 0 && f.Size <= maxJobFileMB<<20 &&
		f.Name != "" && len(f.Name) <= 255 && f.Name == filepath.Base(f.Name) && f.Name != "." && f.Name != ".." && !strings.ContainsFunc(f.Name, unicode.IsControl)
}

func (w wireFile) file() File { return File{ID: w.ID, Name: w.Name, Size: w.Size, SHA256: w.SHA256} }

func wireFiles(files []File) []wireFile {
	var out []wireFile
	for _, f := range files {
		out = append(out, f.wire())
	}
	return out
}

func (c *Core) takeJobFiles(paths []string) ([]File, error) {
	if len(paths) > maxJobFiles {
		return nil, fmt.Errorf("a task can have %d attachments: %w", maxJobFiles, ErrInvalid)
	}
	out := []File{}
	for _, p := range paths {
		f, err := c.takeOwnFile(p, maxJobFileMB)
		if err != nil {
			c.removeFiles(out)
			return nil, fmt.Errorf("attach %s: %w", filepath.Base(p), err)
		}
		out = append(out, f)
	}
	return out, nil
}

// pickFiles turns what an edit names, ids of attachments that stay and paths of
// new ones, into files. fresh are the copies that were made for it.
func (c *Core) pickFiles(j Job, named []string) (files, fresh []File, err error) {
	if len(named) > maxJobFiles {
		return nil, nil, fmt.Errorf("a task can have %d attachments: %w", maxJobFiles, ErrInvalid)
	}
	have := slices.Clone(j.Files)
	for _, w := range j.Wishes {
		if w.Here && w.Files != nil {
			have = append(have, *w.Files...)
		}
	}
	files = []File{}
	var paths []string
	for _, x := range named {
		if i := slices.IndexFunc(have, func(f File) bool { return f.ID == x }); i >= 0 {
			files = append(files, have[i])
		} else if filepath.IsAbs(x) {
			paths = append(paths, x)
		} else {
			return nil, nil, fmt.Errorf("attachment: %w", ErrNotFound)
		}
	}
	fresh, err = c.takeJobFiles(paths)
	return append(files, fresh...), fresh, err
}

// asTheyKnow gives the files of a card their names at the peer who has it back.
// What was added here keeps its own.
func asTheyKnow(ctx context.Context, q querier, j Job, files []File) ([]File, error) {
	cards, err := list(ctx, q, scanString, `SELECT f.data FROM far_job f JOIN share s ON s.id = f.share_id WHERE f.id = ? AND s.peer_id = ?`, j.ID, j.PeerID)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(files)
	for _, data := range cards {
		var x wireJob
		if err := fromJSON(data, &x); err != nil {
			return nil, err
		}
		for _, f := range x.Files {
			if i := slices.IndexFunc(files, func(o File) bool { return o.ID == theirFile(j.PeerID, f.ID) }); i >= 0 {
				out[i].ID = f.ID
			}
		}
	}
	return out, nil
}

// asWeKnow is the way back: the files that a wish of a peer names, for a job
// that has some already.
func asWeKnow(peerID string, had, files []File) ([]File, error) {
	if len(files) > maxJobFiles {
		return nil, fmt.Errorf("too many attachments: %w", ErrInvalid)
	}
	out := []File{}
	for _, f := range files {
		if i := slices.IndexFunc(had, func(o File) bool { return o.ID == f.ID }); i >= 0 {
			f = had[i]
		} else if !f.sound() {
			return nil, fmt.Errorf("attachment: %w", ErrInvalid)
		} else {
			f.ID = theirFile(peerID, f.ID)
		}
		out = append(out, f)
	}
	return out, nil
}

// keepOwn gives the files of a wish that was carried out the names they have on
// the card from now on. Without it they would come back over the network.
func (c *Core) keepOwn(ctx context.Context, tx *sql.Tx, id, shareID string) error {
	all, err := c.wishes(ctx, tx, `WHERE id = ? AND share_id = ? AND here`, id, shareID)
	if err != nil {
		return err
	}
	for _, w := range all {
		if w.Files == nil {
			continue
		}
		var peerID string
		if err := tx.QueryRowContext(ctx, `SELECT peer_id FROM share WHERE id = ?`, shareID).Scan(&peerID); err != nil {
			return err
		}
		for _, f := range *w.Files {
			if c.hasFile(f.ID) {
				_ = os.Link(c.filePath(f.ID), c.filePath(theirFile(peerID, theirFile(c.Identity().ID(), f.ID)))) // it is there already, or comes back
			}
		}
	}
	return nil
}

// WantedFiles are the files that a device of a peer has and this one lacks.
//
// shortcut: it fetches all of them, also large ones that nobody opens, and one
// that was cut off from the start. Ask on a click if that is ever felt.
func (c *Core) WantedFiles(ctx context.Context, deviceID string) ([]File, error) {
	var all []File
	far, err := c.farCards(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	for _, x := range far {
		if x.State != JobDone && x.State != JobDropped {
			for _, f := range x.Files {
				f.ID = theirFile(x.peer, f.ID)
				all = append(all, f.file())
			}
		}
	}
	own, err := jobs(ctx, c.db, `WHERE j.device_id = '' AND j.files <> '[]' AND j.state NOT IN (?, ?) AND j.from_peer IN (SELECT peer_id FROM share WHERE NOT ended AND device_id = ?)`, JobDone, JobDropped, deviceID)
	if err != nil {
		return nil, err
	}
	for _, j := range own {
		all = append(all, j.Files...)
	}
	open, err := c.wishes(ctx, c.db, `WHERE NOT here AND status = ? AND share_id IN (SELECT id FROM share WHERE NOT ended AND device_id = ?)`, WishWaits, deviceID)
	if err != nil {
		return nil, err
	}
	for _, w := range open {
		if w.Files != nil {
			all = append(all, *w.Files...)
		}
	}
	return slices.DeleteFunc(all, func(f File) bool { return !f.sound() || c.hasFile(f.ID) }), nil
}

// KeepWanted stores a file that came from a device of a peer.
func (c *Core) KeepWanted(ctx context.Context, deviceID, id string, src io.Reader) error {
	all, err := c.WantedFiles(ctx, deviceID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(f File) bool { return f.ID == id })
	if i < 0 {
		return fmt.Errorf("nobody wants this file: %w", ErrNotFound)
	}
	if _, err := c.keepFile(all[i], src, maxJobFileMB); err != nil {
		return err
	}
	c.changed()
	return nil
}

type farCard struct {
	wireJob
	peer string
}

// farCards are the cards with files that a device of a peer shows.
func (c *Core) farCards(ctx context.Context, deviceID string) ([]farCard, error) {
	return list(ctx, c.db, func(scan func(...any) error) (farCard, error) {
		var x farCard
		var data string
		if err := scan(&data, &x.peer); err != nil {
			return x, err
		}
		return x, fromJSON(data, &x.wireJob)
	}, `SELECT f.data, s.peer_id FROM far_job f JOIN share s ON s.id = f.share_id WHERE NOT s.ended AND s.device_id = ? AND f.data ->> 'files' IS NOT NULL`, deviceID)
}

// FileFor finds the first of the named files that a device of a peer may have
// and that is here. The name is "" when there is none.
func (c *Core) FileFor(ctx context.Context, deviceID string, names []string) (name, path string, err error) {
	may := map[string]string{} // where each lies here, by the name the peer gives it
	// The files of a card of their own, which this user had attached to it.
	far, err := c.farCards(ctx, deviceID)
	if err != nil {
		return "", "", err
	}
	for _, x := range far {
		for _, f := range x.Files {
			may[f.ID] = theirFile(x.peer, f.ID)
		}
	}
	me := c.Identity().ID()
	open, err := c.wishes(ctx, c.db, `WHERE here AND status <> ? AND share_id IN (SELECT id FROM share WHERE NOT ended AND device_id = ?)`, WishRefused, deviceID)
	if err != nil {
		return "", "", err
	}
	for _, w := range open {
		if w.Files != nil {
			for _, f := range *w.Files {
				may[theirFile(me, f.ID)] = f.ID
			}
		}
	}
	boards, err := c.Boards(ctx, deviceID)
	if err != nil {
		return "", "", err
	}
	for _, b := range boards {
		for _, data := range b.Jobs {
			var x wireJob
			if err := fromJSON(string(data), &x); err != nil {
				return "", "", err
			}
			for _, f := range x.Files {
				at := f.ID
				if x.Owner != "" { // the card goes through this Kandoo, and so do its files
					at = theirFile(x.Owner, f.ID)
				}
				may[theirFile(me, f.ID)] = at
			}
		}
	}
	for _, name := range names {
		if at := may[name]; c.hasFile(at) {
			return name, c.filePath(at), nil
		}
	}
	return "", "", nil
}
