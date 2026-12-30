package desktop

import (
	"os/exec"
	"testing"
)

func TestUI_ShowsWhatOthersWriteAsText(t *testing.T) { runNode(t, "testdata/raw.mjs") }

func TestUI_WritesTheWordsWhileSomebodySpeaks(t *testing.T) { runNode(t, "testdata/live.mjs") }

func TestUI_NotifiesAPhoneWhateverTheMacAnswers(t *testing.T) { runNode(t, "testdata/push.mjs") }

func runNode(t *testing.T, script string) {
	t.Helper()
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs node")
	}
	if out, err := exec.CommandContext(t.Context(), node, script).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
