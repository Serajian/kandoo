// Package speech keeps the models that turn speech into text. They are large and
// each knows a few languages, so the user installs the ones they speak.
package speech

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/Serajian/kandoo/core"
)

// ErrDownload means that a model did not come through whole.
var ErrDownload = errors.New("the model did not come through")

// Pack is one model, as the interface shows it.
type Pack struct {
	ID    string
	Langs []string // as the engine calls them
	Size  int64    // bytes it takes, or that are still to fetch
	Weak  bool     // it gets one word in five wrong, or more
	Here  bool     // ready for use
	Busy  bool     // it is being fetched, or waits for its turn
	Got   int64    // bytes, while busy
	Error string   // why the last try failed
	Broke bool     // the line was the reason
}

// Store is the folder with the models. It lies next to the data and not in it,
// because a restored backup replaces the data folder.
type Store struct {
	Dir  string
	HTTP *http.Client
	URL  string // where the models are, "" for the usual place

	turn sync.Mutex // one download at a time
	mu   sync.Mutex
	work map[string]*work // by pack, what is going on or went wrong
}

type work struct {
	cancel context.CancelFunc
	busy   bool
	size   int64
	got    int64
	err    error
}

type file struct {
	name string
	size int64
	sum  string // sha256
}

func (p pack) file() file { return file{p.id + ".tzf.gz", p.size, p.sum} }

func (s *Store) path(f file) string { return filepath.Join(s.Dir, f.name) }

// has trusts the size, because a file gets its name only after it was checked.
func (s *Store) has(f file) bool {
	info, err := os.Stat(s.path(f))
	return err == nil && info.Size() == f.size
}

// missing are the files that p still needs.
func (s *Store) missing(p pack) (files []file, size int64) {
	for _, f := range []file{voices, p.file()} {
		if !s.has(f) {
			files, size = append(files, f), size+f.size
		}
	}
	return files, size
}

// Packs are all models there are.
func (s *Store) Packs() []Pack {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make([]Pack, 0, len(packs))
	for _, p := range packs {
		v := Pack{ID: p.id, Langs: p.langs, Weak: p.weak}
		if _, v.Size = s.missing(p); v.Size == 0 {
			v.Here, v.Size = true, p.size
		}
		if w := s.work[p.id]; w != nil && w.busy {
			v.Here, v.Busy, v.Size, v.Got = false, true, w.size, w.got
		} else if w != nil {
			v.Error, v.Broke = w.err.Error(), errors.Is(w.err, ErrDownload)
		}
		all = append(all, v)
	}
	return all
}

func find(id string) (pack, error) {
	for _, p := range packs {
		if p.id == id {
			return p, nil
		}
	}
	return pack{}, fmt.Errorf("speech model %q: %w", id, core.ErrNotFound)
}

// Install starts to fetch a model and calls done at the end, with an error of
// ctx when Remove was faster.
func (s *Store) Install(ctx context.Context, id string, done func(error)) error {
	p, err := find(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.work[id]; old != nil && old.busy {
		return fmt.Errorf("speech model %q is on its way: %w", id, core.ErrConflict)
	}
	if s.work == nil {
		s.work = map[string]*work{}
	}
	ctx, cancel := context.WithCancel(ctx)
	w := &work{cancel: cancel, busy: true}
	_, w.size = s.missing(p)
	s.work[id] = w
	go func() {
		defer cancel()
		done(s.finish(ctx, p, w))
	}()
	return nil
}

func (s *Store) finish(ctx context.Context, p pack, w *work) error {
	err := s.fetch(ctx, p, w)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	w.busy, w.err = false, err
	if s.work[p.id] == w && (err == nil || ctx.Err() != nil) {
		delete(s.work, p.id)
	}
	return err
}

func (s *Store) fetch(ctx context.Context, p pack, w *work) error {
	s.turn.Lock()
	defer s.turn.Unlock()
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	files, size := s.missing(p) // another model may have brought one of them
	s.mu.Lock()
	w.size = size
	s.mu.Unlock()
	for _, f := range files {
		if err := s.get(ctx, f, w); err != nil {
			return err
		}
	}
	return nil
}

// get fetches one file and gives it its name when it is the one it should be.
// shortcut: another try starts from the first byte, keep the part when lines are too bad for that.
func (s *Store) get(ctx context.Context, f file, w *work) error {
	part, err := os.OpenFile(filepath.Join(s.Dir, "part"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	hash := sha256.New()
	err = errors.Join(s.download(ctx, f, io.MultiWriter(part, hash, counter{s, w})), part.Close())
	if err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != f.sum {
		return fmt.Errorf("%w: %s is another file", ErrDownload, f.name)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(part.Name(), s.path(f))
}

func (s *Store) download(ctx context.Context, f file, to io.Writer) error {
	from := s.URL
	if from == "" {
		from = models
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from+"/"+f.name, nil)
	if err != nil {
		return err
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		if u, ok := errors.AsType[*url.Error](err); ok {
			err = u.Err // the address holds a key
		}
		return fmt.Errorf("%w: %w", ErrDownload, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s", ErrDownload, resp.Status)
	}
	_, err = io.Copy(to, io.LimitReader(resp.Body, f.size+1))
	if _, disk := errors.AsType[*fs.PathError](err); err != nil && !disk {
		return fmt.Errorf("%w: %w", ErrDownload, err)
	}
	return err
}

type counter struct {
	s *Store
	w *work
}

func (c counter) Write(p []byte) (int, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.w.got += int64(len(p))
	return len(p), nil
}

// Remove takes a model away, or stops fetching it.
func (s *Store) Remove(id string) error {
	p, err := find(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.work[id]; w != nil {
		w.cancel()
		delete(s.work, id)
	}
	if err := os.Remove(s.path(p.file())); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Clear takes everything away.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.work {
		w.cancel()
	}
	clear(s.work)
	return os.RemoveAll(s.Dir)
}
