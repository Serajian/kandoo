package app

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrDownload means that the line to the newer version broke off.
var ErrDownload = errors.New("the download broke off")

// Update is what is known about a newer version.
type Update struct {
	Version string // the newer version, "" for none
	Ready   bool   // it is on the disk and waits for a restart
	Error   string
	Code    string // of the error, when the interface has a sentence for it
}

// CheckUpdate looks for a newer version, and remembers what it found.
func (h *Host) CheckUpdate(ctx context.Context) (Update, error) {
	h.small.Lock()
	u := h.update
	h.small.Unlock()
	if u.Ready {
		return u, nil // only the restart is left
	}
	version, err := h.cfg.Shell.CheckUpdate(ctx)
	return h.setUpdate(func(u *Update) {
		if version != u.Version {
			*u = Update{Version: version}
		}
	}, err), err
}

// InstallUpdate fetches the newer version. It runs after a restart.
func (h *Host) InstallUpdate(ctx context.Context) error {
	h.setUpdate(func(*Update) {}, nil) // the error of the last try is over
	err := h.cfg.Shell.InstallUpdate(ctx)
	h.setUpdate(func(u *Update) { u.Ready = true }, err)
	return err
}

func (h *Host) setUpdate(apply func(*Update), err error) Update {
	h.small.Lock()
	h.update.Error, h.update.Code = "", ""
	if err != nil {
		h.update.Error, h.update.Code = fmt.Sprint(err), codeOf(err)
	} else {
		apply(&h.update)
	}
	u := h.update
	h.small.Unlock()
	h.cfg.Changed()
	return u
}

const updateEvery = time.Hour

// TellUpdated says that a newer version took over while no window was open.
func (h *Host) TellUpdated(lang string) {
	n := names{fa: lang == "fa"}
	h.cfg.Shell.Notify(Note{ID: "update", Page: "update", Title: n.say("کندو به‌روز شد", "Kandoo was updated"),
		Body: n.say("حالا نسخهٔ %s را داری", "You have version %s now", h.cfg.Version)})
}

// WatchUpdates looks for newer versions until ctx ends.
func (h *Host) WatchUpdates(ctx context.Context) {
	t := time.NewTimer(time.Minute) // the start has enough to do
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := h.lookForUpdate(ctx); err != nil {
			h.cfg.Log.InfoContext(ctx, "look for a newer version", "error", err)
		}
		t.Reset(updateEvery)
	}
}

// lookForUpdate tells the user about each version once, and fetches it when
// that is allowed.
func (h *Host) lookForUpdate(ctx context.Context) error {
	version, err := h.cfg.Shell.CheckUpdate(ctx)
	if err != nil || version == "" {
		return err
	}
	h.small.Lock()
	known := h.update.Version == version
	h.small.Unlock()
	h.setUpdate(func(u *Update) {
		if !known {
			*u = Update{Version: version}
		}
	}, nil)
	s, err := h.State(ctx)
	if err != nil {
		return err
	}
	if !known {
		n := names{fa: s.Lang == "fa"}
		h.cfg.Shell.Notify(Note{ID: "update", Page: "update", Title: n.say("نسخهٔ تازهٔ کندو آماده است", "A newer Kandoo is out"),
			Body: n.say("نسخهٔ %s، برای نصب کلیک کن", "Version %s, click to install it", version)})
	}
	if on(s.Settings, "auto_update") {
		return h.InstallUpdate(ctx)
	}
	return nil
}
