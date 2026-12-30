package desktop

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core/agent"
)

// The guide calls buttons and pages by name. When one gets another name, the
// guide has to follow.
func TestGuide_NamesOnlyWhatTheInterfaceShows(t *testing.T) {
	t.Parallel()
	pages, err := fs.Glob(files, "ui/*.js")
	if err != nil {
		t.Fatal(err)
	}
	phone, err := fs.Glob(files, "ui/phone/*.js")
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, p := range append(pages, phone...) {
		raw, err := files.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(raw)
	}
	ui := all.String()
	for lang, quoted := range map[string]*regexp.Regexp{"fa": regexp.MustCompile("«([^»]+)»"), "en": regexp.MustCompile("“([^”]+)”")} {
		names := quoted.FindAllStringSubmatch(agent.Guide(lang), -1)
		if len(names) == 0 {
			t.Errorf("%s: no names found", lang)
		}
		for _, m := range names {
			if !strings.Contains(ui, m[1]) {
				t.Errorf("%s: nothing in the interface is called %q", lang, m[1])
			}
		}
	}
}
