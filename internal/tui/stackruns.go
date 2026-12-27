package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The runs of all stacks together outgrow one answer on a host with many stacks: the service then gives the newest and
// says that there are more. A screen that shows the runs of one stack reads those on their own, and the list of all
// says that it is not complete.

// stackRuns are the runs of the stack ref. read is set once they were asked for since the last refresh, loaded once an
// answer for ref came; gen separates an answer from an older one.
type stackRuns struct {
	ref          stackRef
	gen          int
	read, loaded bool
	runs         []control.RunInfo
}

type stackRunsMsg struct {
	gen int
	res control.RunsResult
	err error
}

// readStackRuns reads the runs of the chosen stack while a screen shows them and the last refresh did not bring all.
func (m *Model) readStackRuns() tea.Cmd {
	s := &m.ownRuns
	if !m.snap.runs.More || m.area != areaDetail && (m.area != areaRuns || !m.runsOnly) {
		return nil
	}
	r, ok := m.rows[m.chosen]
	if !ok {
		return nil
	}
	ref := stackRef{r.engine, r.name}
	if s.ref == ref && s.read {
		return nil
	}
	if s.ref != ref {
		*s = stackRuns{ref: ref, gen: s.gen}
	}
	s.read = true
	s.gen++
	ctx, b, gen := m.engineCtx(ref.engine), m.backend, s.gen
	return func() tea.Msg {
		res, err := b.Runs(ctx, ref.name)
		return stackRunsMsg{gen: gen, res: res, err: err}
	}
}

func (msg stackRunsMsg) applyTo(m *Model) {
	s := &m.ownRuns
	if msg.gen != s.gen {
		return
	}
	if msg.err != nil {
		m.msgs.Report(m.now(), "stackruns", kittui.MessageError, m.errorText(msg.err))
		return
	}
	m.msgs.Settle("stackruns")
	s.loaded, s.runs = true, msg.res.Runs
	m.rebuildRuns()
}

// runsPending reports whether the runs of the stack are not all read yet.
func (m *Model) runsPending(engine, stack string) bool {
	s := &m.ownRuns
	return m.snap.runs.More && (!s.loaded || s.ref != stackRef{engine, stack})
}

// runsNote is the sentence above the list of runs that says what it leaves out, empty when it is complete.
func (m *Model) runsNote() string {
	switch {
	case m.runsOnly:
		return m.text.Lookup(textRunsOnly, m.chosenName())
	case m.snap.runs.More:
		return m.text.Lookup(textRunsNewest, len(m.snap.runs.Runs))
	}
	return ""
}

const textRunsNewest kittui.TextID = "runs.newest"

var stackRunsTexts = map[kittui.TextID][2]string{
	textRunsNewest: {"The newest %d runs are listed. For all runs of a stack, open it in Stacks and press {filter} here.",
		"Gelistet sind die neuesten %d Läufe. Für alle Läufe eines Stacks öffne ihn unter Stacks und drücke hier {filter}."},
}

func stackRunsEnglish() map[kittui.TextID]string { return pickTexts(stackRunsTexts, 0) }
func stackRunsGerman() map[kittui.TextID]string  { return pickTexts(stackRunsTexts, 1) }
