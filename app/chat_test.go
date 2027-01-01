package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestLook_TellsWhoWroteInAChatButNotToAUserWhoIsReadingIt(t *testing.T) {
	t.Parallel()
	in := func(unread int, reading string, held ...string) news {
		n := news{names: namesOf("en", nil, nil, []core.Peer{{ID: "x", Name: "Sara"}}), held: map[string]bool{}, reading: reading,
			chats: []core.ChatRoom{{PeerID: "x", Unread: unread, Last: &core.Chat{Body: "secret"}}}}
		for _, h := range held {
			n.held[h] = true
		}
		return n
	}
	var n notifier
	n.look(in(0, ""))
	for _, step := range []struct {
		name string
		in   news
		want string // the text of the one note
	}{
		{"while snoozed", in(1, "", core.SnoozeAll), ""},
		{"after the snooze", in(1, ""), "New message in your chat"},
		{"nothing new", in(1, ""), ""},
		{"one more", in(2, ""), "2 new messages in your chat"},
		{"in the open chat", in(3, "x"), ""},
	} {
		notes, _, _, _ := n.look(step.in)
		switch {
		case step.want == "" && len(notes) != 0:
			t.Errorf("%s: want silence, got %+v", step.name, notes)
		case step.want != "" && (len(notes) != 1 || notes[0].Title != "Sara" || notes[0].Body != step.want):
			t.Errorf("%s: want %q from Sara, got %+v", step.name, step.want, notes)
		}
	}
	if _, gone, _, _ := n.look(in(0, "x")); len(gone) != 1 || gone[0] != "chat:x" {
		t.Errorf("once read: want the note withdrawn, got %v", gone)
	}
}

func TestMediaType_GoesByTheContentAndKnowsNothingThatCanRun(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"\x89PNG\x0D\x0A\x1A\x0A":            "image/png",
		"\xFF\xD8\xFF\xE0":                   "image/jpeg",
		"\x00\x00\x00\x18ftypheic":           "image/heic",
		"\x00\x00\x00\x18ftypiso5":           "audio/mp4",
		"\x1A\x45\xDF\xA3 webm":              "audio/webm",
		"<svg onload=alert(1)></svg>":        "",
		"<!DOCTYPE html><script>1</script>x": "",
		"":                                   "",
	} {
		if got := mediaType([]byte(in)); got != want {
			t.Errorf("mediaType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookAtFile_DrawsOnlyWhatAnAgentOfTheUserShows(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	r, _, _ := d.twoRoles()
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)
	path := filepath.Join(t.TempDir(), "a.svg")
	if err := os.WriteFile(path, svg, 0o600); err != nil {
		t.Fatal(err)
	}
	j, err := d.app.core.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "Login", Files: []string{path}})
	if err != nil {
		t.Fatal(err)
	}
	if j, err = d.app.core.HoldJob(t.Context(), j.ID, r.ID, core.Hold{Text: "Like this?", ForUser: true, Pictures: []core.Picture{{Name: "a.svg", Data: svg}}}); err != nil {
		t.Fatal(err)
	}
	if m := must[Media](d, "file.look", obj{"Key": j.Ask.Questions[0].Pictures[0].ID}); m.Type != "image/svg+xml" || string(m.Data) != string(svg) {
		t.Errorf("want the drawing, got %q %q", m.Type, m.Data)
	}
	for _, key := range []string{j.Files[0].ID, path} { // an attachment can come from anybody
		if m, err := call[Media](d, "file.look", obj{"Key": key}); err == nil {
			t.Errorf("%s: want no drawing, got %q", key, m.Type)
		}
	}
}

func TestLook_TellsThatNobodyHearsTheUserUntilTheMicrophoneIsBack(t *testing.T) {
	t.Parallel()
	in := func(why string, more ...string) news {
		n := news{names: namesOf("en", nil, nil, []core.Peer{{ID: "x", Name: "Sara"}}), held: map[string]bool{}, settings: map[string]string{},
			call: &CallView{ID: "c", PeerID: "x", Mine: true, Unheard: why}}
		for _, m := range more {
			n.held[m], n.settings[m] = true, "0"
		}
		return n
	}
	ended := in("")
	ended.call = nil
	const hidden, none = "The microphone went away. Open Kandoo to connect it again.", "No microphone is connected. Connect one."
	var n notifier
	n.look(in(""))
	for _, step := range []struct {
		name string
		in   news
		want string // the text of the one note
		gone bool
	}{
		{"with notifications off", in(micHidden, "notify_mac"), "", false},
		{"while snoozed", in(micHidden, core.SnoozeAll), "", false},
		{"behind another window", in(micHidden), hidden, false},
		{"the same again", in(micHidden), "", false},
		{"no other microphone", in(micNone), none, true},
		{"back", in(""), "", true},
		{"still back", in(""), "", false},
		{"gone again", in(micHidden), hidden, false},
		{"the call is over", ended, "", true},
	} {
		notes, gone, _, _ := n.look(step.in)
		if step.gone != (len(gone) == 1 && gone[0] == "unheard:c") {
			t.Errorf("%s: withdrawn = %v, want the old note gone: %t", step.name, gone, step.gone)
		}
		switch {
		case step.want == "" && len(notes) != 0:
			t.Errorf("%s: want silence, got %+v", step.name, notes)
		case step.want != "" && (len(notes) != 1 || notes[0].Body != step.want || notes[0].Title != "Sara does not hear you" || notes[0].Page != "chat:x"):
			t.Errorf("%s: want %q about Sara, got %+v", step.name, step.want, notes)
		}
	}
}
