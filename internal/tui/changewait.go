package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// tickMsg starts a periodic refresh.
type tickMsg struct{}

// ChangeWaiter is the part of a Backend that waits for a change of the state a deploy service shows. The engine
// is named by WithEngine. A Backend without it, or a service that does not know the command, leaves the
// interface on its fixed refresh.
type ChangeWaiter interface {
	WaitChange(ctx context.Context, since uint64) (control.ChangesWaitResult, error)
}

// engineWait is the wait of one service: at most one call is open, down is set after it failed.
type engineWait struct {
	since uint64
	open  bool
	down  bool
}

// changeWaits drives the refresh by change: one wait per deploy service, whose answer with a change reads the
// stacks and containers again. While every known service is waiting without failure the fixed timers read
// nothing; as soon as one fails they read as before and try the wait again.
type changeWaits struct {
	engines []string
	by      map[string]*engineWait
	listing bool
	// dirty is set when a change arrived while a read was under way; the next answer reads again.
	dirty bool
}

type changeEnginesMsg struct {
	engines []string
	err     error
}

type changeWaitMsg struct {
	engine string
	res    control.ChangesWaitResult
	err    error
}

func (m *Model) waiter() (ChangeWaiter, bool) {
	w, ok := m.backend.(ChangeWaiter)
	return w, ok
}

// pushing tells whether every deploy service is waited on without failure, so no timer needs to read.
func (m *Model) pushing() bool {
	if _, ok := m.waiter(); !ok || len(m.cw.engines) == 0 {
		return false
	}
	for _, e := range m.cw.engines {
		if w := m.cw.by[e]; w == nil || w.down {
			return false
		}
	}
	return true
}

// listEngines reads which services there are, so one that appears later is waited on too.
func (m *Model) listEngines() tea.Cmd {
	if _, ok := m.waiter(); !ok || m.cw.listing {
		return nil
	}
	m.cw.listing = true
	ctx, b := m.ctx, m.backend
	return func() tea.Msg {
		ids, err := b.Engines(ctx)
		return changeEnginesMsg{engines: ids, err: err}
	}
}

// startWaits opens the wait of every known service that has none; a failed one is tried again.
func (m *Model) startWaits() tea.Cmd {
	w, ok := m.waiter()
	if !ok {
		return nil
	}
	var cmds []tea.Cmd
	for _, e := range m.cw.engines {
		st := m.cw.by[e]
		if st == nil || st.open {
			continue
		}
		st.open, st.down = true, false
		ctx, since, engine := WithEngine(m.ctx, e), st.since, e
		cmds = append(cmds, func() tea.Msg {
			res, err := w.WaitChange(ctx, since)
			return changeWaitMsg{engine: engine, res: res, err: err}
		})
	}
	return tea.Batch(cmds...)
}

// onTick is the periodic refresh: a read as before, or only a look for new services while all are waited on.
func (m *Model) onTick() tea.Cmd {
	own := tea.Batch(m.readReboot(), m.usageCmd(), m.usageTick(), m.usagePageTick(), m.overviewTick(), m.readTailscale())
	if m.pushing() {
		return tea.Batch(m.listEngines(), own, m.tick())
	}
	return tea.Batch(m.reload(), m.listEngines(), m.startWaits(), own, m.tick())
}

func (c changeEnginesMsg) step(m *Model) tea.Cmd {
	m.cw.listing = false
	if c.err != nil || len(c.engines) == 0 {
		return nil
	}
	if m.cw.by == nil {
		m.cw.by = map[string]*engineWait{}
	}
	for e := range m.cw.by {
		if !slices.Contains(c.engines, e) {
			delete(m.cw.by, e)
		}
	}
	for _, e := range c.engines {
		if m.cw.by[e] == nil {
			m.cw.by[e] = &engineWait{}
		}
	}
	m.cw.engines = c.engines
	return m.startWaits()
}

func (c changeWaitMsg) step(m *Model) tea.Cmd {
	st := m.cw.by[c.engine]
	if st == nil {
		return nil
	}
	st.open = false
	if c.err != nil {
		// The fixed refresh takes over, whatever the reason: an older service that does not know the command, a
		// service that is down, a call that timed out.
		st.down = true
		return nil
	}
	st.since = c.res.Version
	var cmds []tea.Cmd
	if c.res.Changed || m.cw.dirty {
		cmds = append(cmds, m.refreshAll())
	}
	return tea.Batch(append(cmds, m.startWaits())...)
}

// refreshAll reads the stacks and, while shown, the containers; a read under way is followed by another one.
func (m *Model) refreshAll() tea.Cmd {
	m.cw.dirty = m.ct.loading && m.area == areaContainers
	cmds := []tea.Cmd{m.reloadNow()}
	if m.area == areaContainers {
		cmds = append(cmds, m.readContainers(), m.readContainer())
	}
	if m.area == areaOverview {
		cmds = append(cmds, m.readContainers())
	}
	return tea.Batch(cmds...)
}

func (t containerTickMsg) step(m *Model) tea.Cmd { return m.containerTick(t) }
