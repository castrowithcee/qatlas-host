package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/releasehint"
)

const (
	// releaseEvery is the least time between two checks of a session; releaseTimeout bounds one check.
	releaseEvery   = 24 * time.Hour
	releaseTimeout = 5 * time.Second
)

// releaseState is what the header knows about releases. last lives in memory only, so every session checks once.
type releaseState struct {
	version string
	// off is the environment switch; it wins over the preference.
	off bool
	// latest is the newer stable release found, empty while there is none.
	latest  string
	last    time.Time
	running bool
	// checked says the release server has answered once; asking is the lookup before an installation.
	checked, asking bool
}

// releaseMsg is the answer of a background check; releaseTickMsg wakes the session for the next one.
type (
	releaseMsg struct {
		status SelfUpdateStatus
		err    error
	}
	releaseTickMsg struct{}
)

// releaseWanted tells whether a check may run: it needs a check function, a release build, the preference and no
// switch of the environment.
func (m *Model) releaseWanted() bool {
	r := &m.rel
	return m.selfCheck != nil && releasehint.Wanted(r.version, r.off, m.prefs.ReleaseCheck)
}

// releaseCmd starts a check in the background when one is wanted and the last is 24 hours old or there was none.
// The check runs in a command with a time limit, so the interface never waits for the network.
func (m *Model) releaseCmd() tea.Cmd {
	r := &m.rel
	if !m.releaseWanted() || r.running || (!r.last.IsZero() && m.now().Sub(r.last) < releaseEvery) {
		return nil
	}
	r.running, r.last = true, m.now()
	ctx, check := m.ctx, m.selfCheck
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, releaseTimeout)
		defer cancel()
		st, err := check(ctx)
		return releaseMsg{st, err}
	}
}

// releaseTick wakes the session after the limit; releaseCmd decides again whether to check.
func (m *Model) releaseTick() tea.Cmd {
	return m.after(releaseEvery, func(time.Time) tea.Msg { return releaseTickMsg{} })
}

// step keeps a newer release; an error leaves everything as it was, and the interface says nothing.
func (r releaseMsg) step(m *Model) tea.Cmd {
	m.rel.running = false
	if r.err != nil {
		return nil
	}
	m.rel.checked = true
	if latest := releasehint.Newer(r.status.Latest, r.status.Available); latest != "" {
		m.rel.latest = latest
	}
	return nil
}

// step checks again if a day has passed and arms the next tick.
func (releaseTickMsg) step(m *Model) tea.Cmd { return tea.Batch(m.releaseCmd(), m.releaseTick()) }

// headerVersion is the running version beside the product name, and the step to the newer release once one was found.
func (m *Model) headerVersion() kittui.HeaderVersion {
	v := kittui.HeaderVersion{Running: m.rel.version}
	if m.releaseWanted() {
		v.Newer, v.Action = m.rel.latest, actSelfUpdate
	}
	return v
}
