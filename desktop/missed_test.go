package desktop

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Serajian/kandoo/app"
)

func TestMissed_TellsAfterTheSharingWhatCameMeanwhileAndIsNotSettled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m missed
		var told []string
		tell := func(notes []app.Note) {
			for _, n := range notes {
				told = append(told, n.ID+n.Title)
			}
		}
		m.keep(app.Note{ID: "before"})
		m.start()
		m.keep(app.Note{ID: "a"})
		m.keep(app.Note{ID: "b", Title: "1"})
		m.keep(app.Note{ID: "b", Title: "2"})
		m.keep(app.Note{ID: "c"})
		m.drop("a")
		m.end(tell)
		m.start() // the screen is shown again at once
		time.Sleep(2 * unseenAfter)
		synctest.Wait()
		if len(told) != 0 {
			t.Fatalf("told %v while the screen is shown", told)
		}
		m.end(tell)
		m.end(tell) // the call ends too
		time.Sleep(2 * unseenAfter)
		synctest.Wait()
		if len(told) != 2 || told[0] != "b2" || told[1] != "c" {
			t.Errorf("told %v, want b2 and c once", told)
		}
		m.keep(app.Note{ID: "later"})
		m.end(tell)
		time.Sleep(2 * unseenAfter)
		synctest.Wait()
		if len(told) != 2 {
			t.Errorf("told %v, want nothing more without a sharing", told)
		}
	})
}
