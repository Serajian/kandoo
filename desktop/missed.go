package desktop

import (
	"slices"
	"sync"
	"time"

	"github.com/Serajian/kandoo/app"
)

// The Mac needs a moment to see that nobody watches the screen any more.
const unseenAfter = 5 * time.Second

// missed holds the notifications of the time in which the user shows the
// screen. The Mac puts them away then, without a banner and without a sound.
type missed struct {
	mu     sync.Mutex
	shared bool
	over   *time.Timer // from the end of the sharing until they are told again
	notes  []app.Note
}

func (m *missed) start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.shared = true
	if m.over != nil {
		m.over.Stop()
		m.over = nil
	}
}

func (m *missed) keep(n app.Note) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shared {
		m.forget(n.ID)
		m.notes = append(m.notes, n)
	}
}

// drop is for what is settled meanwhile.
func (m *missed) drop(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forget(id)
}

func (m *missed) forget(id string) {
	m.notes = slices.DeleteFunc(m.notes, func(n app.Note) bool { return n.ID == id })
}

func (m *missed) end(tell func([]app.Note)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.shared || m.over != nil {
		return
	}
	var over *time.Timer
	over = time.AfterFunc(unseenAfter, func() {
		m.mu.Lock()
		if m.over != over { // the screen is shown again
			m.mu.Unlock()
			return
		}
		notes := m.notes
		m.shared, m.over, m.notes = false, nil, nil
		m.mu.Unlock()
		tell(notes)
	})
	m.over = over
}
