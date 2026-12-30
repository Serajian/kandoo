package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/secrets"
)

const (
	pngHead = "\x89PNG\x0D\x0A\x1A\x0A"
	drawing = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`
)

func TestHoldJob_KeepsThePicturesOfAQuestionUntilItIsAnswered(t *testing.T) {
	t.Parallel()
	dir, keys := t.TempDir(), &secrets.Memory{}
	c := openWith(t, dir, keys)
	r := addRole(t, c, "api")
	j := done(t)(c.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "Login"}))
	j = done(t)(c.HoldJob(t.Context(), j.ID, r.ID, core.Hold{Text: "Which one?", ForUser: true,
		Options:  []core.Option{{Label: "One", Picture: &core.File{ID: "made up"}}, {Label: "Two"}},
		Pictures: []core.Picture{{Name: "now.png", Data: []byte(pngHead)}, {Name: "/tmp/two.svg", Data: []byte(drawing), Option: 2}}}))
	q := j.Ask.Questions[0]
	if len(q.Pictures) != 1 || q.Options[0].Picture != nil || q.Options[1].Picture == nil {
		t.Fatalf("want a picture for the question and one for the second answer, got %+v", q)
	}
	files := map[string]string{q.Pictures[0].ID: pngHead, q.Options[1].Picture.ID: drawing}
	if name := q.Options[1].Picture.Name; name != "two.svg" {
		t.Errorf("want the name without its folder, got %q", name)
	}
	again := func() {
		t.Helper()
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
		c = openWith(t, dir, keys) // it tidies up when it starts
	}
	again()
	for id, want := range files {
		if b, err := os.ReadFile(c.FilePath(id)); err != nil || string(b) != want {
			t.Errorf("while it is asked: want %q, got %q, %v", want, b, err)
		}
	}
	done(t)(c.AnswerJob(t.Context(), j.ID, j.Ask.ID, core.AskAnswer{Texts: []string{"Two"}}))
	again()
	for id := range files {
		if _, err := os.Stat(c.FilePath(id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("after the answer: want the copy gone, got %v", err)
		}
	}
}

func TestHoldJob_RefusesWhatIsNoPictureAndLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	good := core.Picture{Name: "a.png", Data: []byte(pngHead)}
	for name, h := range map[string]core.Hold{
		"a page":                  {ForUser: true, Pictures: []core.Picture{good, {Name: "a.png", Data: []byte("<html><svg/></html>")}}},
		"a drawing without xmlns": {ForUser: true, Pictures: []core.Picture{good, {Name: "a.svg", Data: []byte("<svg/>")}}},
		"a drawing that grows":    {ForUser: true, Pictures: []core.Picture{good, {Name: "a.svg", Data: []byte(`<!DOCTYPE svg [<!ENTITY a "aa">]>` + `<svg xmlns="http://www.w3.org/2000/svg"/>`)}}},
		"nothing":                 {ForUser: true, Pictures: []core.Picture{good, {Name: "a.png"}}},
		"no such answer":          {ForUser: true, Pictures: []core.Picture{good, {Name: "a.png", Data: []byte(pngHead), Option: 1}}},
		"an answer below zero":    {ForUser: true, Pictures: []core.Picture{good, {Name: "a.png", Data: []byte(pngHead), Option: -1}}},
		"too large":               {ForUser: true, Pictures: []core.Picture{good, {Name: "a.png", Data: append([]byte(pngHead), make([]byte, core.MaxPictureMB<<20)...)}}},
		"too many":                {ForUser: true, Pictures: []core.Picture{good, good, good, good, good, good, good, good, good}},
		"no question":             {Pictures: []core.Picture{good}},
	} {
		dir := t.TempDir()
		c := openWith(t, dir, &secrets.Memory{})
		r := addRole(t, c, "api")
		j := done(t)(c.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "Login"}))
		h.Text = "Like this?"
		if _, err := c.HoldJob(t.Context(), j.ID, r.ID, h); !errors.Is(err, core.ErrInvalid) && !errors.Is(err, core.ErrTooBig) {
			t.Errorf("%s: want it refused, got %v", name, err)
		}
		left, err := filepath.Glob(filepath.Join(dir, "files", "*"))
		if err != nil || len(left) != 0 {
			t.Errorf("%s: want no copy left, got %v, %v", name, left, err)
		}
	}
}
