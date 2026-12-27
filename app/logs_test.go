package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Serajian/kandoo/core"
)

func TestLogs_ReadGivesTheNewestFirstAndOnlyTroubleWhenAsked(t *testing.T) {
	t.Parallel()
	l := &Logs{Dir: filepath.Join(t.TempDir(), "logs")}
	log := slog.New(l.Handler())
	log.Info("first", "b", 2, "a", 1)
	log.Error("second", "error", errors.New("no answer"))
	log.Info("third")

	got, err := l.Read(false, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Text != "third" || got[1].Text != "second  error=no answer" {
		t.Errorf("want the newest two, got %+v", got)
	}
	got, err = l.Read(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Level != "ERROR" || time.Since(got[0].At) > time.Minute {
		t.Errorf("want only the error of just now, got %+v", got)
	}
}

func TestLogs_KeepSecretsAndTheContentOfCallsOut(t *testing.T) {
	t.Parallel()
	l := &Logs{Dir: t.TempDir()}
	log := slog.New(l.Handler())
	log.Debug("Binding call complete:", "args", "the body")
	log.Error("share", "error", errors.New(`Get "https://x?k=tskey-api-abc123-DEF": kandoo://invite/QWERTY refused`))
	got, err := l.Read(false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := `share  error=Get "https://x?k=tskey-…": kandoo://… refused`; len(got) != 1 || got[0].Text != want {
		t.Errorf("want only %q, got %+v", want, got)
	}
}

func TestLogs_DropWhatIsTooOldOrTooMuch(t *testing.T) {
	t.Parallel()
	l := &Logs{Dir: t.TempDir()}
	day := func(ago int) string {
		return filepath.Join(l.Dir, time.Now().AddDate(0, 0, -ago).Format(time.DateOnly)+" 100000.000000.log")
	}
	for ago, size := range map[int]int{1: 5 << 20, 2: 4 << 20, 7: 1} { // with room for a new one the first two are too much
		if err := os.WriteFile(day(ago), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Write([]byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	for ago, want := range map[int]bool{1: true, 2: false, 7: false} {
		if _, err := os.Stat(day(ago)); (err == nil) != want {
			t.Errorf("file from %d days ago: want kept %v, got %v", ago, want, err)
		}
	}
}

func TestLogs_FollowAMessageWithoutSayingWhatIsInIt(t *testing.T) {
	d := newDesk(t)
	a, _, ch := d.twoRoles()
	m := must[core.Message](d, "message.send", obj{"ChannelID": ch.ID, "FromRole": a.ID, "Kind": "question", "Title": "Sesame", "Body": "Swordfish"})
	must[any](d, "message.approve", obj{"ID": m.ID})
	if _, err := call[any](d, "message.approve", obj{"ID": m.ID}); err == nil {
		t.Fatal("want no second approval")
	}
	d.shell.path = filepath.Join(t.TempDir(), "log.txt")
	var log string
	eventually(t, "the approved message in the log", func() bool {
		must[string](d, "logs.save", obj{})
		raw, err := os.ReadFile(d.shell.path)
		if err != nil {
			t.Fatal(err)
		}
		log = string(raw)
		return strings.Contains(log, "status=approved")
	})
	for _, want := range []string{m.ID, "call failed", "method=message.approve"} {
		if !strings.Contains(log, want) {
			t.Errorf("want %q in the log, got\n%s", want, log)
		}
	}
	for _, word := range []string{"Sesame", "Swordfish"} {
		if strings.Contains(log, word) {
			t.Errorf("the log contains %q", word)
		}
	}
}
