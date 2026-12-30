package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// files plays the network for the files of tasks, and says how many went.
func (x shared) files(from, to *core.Core) (n int) {
	x.t.Helper()
	want, err := to.WantedFiles(x.t.Context(), from.DeviceID())
	if err != nil {
		x.t.Fatal(err)
	}
	for _, f := range want {
		name, path, err := from.FileFor(x.t.Context(), to.DeviceID(), []string{f.ID})
		if err != nil {
			x.t.Fatal(err)
		}
		if name == "" {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			x.t.Fatal(err)
		}
		if err := to.KeepWanted(x.t.Context(), from.DeviceID(), name, strings.NewReader(string(b))); err != nil {
			x.t.Fatal(err)
		}
		n++
	}
	return n
}

func newFile(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// wantFiles compares names and contents, "" for one that is not here.
func wantFiles(t *testing.T, c *core.Core, files []core.File, want ...string) {
	t.Helper()
	got := []string{}
	for _, f := range files {
		text := ""
		if f.Here {
			b, err := os.ReadFile(c.FilePath(f.ID))
			if err != nil {
				t.Fatal(err)
			}
			text = string(b)
		}
		got = append(got, f.Name+"="+text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("want the files %q, got %q", want, got)
	}
}

func ids(files []core.File) *[]string {
	out := []string{}
	for _, f := range files {
		out = append(out, f.ID)
	}
	return &out
}

func TestEditJob_KeepsAddsAndTakesAwayFiles(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	j := done(t)(p.c.AddJob(t.Context(), core.NewJob{RoleID: p.api.ID, Title: "a", Files: []string{newFile(t, "a.txt", "A"), newFile(t, "b.txt", "B")}}))
	j = done(t)(p.c.EditJob(t.Context(), j.ID, "", core.JobEdit{Files: &[]string{j.Files[1].ID, newFile(t, "c.txt", "C")}}))
	wantFiles(t, p.c, j.Files, "b.txt=B", "c.txt=C")
	if last := j.Log[len(j.Log)-1]; last.Kind != "edit" {
		t.Errorf("want the change in the history, got %+v", last)
	}
	for name, tc := range map[string]struct {
		who, file string
		want      error
	}{
		"an agent":         {p.api.ID, newFile(t, "d.txt", "D"), core.ErrNotAllowed},
		"an unknown id":    {"", "ab", core.ErrNotFound},
		"a file not there": {"", "/none", os.ErrNotExist},
	} {
		if _, err := p.c.EditJob(t.Context(), j.ID, tc.who, core.JobEdit{Files: &[]string{tc.file}}); !errors.Is(err, tc.want) {
			t.Errorf("%s: want %v, got %v", name, tc.want, err)
		}
	}
	wantFiles(t, p.c, done(t)(p.c.Job(t.Context(), j.ID)).Files, "b.txt=B", "c.txt=C")
}

func TestBoard_BringsTheFilesOfATaskToTheColleague(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: x.aliRole.ID, Title: "a", Files: []string{newFile(t, "a.txt", "A")}}))
	x.sync()
	wantFiles(t, x.sara, done(t)(x.sara.Job(t.Context(), j.ID)).Files, "a.txt=")
	x.files(x.ali, x.sara)
	far := done(t)(x.sara.Job(t.Context(), j.ID))
	wantFiles(t, x.sara, far.Files, "a.txt=A")
	if far.Files[0].ID == j.Files[0].ID {
		t.Error("want the copy under a name that the colleague did not choose")
	}
	if n := x.files(x.ali, x.sara); n != 0 {
		t.Errorf("want nothing sent twice, got %d", n)
	}
	if err := x.sara.Close(); err != nil {
		t.Fatal(err)
	}
	again := open(t, x.sara.Dir())
	wantFiles(t, again, done(t)(again.Job(t.Context(), j.ID)).Files, "a.txt=A")
}

func TestAskJob_BringsItsFilesAndHasThemAtBothEndsAfterwards(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	id := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a", Files: []string{newFile(t, "a.txt", "A")}})).ID
	wantFiles(t, x.ali, done(t)(x.ali.Job(t.Context(), id)).Files, "a.txt=A")
	x.sync()
	// The card is at home there now, and ali still has the file to give.
	x.files(x.ali, x.sara)
	wantFiles(t, x.sara, done(t)(x.sara.Job(t.Context(), id)).Files, "a.txt=A")
	if n := x.files(x.sara, x.ali); n != 0 {
		t.Errorf("want the own file not sent back, got %d", n)
	}
	wantFiles(t, x.ali, done(t)(x.ali.Job(t.Context(), id)).Files, "a.txt=A")
}

