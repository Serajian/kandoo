package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

func TestAskGuide_PassesTheQuestionOnAndSaysWhyThereIsNoAnswer(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	type ask struct{ Lang, Page, Question string }
	var asked ask
	d.shell.help = func(lang, page, question string) (agent.Help, error) {
		asked = ask{lang, page, question}
		return agent.Help{Text: "so", Entry: "channel"}, nil
	}
	got, err := call[agent.Help](d, "guide.ask", ask{"fa", "project", "  how?\n"})
	if want := (agent.Help{Text: "so", Entry: "channel"}); err != nil || got != want {
		t.Errorf("want %+v, got %+v and %v", want, got, err)
	}
	if want := (ask{"fa", "project", "how?"}); asked != want {
		t.Errorf("want Claude to get %+v, got %+v", want, asked)
	}

	asked = ask{}
	for _, q := range []string{"", " \n", strings.Repeat("x", maxQuestion+1)} {
		if _, err := call[agent.Help](d, "guide.ask", ask{Question: q}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("a question of %d bytes: want ErrInvalid, got %v", len(q), err)
		}
	}
	if asked != (ask{}) {
		t.Errorf("want Claude left alone, but it got %+v", asked)
	}

	broken := errors.New("claude: overloaded")
	d.shell.help = func(string, string, string) (agent.Help, error) { return agent.Help{}, broken }
	if _, err := call[agent.Help](d, "guide.ask", ask{Question: "how?"}); !errors.Is(err, broken) {
		t.Errorf("want %v, got %v", broken, err)
	}
	d.shell.mu.Lock()
	d.shell.out = map[login]bool{"claude": true}
	d.shell.mu.Unlock()
	if _, err := call[agent.Help](d, "guide.ask", ask{Question: "how?"}); !errors.Is(err, errSignedOut) {
		t.Errorf("want errSignedOut, got %v", err)
	}
}
