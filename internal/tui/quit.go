package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// quit ends the interface on q and ctrl+c. It asks first only where ending would lose something, and the forced
// quit in that question ends at once. What goes on or broke off is named on the terminal after the end.
func (m *Model) quit() tea.Cmd {
	losses := m.quitLosses()
	if len(losses) == 0 || m.quitAsked() {
		return m.quitNow()
	}
	// The question takes the keys, so nothing may stay open in front of it.
	m.helpOpen, m.actionOv, m.cmdline, m.pnav = false, nil, nil, nil
	prev := m.modal
	t := m.text
	m.askQuestion(kittui.DialogSpec{Title: textTitleQuit, Question: t.Lookup(textAskQuit), Consequence: t.Lookup(textWhatQuit),
		Details: dialogLines(losses), Answers: []kittui.Answer{{Action: actYes, Label: textAnswerQuit}, {Action: actNo, Label: textAnswerStay}}, Danger: actYes},
		m.quitNow, func() { m.modal = prev })
	return nil
}

// quitAsked reports whether the question about quitting is open.
func (m *Model) quitAsked() bool {
	return m.modal != nil && m.modal.screen == titleScreen(textTitleQuit)
}

// quitNow ends the interface and keeps the lines Run writes after the end.
func (m *Model) quitNow() tea.Cmd {
	if m.set.pane.open {
		m.set.pane.view.SetFocused(false) // hands over a text still typed into a field that applies at once
	}
	m.closeUsage()
	m.quitNotes = m.goingOn()
	return tea.Quit
}

// quitLosses are the sentences of what ending the interface now would lose; none means it ends at once.
func (m *Model) quitLosses() []string {
	t := m.text
	var out []string
	if p := &m.set.pane; formUnsaved(m.set.form) || p.open && (formUnsaved(p.page) || p.view.Changed()) {
		out = append(out, t.Lookup(textQuitForm))
	}
	if r := m.run; r != nil {
		if rest := runRest(r); len(rest) > 0 {
			out = append(out, t.Lookup(textQuitRest, t.Lookup(kindTexts[r.plan.kind].word), len(rest)))
		}
	}
	if m.chg.ro.running {
		out = append(out, t.Lookup(textQuitRollout, m.rolloutLabel()))
		if rest := m.rolloutRest(); len(rest) > 0 {
			out = append(out, t.Lookup(textQuitRest, t.Lookup(textKeyCommit), len(rest)))
		}
	} else if m.sys.busy {
		out = append(out, t.Lookup(textQuitRoot))
	} else if m.changing() {
		out = append(out, t.Lookup(textQuitWrite))
	}
	return out
}

// goingOn are the lines for the terminal after the end: the call the deploy service carries on without the
// interface, the stacks of a sequence that did not start, and a command or change that may have broken off.
func (m *Model) goingOn() []string {
	t := m.text
	var notes []string
	if r := m.run; r != nil {
		word := t.Lookup(kindTexts[r.plan.kind].word)
		if !r.sudo {
			// The service carries a call out in its own context, whether the caller still waits or not.
			notes = append(notes, t.Lookup(textQuitGoesOn, word, kittui.Escape(m.runTarget(r)), m.followUp(r)))
		}
		if rest := runRest(r); len(rest) > 0 {
			names := make([]string, len(rest))
			for i, name := range rest {
				names[i] = kittui.Escape(name)
			}
			notes = append(notes, t.Lookup(textQuitNotRun, word, strings.Join(names, ", ")))
		}
	}
	if m.chg.ro.running {
		notes = append(notes, t.Lookup(textQuitRolloutNote, kittui.Escape(m.rolloutLabel())))
		if rest := m.rolloutRest(); len(rest) > 0 {
			notes = append(notes, t.Lookup(textQuitNotRun, t.Lookup(textKeyCommit), kittui.Escape(strings.Join(rest, ", "))))
		}
	} else if m.sys.busy {
		notes = append(notes, t.Lookup(textQuitRootNote))
	} else if m.changing() {
		notes = append(notes, t.Lookup(textQuitWriteNote))
	}
	return notes
}

// changing reports a write of the interface under way that changes something, possibly in several steps or in
// this process itself; a read loses nothing.
func (m *Model) changing() bool { return m.set.busy && m.set.work.on }

// formUnsaved reports an open form with changes that are not saved, an open list editor included.
func formUnsaved(f *settingsForm) bool {
	if f == nil {
		return false
	}
	if e := f.editor; e != nil && (e.entry != nil && e.entry.Changed() || e.summary() != f.form.Values()[e.spec.field].Text) {
		return true
	}
	return f.form.Changed()
}

// runRest are the stacks of a sequence after the one whose call is under way.
func runRest(r *running) []string {
	return r.plan.stacks[min(len(r.outcomes)+1, len(r.plan.stacks)):]
}

// runTarget names what the call under way acts on.
func (m *Model) runTarget(r *running) string {
	switch {
	case len(r.outcomes) < len(r.plan.stacks):
		return r.plan.stacks[len(r.outcomes)]
	}
	return m.text.Lookup(textAllStacks)
}

// followUp is the command that shows how the call under way ends: the runs of a stack for an action that starts
// one, the container for a container action, the status otherwise.
func (m *Model) followUp(r *running) string {
	target := m.runTarget(r)
	engine := r.plan.engineAt(len(r.outcomes))
	var args []string
	switch {
	case r.container:
		args = m.engineArgs(engine, []string{"container", "show", target})
	case slices.Contains([]actionKind{kindDeploy, kindUpdate, kindResume}, r.plan.kind):
		args = m.engineArgs(engine, []string{"stack", "runs", target})
	default:
		args = []string{"status"}
	}
	return kittui.Escape("qhost " + strings.Join(args, " "))
}
