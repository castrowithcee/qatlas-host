package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// endProgress takes the end of an update: the progress view shows the result. Where the view is not in front, a
// message with its title says how the update ended and leads to the log; over another question it is the line of
// the result instead, so that question keeps its answers.
func (m *Model) endProgress(r *running) {
	p := &m.sf.progress
	if p.gen != r.gen || p.view == nil {
		return
	}
	p.outcomes = r.outcomes
	m.takeAnswerRuns()
	if m.shownProgress() != nil {
		return
	}
	t := m.text
	ok, failed := countOutcomes(r.outcomes)
	title := t.Lookup(textProgressNotice, m.subject(r.plan), ok, failed)
	if m.modal != nil {
		m.result = title
		return
	}
	md := &modal{kind: modalAsk, screen: titleScreen(textTitleUpdateDone), plan: r.plan, outcomes: r.outcomes}
	var details []kittui.DialogLine
	for i, o := range r.outcomes {
		if i == maxListedTargets {
			details = append(details, kittui.DialogLine{Text: t.Lookup(textTargetsMore, len(r.outcomes)-i)})
			break
		}
		word, style := t.Lookup(textOutcomeOK), kittui.StyleText
		if o.failed {
			word, style = t.Lookup(textOutcomeFailed), kittui.StyleFail
		}
		details = append(details, kittui.DialogLine{Text: t.Lookup(textProgressNoticeStack, o.stack, word), Style: style})
	}
	answers := []kittui.Answer{{Action: actNo, Label: textAnswerClose}}
	note := ""
	if len(md.runs()) > 0 {
		answers = append(answers, kittui.Answer{Action: actShowLog, Label: textAnswerLog})
		note = t.Lookup(textProgressNoticeLog)
	}
	dialog, err := newDialog(kittui.DialogSpec{Title: textTitleUpdateDone, Question: title, Consequence: note, Notice: true,
		Details: details, Answers: answers, Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}}, m.keys, t)
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	md.dialog = dialog
	m.modal = md
}

// countOutcomes counts the stacks that ended well and those that failed.
func countOutcomes(outcomes []outcome) (ok, failed int) {
	for _, o := range outcomes {
		switch {
		case o.failed:
			failed++
		case !o.notRun:
			ok++
		}
	}
	return ok, failed
}

// updateOutcome reads the answer to a one-stack update. The stack failed when it was refused or a step did not
// succeed.
func (m *Model) updateOutcome(o *outcome, res control.UpdateRunResult) {
	t := m.text
	i := slices.IndexFunc(res.Stacks, func(s control.StackUpdateRun) bool { return s.Name == o.stack })
	if i < 0 {
		o.failed = true
		o.lines = []string{t.Lookup(textDoneNoAnswer)}
		return
	}
	run := res.Stacks[i]
	switch {
	case run.Error != "":
		o.failed = true
		o.lines = []string{t.Lookup(textDoneRefused, run.Error)}
	case len(run.Steps) == 0:
		o.lines = []string{t.Lookup(textDoneCurrent)}
	}
	for _, st := range run.Steps {
		result := t.Lookup(textStepSkipped)
		if st.Result != "" {
			result = st.Result
			if id, ok := resultTexts[st.Result]; ok {
				result = t.Lookup(id)
			}
		}
		o.lines = append(o.lines, t.Lookup(textDoneStep, st.Variable, st.From, st.To, result))
		if st.Error != "" {
			o.lines = append(o.lines, st.Error)
		}
		if st.Result != "succeeded" {
			o.failed = true
		}
		if st.Run != "" {
			o.runs = append(o.runs, runRef{id: st.Run, stack: o.stack})
		}
	}
}
