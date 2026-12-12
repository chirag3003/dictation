package portal

import (
	"sync"
	"time"
)

// Gate debounces GlobalShortcuts signals before they reach the tap/hold
// logic. GNOME does not ignore autorepeat for portal shortcuts, so a held
// combo may send repeated Activated signals, possibly with Deactivated in
// between. Gate passes one press per hold and only the release that
// matches it.
type Gate struct {
	// RepeatWindow drops a press that follows a release this closely,
	// treating the pair as autorepeat rather than a second tap.
	RepeatWindow time.Duration

	mu         sync.Mutex
	down       bool
	releasedAt time.Time
	now        func() time.Time
}

func (g *Gate) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

// Press reports whether an Activated signal is a real press.
func (g *Gate) Press() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down || (!g.releasedAt.IsZero() && g.clock().Sub(g.releasedAt) < g.RepeatWindow) {
		return false
	}
	g.down = true
	return true
}

// Release reports whether a Deactivated signal ends a press that passed.
func (g *Gate) Release() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.down {
		return false
	}
	g.down = false
	g.releasedAt = g.clock()
	return true
}
