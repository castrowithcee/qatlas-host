package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// guideMove is what a page offers to go on with: the label and what it does.
type guideMove struct {
	label kittui.TextID
	run   func() tea.Cmd
}

// plainMove is a move that starts nothing off the event loop.
func plainMove(label kittui.TextID, run func()) guideMove {
	return guideMove{label, func() tea.Cmd { run(); return nil }}
}

// guideMain is what enter does on the page of the open step; without a label the page has nothing to run now.
func (m *Model) guideMain() guideMove {
	g := &m.bk.guide
	s := m.guideStepView(g.open)
	step, _ := guided.Lookup(g.open)
	switch {
	case g.step.loading || g.svc.waiting || s.State == guided.Running:
		return guideMove{}
	case g.step.read:
		return m.guideEntriesMain()
	case s.State == guided.Waiting && !m.guideOverdue(s):
		return plainMove(textKeyGdConfirm, func() { m.askGuideConfirm(s) })
	case s.State == guided.Waiting:
		return guideMove{textKeyGdRead, m.readGuide}
	case s.State == guided.Done:
		return guideMove{textKeyGdNext, m.goOnGuide}
	case step.Command == "":
		return m.guideOwnMain(g.open)
	case g.view.Snapshot == "":
		return guideMove{textKeyGdBegin, func() tea.Cmd { return m.openGuideStep(g.view.Next) }}
	case s.State == guided.Failed || g.step.problem != "":
		return guideMove{textKeyGdRetry, m.loadGuideStep}
	}
	return guideMove{textKeyGdList, m.loadGuideStep}
}

// guideEntriesMain is what enter does with the entries on the page.
func (m *Model) guideEntriesMain() guideMove {
	switch {
	case len(m.guideTicked()) > 0:
		return guideMove{textKeyGdRun, m.askGuideRun}
	case m.guideStepView(m.bk.guide.open).State == guided.Done:
		return guideMove{textKeyGdNext, m.goOnGuide}
	case m.bk.guide.step.news():
		return guideMove{textKeyGdSkip, m.skipGuideStep}
	}
	return guideMove{textKeyGdNothing, m.noteGuideNothing}
}

// guideOwnMain is what enter does on a step without a command of its own.
func (m *Model) guideOwnMain(id guided.ID) guideMove {
	g := &m.bk.guide
	needsSnapshot := id != guided.StepTarget && id != guided.StepSnapshot && g.view.Snapshot == ""
	switch {
	case needsSnapshot:
		return guideMove{textKeyGdBegin, func() tea.Cmd { return m.openGuideStep(g.view.Next) }}
	case id == guided.StepTarget:
		return guideMove{textKeyGdConnect, m.openGuideTarget}
	case id == guided.StepSnapshot:
		return m.guideSnapshotMain()
	case id == guided.StepCompare:
		return guideMove{textKeyGdCompare, m.compareForGuide}
	case id == guided.StepOldOff:
		return plainMove(textKeyGdOldOff, m.askGuideOldOff)
	case id == guided.StepBackup:
		return guideMove{textKeyBkOn, m.openBackupEnable}
	case id == guided.StepReboot:
		return guideMove{textKeyHostReboot, m.askGuideReboot}
	}
	if g.checked.clean() {
		return guideMove{textKeyGdDone, func() tea.Cmd { return m.finishGuideStep() }}
	}
	return guideMove{textKeyGdDoctor, m.openGuideDoctor}
}

// guideStepButtons are the actions of the page of a step.
func (m *Model) guideStepButtons() []kittui.Hint {
	g := &m.bk.guide
	s := m.guideStepView(g.open)
	step, _ := guided.Lookup(g.open)
	main := m.guideMain()
	var out []kittui.Hint
	if main.label != "" {
		out = append(out, pageButton(actEnter, main.label))
	}
	if again := m.guideAgain(s, step); again.label != "" {
		out = append(out, pageButton(actGuideAgain, again.label))
	}
	skippable := g.view.Snapshot != "" && g.open != guided.StepTarget && g.open != guided.StepSnapshot
	if skippable && (s.State == guided.Open || s.State == guided.Failed) && main.label != textKeyGdSkip {
		out = append(out, pageButton(actSkip, textKeyGdSkip))
	}
	if g.view.Snapshot != "" && main.label != textKeyGdNext && s.State != guided.Open {
		out = append(out, pageButton(actGuideNext, textKeyGdNext))
	}
	return out
}

// guideAgain is what does a step once more that is done.
func (m *Model) guideAgain(s guided.StepView, step guided.Step) guideMove {
	g := &m.bk.guide
	if s.State != guided.Done || g.step.read || g.step.loading {
		return guideMove{}
	}
	switch g.open {
	case guided.StepTarget:
		return guideMove{textKeyGdConnectMore, m.openGuideTarget}
	case guided.StepSnapshot, guided.StepBackup, guided.StepOldOff:
		return guideMove{}
	}
	switch {
	case step.Command != "":
		return guideMove{textKeyGdAgain, m.loadGuideStep}
	case g.open == guided.StepDoctor:
		return guideMove{textKeyGdAgain, m.openGuideDoctor}
	}
	again := m.guideOwnMain(g.open)
	again.label = textKeyGdAgain
	return again
}

// guideStepAction runs a key the page of the step offers.
func (m *Model) guideStepAction(id kittui.ActionID) tea.Cmd {
	switch id {
	case actEnter:
		return m.guideMain().run()
	case actGuideAgain:
		step, _ := guided.Lookup(m.bk.guide.open)
		return m.guideAgain(m.guideStepView(m.bk.guide.open), step).run()
	case actSkip:
		return m.skipGuideStep()
	}
	return m.goOnGuide()
}
