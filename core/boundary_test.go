package core_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCore_NeverDependsOnTheUserInterface(t *testing.T) {
	t.Parallel()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "./...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for pkg := range strings.Lines(string(out)) {
		if strings.Contains(pkg, "wailsapp") || strings.HasPrefix(pkg, "github.com/Serajian/kandoo/app") {
			t.Errorf("the core imports %s", strings.TrimSpace(pkg))
		}
	}
}