func TestReceiveBoard_KeepsTheFilesOfATaskWhoseCardComesBeforeTheYes(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	id := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a", Files: []string{newFile(t, "a.txt", "A")}})).ID
	x.tell(x.ali, x.sara)
	x.board(x.sara, x.ali)
	wantFiles(t, x.ali, done(t)(x.ali.Job(t.Context(), id)).Files, "a.txt=A")
	x.files(x.ali, x.sara)
	wantFiles(t, x.sara, done(t)(x.sara.Job(t.Context(), id)).Files, "a.txt=A")
}

func TestEditJob_BringsAColleagueTheFilesBeforeTheySayYes(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	_, r := x.channel()
	id := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a", Files: []string{newFile(t, "a.txt", "A"), newFile(t, "b.txt", "B")}})).ID
	x.sync()
	x.files(x.ali, x.sara)
	far := done(t)(x.ali.Job(t.Context(), id))
	far = done(t)(x.ali.EditJob(t.Context(), id, "", core.JobEdit{Files: &[]string{far.Files[1].ID, newFile(t, "c.txt", "C")}}))
	wantFiles(t, x.ali, *far.Wishes[0].Files, "b.txt=B", "c.txt=C")
	// A second edit starts from what is on its way.
	done(t)(x.ali.EditJob(t.Context(), id, "", core.JobEdit{Files: ids(*far.Wishes[0].Files)}))
	x.sync()
	x.files(x.ali, x.sara)
	at := done(t)(x.sara.Job(t.Context(), id))
	wantFiles(t, x.sara, at.Files, "a.txt=A", "b.txt=B")
	if len(at.Wishes) != 1 {
		t.Fatalf("want one edit, got %+v", at.Wishes)
	}
	wantFiles(t, x.sara, *at.Wishes[0].Files, "b.txt=B", "c.txt=C")
	if err := x.sara.AnswerWish(t.Context(), at.Wishes[0].ID, true, ""); err != nil {
		t.Fatal(err)
	}
	x.sync()
	wantFiles(t, x.sara, done(t)(x.sara.Job(t.Context(), id)).Files, "b.txt=B", "c.txt=C")
	wantFiles(t, x.ali, done(t)(x.ali.Job(t.Context(), id)).Files, "b.txt=B", "c.txt=C")
}

func TestFileFor_GivesOnlyWhatTheColleagueSees(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	j := done(t)(x.ali.AddJob(t.Context(), core.NewJob{RoleID: x.aliRole.ID, Title: "a", Files: []string{newFile(t, "a.txt", "A")}}))
	x.sync()
	want, err := x.sara.WantedFiles(t.Context(), x.ali.DeviceID())
	if err != nil || len(want) != 1 {
		t.Fatalf("want one file missing, got %v, %v", want, err)
	}
	given := func(device, name string) string {
		t.Helper()
		got, _, err := x.ali.FileFor(t.Context(), device, []string{name})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if given(x.sara.DeviceID(), want[0].ID) == "" {
		t.Error("want the file of a card that sara sees")
	}
	if given(x.sara.DeviceID(), j.Files[0].ID) != "" || given("somebody", want[0].ID) != "" {
		t.Error("want nothing under another name, and nothing for another device")
	}
	if err := x.ali.SetBoard(t.Context(), shareID, false); err != nil {
		t.Fatal(err)
	}
	if given(x.sara.DeviceID(), want[0].ID) != "" {
		t.Error("want nothing once the board is hidden")
	}
}

func TestReceiveBoard_LeavesOutAFileThatCannotBeOne(t *testing.T) {
	t.Parallel()
	x := newShared(t)
	r := x.saraRole()
	x.sync()
	j := done(t)(x.sara.AddJob(t.Context(), core.NewJob{RoleID: r.ID, Title: "a"}))
	x.sync()
	hash := strings.Repeat("ab", 32)
	bad := []map[string]any{
		{"id": "../../x", "name": "a", "size": 1, "sha256": hash}, {"id": "ab", "name": "../a", "size": 1, "sha256": hash},
		{"id": "ab", "name": "a", "size": 1 << 40, "sha256": hash}, {"id": "ab", "name": "a", "size": 1, "sha256": "ab"},
		{"id": "ab", "name": "good", "size": 1, "sha256": hash},
	}
	if err := x.tampered(j, map[string]any{"files": bad}); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, x.ali, done(t)(x.ali.Job(t.Context(), j.ID)).Files, "good=")
	want, err := x.ali.WantedFiles(t.Context(), x.sara.DeviceID())
	if err != nil || len(want) != 1 {
		t.Fatalf("want one file missing, got %v, %v", want, err)
	}
	if err := x.ali.KeepWanted(t.Context(), x.sara.DeviceID(), want[0].ID, strings.NewReader("x")); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("another content: want ErrInvalid, got %v", err)
	}
	if err := x.ali.KeepWanted(t.Context(), x.sara.DeviceID(), "ab", strings.NewReader("x")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a file nobody asked for: want ErrNotFound, got %v", err)
	}
}
