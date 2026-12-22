package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A change that would overwrite or remove a file of a recipe changed by hand is refused by the root command with the
// difference of each such file. The question shows them, and yes runs the same change again, naming exactly the
// content shown. It covers every way that leads to such a change, as they all end in hostChangeRan.

// askAboutChangedFiles asks about the files changed by hand that the report names. Where it does not, the secret that
// runHostChange kept for a second run is wiped.
func (m *Model) askAboutChangedFiles(a hostAsk, r hostReport) (tea.Cmd, bool) {
	if len(r.ChangedFiles) > 0 {
		if cmd, open := m.offerReplace(a, r); open {
			return cmd, true
		}
	}
	if hostchange.ChangesRecipeFiles(a.id) {
		zeroAll(append([][]byte{a.secret}, a.mask...)...)
	}
	return nil, false
}

// offerReplace shows the files of the report and asks whether to replace them; open is false where no dialog can be
// opened, and the report is then shown as any other. A change that the deploy service would stop at is only told.
func (m *Model) offerReplace(a hostAsk, r hostReport) (tea.Cmd, bool) {
	if m.settingsBusy() {
		return nil, false
	}
	uncommitted := slices.ContainsFunc(r.ChangedFiles, func(f hostchange.FileChange) bool { return f.Uncommitted })
	again, commands := a, []string(nil)
	for _, f := range r.ChangedFiles {
		again.args = append(slices.Clone(again.args), f.Option())
		if again.apply != nil {
			again.apply = append(slices.Clone(again.apply), f.Option())
		}
	}
	if !uncommitted && hostchange.ChangesRecipeFiles(again.id) {
		// Without a plan the question still shows the files; the run checks everything again.
		if p, refusal := m.planHost(again); refusal == "" {
			commands = p.commands
		}
	}
	t := m.text
	question, consequence := t.Lookup(textAskReplaceChanged), t.Lookup(textWhatReplaceChanged)
	answers := []kittui.Answer{{Action: actYes, Label: textAnswerReplaceChanged}, {Action: actNo, Label: textAnswerCancel}}
	yes := func() tea.Cmd { return m.runHostChange(again) }
	spec := kittui.DialogSpec{Title: textTitleChangedByHand, Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}}
	if uncommitted {
		question = t.Lookup(textChangedUncommitted)
		consequence = t.Lookup(textWhatChangedUncommitted, t.Lookup(textAreaChanges), t.Lookup(textKeyCommit), t.Lookup(textKeyDiscard))
		yes = nil
		spec.Notice, spec.Details = true, dialogLines([]string{consequence})
		answers = []kittui.Answer{{Action: actNo, Label: textAnswerClose}}
	} else {
		spec.Danger = actYes
	}
	spec.Question, spec.Consequence, spec.Answers = question, consequence, answers
	dialog, err := m.newDialog(spec)
	if err != nil {
		return nil, false
	}
	files := r.ChangedFiles
	m.modal = &modal{kind: modalSheet, screen: titleScreen(textTitleChangedByHand), dialog: dialog, yes: yes, drop: a.wipe,
		question: question, consequence: consequence,
		body: func(width int) []string { return m.changedFileLines(files, commands, width) }}
	if uncommitted {
		a.wipe()
		m.modal.drop = nil
	}
	// The change did not run, unless earlier steps of a chain or a collection did; those are read again.
	if r.Result == hostchange.ResultRefused && !a.chained {
		return nil, true
	}
	var then tea.Cmd
	if a.then != nil {
		then = a.then(false)
	}
	return tea.Batch(m.loadSystem(true), m.afterHostChange(), then), true
}

// changedFileLines are each file with its difference, then the commands that replace them.
func (m *Model) changedFileLines(files []hostchange.FileChange, commands []string, width int) []string {
	t := m.text
	var lines []string
	for _, f := range files {
		id := textChangedOverwrite
		if f.Remove {
			id = textChangedRemove
		}
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleActive, kittui.Escape(f.Path), width)...)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(id), width)...)
		for _, l := range f.Diff {
			style := kittui.StyleHint
			switch {
			case len(l) > 0 && l[0] == '+':
				style = kittui.StyleOK
			case len(l) > 0 && l[0] == '-':
				style = kittui.StyleFail
			}
			lines = append(lines, m.wrapped(detailIndent+3, style, kittui.Escape(l), width)...)
		}
	}
	for _, c := range commands {
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, "$ "+c, width)...)
	}
	return lines
}
