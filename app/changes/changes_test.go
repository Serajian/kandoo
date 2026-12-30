package changes

import (
	"testing"
)

func TestNotes_AreOnlyThereForTheVersionAtTheTop(t *testing.T) {
	t.Parallel()
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	newest := all[0].Version
	notes, err := Notes(newest)
	if err != nil {
		t.Fatal(err)
	}
	if got := Since(notes, "0.0.1"); len(got) == 0 || got[0].Version != newest || len(got[0].Fa) != len(all[0].Fa) {
		t.Errorf("want the notes to come back as they were, got %+v", got)
	}
	if v := Of(newest); v == nil || v.En[0] != all[0].En[0] {
		t.Errorf("want what is new in %s, got %+v", newest, v)
	}
	if _, err := Notes("999.0.0"); err == nil {
		t.Error("a version nobody wrote about got notes")
	}
	if v := Of("0.0.0"); v != nil {
		t.Errorf("a build for trying things out has news: %+v", v)
	}
}

func TestSince_GivesEveryVersionThatWasSkipped(t *testing.T) {
	t.Parallel()
	const notes = `[{"Version":"1.0.17","Fa":["ج"],"En":["c"]},{"Version":"1.0.16","Fa":["ب"],"En":["b"]},{"Version":"1.0.15","Fa":["الف"],"En":["a"]}]`
	for running, want := range map[string]int{"1.0.17": 0, "1.0.16": 1, "1.0.15": 2, "1.0.3": 3} {
		if got := Since(notes, running); len(got) != want {
			t.Errorf("from %s: want %d versions, got %+v", running, want, got)
		}
	}
	for _, bad := range []string{"", "words", `{"Version":"1"}`, `[1]`} {
		if got := Since(bad, "1.0.15"); got != nil {
			t.Errorf("notes %q: want none, got %+v", bad, got)
		}
	}
}
