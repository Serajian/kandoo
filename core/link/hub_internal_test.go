package link

import (
	"errors"
	"testing"

	"github.com/Serajian/kandoo/core"
)

func TestADeviceThatIsOffIsLoggedOnceUntilItAnswersSomethingElse(t *testing.T) {
	h := NewHub(nil, nil, "test", nil)
	off, refused := errors.New("timeout"), errors.New("refused")
	for i, try := range []struct {
		err        error
		good, news bool
	}{{off, false, true}, {off, false, false}, {refused, false, true}, {refused, false, false}, {refused, true, true}} {
		if got := h.dialed("mac", try.err, try.good); got != try.news {
			t.Errorf("try %d, %v: news is %v, want %v", i, try.err, got, try.news)
		}
	}
}

func TestTellsRinging_IsFalseForAKandooThatWouldNeverSaySo(t *testing.T) {
	h := &Hub{conns: map[string]*conn{"old": {protocol: core.ProtocolCalls}, "new": {protocol: core.ProtocolRings}}}
	for device, want := range map[string]bool{"old": false, "new": true, "gone": false} {
		if got := h.TellsRinging(device); got != want {
			t.Errorf("%s: want %v, got %v", device, want, got)
		}
	}
}
