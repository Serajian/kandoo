package agent

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestGuide_HasTheSameEntriesAndButtonsInBothLanguages(t *testing.T) {
	t.Parallel()
	entry := regexp.MustCompile(`(?m)^### (\w+ \| [a-z ]+) \| .+$`)
	button := regexp.MustCompile(`(?m)^> (\S+) \| .+$`)
	var ids, buttons [2][]string
	for i, lang := range []string{"fa", "en"} {
		text := Guide(lang)
		for _, m := range entry.FindAllStringSubmatch(text, -1) {
			ids[i] = append(ids[i], m[1])
		}
		for _, m := range button.FindAllStringSubmatch(text, -1) {
			buttons[i] = append(buttons[i], m[1])
		}
		if n := strings.Count(text, "\n### "); n == 0 || n != len(ids[i]) {
			t.Errorf("%s: %d entries, but only %d with an id, pages and a question", lang, n, len(ids[i]))
		}
		if n := strings.Count(text, "\n> "); n != len(buttons[i]) {
			t.Errorf("%s: %d buttons, but only %d with an action and a label", lang, n, len(buttons[i]))
		}
	}
	if !slices.Equal(ids[0], ids[1]) {
		t.Errorf("entries differ:\nfa %q\nen %q", ids[0], ids[1])
	}
	if !slices.Equal(buttons[0], buttons[1]) {
		t.Errorf("buttons differ:\nfa %q\nen %q", buttons[0], buttons[1])
	}
}

func TestReadHelp_WantsText(t *testing.T) {
	t.Parallel()
	got, err := readHelp([]byte(`{"answer":"1. Press “New channel”","entry":"channel"}`))
	if want := (Help{Text: "1. Press “New channel”", Entry: "channel"}); err != nil || got != want {
		t.Errorf("want %+v, got %+v and %v", want, got, err)
	}
	for _, raw := range []string{"", "null", `{"answer":"","entry":"channel"}`} {
		if got, err := readHelp([]byte(raw)); err == nil {
			t.Errorf("%q: want an error, got %+v", raw, got)
		}
	}
}
