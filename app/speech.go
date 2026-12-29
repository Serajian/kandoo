package app

import (
	"context"
	"errors"
)

// installSpeech starts to fetch a model and does not wait for it: that takes
// minutes, and the user is told at the end wherever they are then. Name is what
// the interface calls the languages of the model.
func (h *Host) installSpeech(_ context.Context, in struct{ ID, Name string }) (any, error) {
	return nil, h.cfg.Speech.Install(h.life, in.ID, func(err error) {
		h.cfg.Changed()
		if errors.Is(err, context.Canceled) {
			return // the user stopped it, or the program ends
		}
		if err != nil {
			h.cfg.Log.WarnContext(h.life, "fetch a speech model", "model", in.ID, "error", err)
		}
		s, stateErr := h.State(h.life)
		if stateErr != nil {
			return
		}
		n := names{fa: s.Lang == "fa"}
		note := Note{ID: "speech", Page: "speech", Title: n.say("%s نصب شد", "%s is installed", in.Name),
			Body: n.say("حالا می‌توانی با صدا بنویسی", "Now you can write by voice")}
		if err != nil {
			note.Title = n.say("%s نصب نشد", "%s was not installed", in.Name)
			note.Body = n.say("برای دوباره امتحان کردن کلیک کن", "Click to try again")
		}
		h.cfg.Shell.Notify(note)
	})
}

func (h *Host) removeSpeech(_ context.Context, in struct{ ID string }) (any, error) {
	defer h.cfg.Changed()
	return nil, h.cfg.Speech.Remove(in.ID)
}
