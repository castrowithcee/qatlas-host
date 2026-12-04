package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// windowEdgeSlack lets the service's own clock pass the edge before the read.
const windowEdgeSlack = time.Second

// windowEdgeTimer waits for the next opening or closing of the header window.
type windowEdgeTimer struct {
	// armed is the edge a timer was last set for, zero when none.
	armed time.Time
	// after starts the timer, apart from Model.after so tests never fire it by accident.
	after func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
}

// windowEdgeMsg fires at the next opening or closing of the header window.
type windowEdgeMsg struct{ at time.Time }

func (msg windowEdgeMsg) step(m *Model) tea.Cmd { return m.onWindowEdge(msg) }

// windowEdge returns the time the header window next changes, or zero when it is unknown.
func (m *Model) windowEdge() time.Time {
	w := m.snap.status.Window
	switch {
	case w == nil:
		return time.Time{}
	case w.Open:
		return w.OpenUntil
	default:
		return w.NextOpening
	}
}

// armWindowEdge starts one timer for the next window edge, so the header mark changes on time without a short
// poll. An edge already armed or not ahead of the clock arms nothing; the fixed refresh covers the latter.
func (m *Model) armWindowEdge() tea.Cmd {
	at := m.windowEdge()
	if at.IsZero() || at.Equal(m.edge.armed) {
		return nil
	}
	d := at.Sub(m.now()) + windowEdgeSlack
	if d <= windowEdgeSlack {
		return nil
	}
	m.edge.armed = at
	return m.edge.after(d, func(time.Time) tea.Msg { return windowEdgeMsg{at: at} })
}

// onWindowEdge reads the service when the edge still stands as armed. The edge stays recorded, so a service that
// still reports it arms no second timer; the fixed refresh covers that case.
func (m *Model) onWindowEdge(msg windowEdgeMsg) tea.Cmd {
	if !msg.at.Equal(m.edge.armed) {
		return nil
	}
	return m.reload()
}
