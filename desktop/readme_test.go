package desktop

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core/agent"
)

// Every new feature gets a subject in the guide. That makes this test fail
// until somebody looked at what the README says about it, in both languages.
func TestReadme_CoversEverySubjectOfTheGuide(t *testing.T) {
	t.Parallel()
	var want []string
	for _, m := range regexp.MustCompile(`(?m)^### (\w+) \|`).FindAllStringSubmatch(agent.Guide("en"), -1) {
		want = append(want, m[1])
	}
	if len(want) == 0 {
		t.Fatal("no subjects found in the guide")
	}
	for _, name := range []string{"README.md", "README.fa.md"} {
		var got []string
		for _, m := range regexp.MustCompile(`<!-- guide: (.+) -->`).FindAllStringSubmatch(readme(t, name), -1) {
			got = append(got, strings.Fields(m[1])...)
		}
		for _, id := range want {
			if !slices.Contains(got, id) {
				t.Errorf("%s: nothing covers %q of the guide; check the text of the section it belongs to, then name it there", name, id)
			}
		}
		for _, id := range got {
			if !slices.Contains(want, id) {
				t.Errorf("%s: the guide has no subject %q any more", name, id)
			}
		}
	}
}

func TestReadme_PointsOnlyToFilesThatExist(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"README.md", "README.fa.md"} {
		links := regexp.MustCompile(`(?:\]\(|src="|srcset=")([^)"]+)`).FindAllStringSubmatch(readme(t, name), -1)
		if len(links) == 0 {
			t.Errorf("%s: no links found", name)
		}
		for _, m := range links {
			if strings.HasPrefix(m[1], "https://") {
				continue
			}
			if _, err := os.Stat(filepath.Join("..", m[1])); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestReadme_NamesTheMacOSTheAppNeeds(t *testing.T) {
	t.Parallel()
	plist, err := os.ReadFile("../packaging/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<key>LSMinimumSystemVersion</key><string>(\d+)`).FindSubmatch(plist)
	if m == nil {
		t.Fatal("Info.plist names no version of macOS")
	}
	for _, name := range []string{"README.md", "README.fa.md"} {
		if want := "macOS " + string(m[1]) + " "; !strings.Contains(readme(t, name), want) {
			t.Errorf("%s: want %q", name, want)
		}
	}
}

func readme(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
