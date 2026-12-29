package desktop

import (
	"os/exec"
	"testing"
)

func TestUI_ShowsWhatOthersWriteAsText(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs node")
	}
	if out, err := exec.CommandContext(t.Context(), node, "testdata/raw.mjs").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
