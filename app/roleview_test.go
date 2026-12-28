package app

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
)

// The role page sends back the role it was shown, and an unknown field makes
// role.set refuse all of it.
func TestRolePage_SendsOnlyWhatSettingARoleTakes(t *testing.T) {
	t.Parallel()
	js, err := os.ReadFile("../desktop/ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const role = \(\) => \{ const \{(.+), \.\.\.r\}`).FindSubmatch(js)
	if m == nil {
		t.Fatal("app.js does not take the view of a role apart any more")
	}
	raw, err := json.Marshal(RoleView{})
	if err != nil {
		t.Fatal(err)
	}
	var shown map[string]any
	if err := json.Unmarshal(raw, &shown); err != nil {
		t.Fatal(err)
	}
	for _, f := range strings.Split(string(m[1]), ",") {
		delete(shown, strings.TrimSpace(f))
	}
	if raw, err = json.Marshal(shown); err != nil {
		t.Fatal(err)
	}
	if _, err := decode[core.Role](raw); err != nil {
		t.Error(err)
	}
}
