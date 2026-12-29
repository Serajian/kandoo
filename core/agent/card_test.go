package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestReadCard_FindsTheCardOrSaysWhyThereIsNone(t *testing.T) {
	t.Parallel()
	exit := errors.New("exit status 1")
	for _, c := range []struct {
		name, said, complaint string
		failed                error
		card, problem         string
	}{
		{"a talkative shell", "Welcome back!\n{\"type\":\"result\",\"is_error\":false,\"result\":\"{}\",\"structured_output\":{\"card\":\"Orders API\\nGo\"}}\n", "gitstatus failed", nil, "Orders API\nGo", ""},
		{"signed out", `{"type":"result","is_error":true,"result":"Not logged in"}`, "", exit, "", "Not logged in"},
		{"an answer without a card", `{"type":"result","is_error":false,"result":"I could not"}`, "", nil, "", "no card in the answer"},
		{"an old Claude", "", "gitstatus failed\nerror: unknown option '--restricted'\n", exit, "", "unknown option"},
		{"silence", "", "", nil, "", "no answer"},
	} {
		raw, err := readAnswer([]byte(c.said), []byte(c.complaint), c.failed)
		card := ""
		if err == nil {
			card, err = readCard(raw)
		}
		if card != c.card || (err == nil) != (c.problem == "") || err != nil && !strings.Contains(err.Error(), c.problem) {
			t.Errorf("%s: want card %q and problem %q, got %q and %v", c.name, c.card, c.problem, card, err)
		}
	}
}
