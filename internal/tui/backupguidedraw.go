package tui

import (
	"maps"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// guideStepPage draws the page of a step: what it is for, what to know before or what became of it, and its list with
// all there is to know about the marked row below.
func (m *Model) guideStepPage(width, height int) string {
	l := m.guideStepList()
	_ = m.guideTicked() // a tick on a row that takes none goes before it is drawn
	head := m.guideHead(width)
	if l == nil {
		return m.guideLines(m.guideCut(head, height, width), height)
	}
	foot := m.guideFoot(width)
	foot = foot[:min(len(foot), max(height/3, 1))]
	head = m.guideCut(head, height-len(foot)-minListRows, width)
	l.SetFocused(m.focus() == kittui.ZoneRows)
	rows := max(height-len(head)-len(foot), 1)
	view := m.listView(l, width, rows, len(head))
	// The list may end before its room does, and what belongs to the marked row stands at the end of the page.
	for n := strings.Count(view, "\n") + 1; n < rows && len(foot) > 0; n++ {
		view += "\n"
	}
	return strings.Join(append(append(head, view), foot...), "\n")
}

// guideCut keeps the lines that fit and says so where some do not.
func (m *Model) guideCut(lines []string, rows, width int) []string {
	rows = max(rows, 1)
	if len(lines) <= rows {
		return lines
	}
	return append(slices.Clone(lines[:rows-1]), m.line(detailMargin, kittui.StyleHint, m.text.Lookup(textGdMore), width))
}

// guideHead are the lines above the list.
func (m *Model) guideHead(width int) []string {
	g, t := &m.bk.guide, m.text
	id := g.open
	s := m.guideStepView(id)
	n := slices.IndexFunc(guided.Steps, func(s guided.Step) bool { return s.ID == id }) + 1
	lines := []string{m.line(detailMargin, kittui.StyleActive, t.Lookup(textGdHead, n, len(guided.Steps), t.Lookup(guideTitle(id))), width)}
	lines = append(lines, m.wrapped(detailMargin, kittui.StyleText, t.Lookup(guideWhy(id)), width)...)
	texts := m.guideStatus(s)
	if s.State != guided.Done && s.State != guided.Waiting {
		texts = append(texts, m.guideBefore(s)...)
	}
	if len(texts) > 0 {
		lines = append(lines, "")
	}
	for _, x := range texts {
		indent := detailMargin
		if x.part {
			indent += 2
		}
		lines = append(lines, m.wrapped(indent, x.style, x.text, width)...)
	}
	return append(lines, "")
}

type guideText struct {
	style kittui.TextStyle
	text  string
	// part is an item of the list the text before it begins.
	part bool
}

// guideStatus is where the step stands, as far as the list does not say it.
func (m *Model) guideStatus(s guided.StepView) []guideText {
	g, t := &m.bk.guide, m.text
	var out []guideText
	switch {
	case g.running == s.ID || s.State == guided.Running:
		out = []guideText{{kittui.StyleHint, t.Lookup(textGdRuns), false}}
	case g.step.loading:
		out = []guideText{{kittui.StyleHint, t.Lookup(textGdLoading), false}}
	case s.State == guided.Waiting:
		out = m.guideWaits(s)
	default:
		out = m.guideOutcome(s)
	}
	if g.step.problem != "" {
		out = append(out, guideText{kittui.StyleFail, m.text.Lookup(textGdCommandSays, g.step.problem), false})
	}
	return append(out, m.guideOwnStatus(s)...)
}

// guideWaits says until when and how a change is confirmed.
func (m *Model) guideWaits(s guided.StepView) []guideText {
	t := m.text
	if m.guideOverdue(s) {
		return []guideText{{kittui.StyleWarn, t.Lookup(textGdOverdue), false}}
	}
	return []guideText{{kittui.StyleWarn, t.Lookup(textGdWaits, m.alertTime(s.RevertAt), m.guideLeft(s.RevertAt)), false},
		{kittui.StyleText, t.Lookup(textGdWaitsHow), false}}
}

// guideOutcome is what became of the last run.
func (m *Model) guideOutcome(s guided.StepView) []guideText {
	one := func(style kittui.TextStyle, id kittui.TextID, args ...any) []guideText {
		return []guideText{{style, m.text.Lookup(id, args...), false}}
	}
	switch s.Cause {
	case guided.TakenBack:
		return one(kittui.StyleWarn, textGdTakenBack)
	case guided.Interrupted:
		return one(kittui.StyleWarn, textGdCutOff)
	case guided.Unknown:
		return one(kittui.StyleWarn, textGdUnknown)
	case guided.Unfinished:
		return []guideText{{kittui.StyleWarn, m.unfinishedText(s.RevertAt), false}}
	case guided.TargetGone:
		return one(kittui.StyleWarn, textGdTargetGone, kittui.Escape(m.bk.guide.view.Target))
	}
	switch {
	case s.State == guided.Failed:
		return one(kittui.StyleFail, textGdFailedWith, kittui.Escape(s.Error))
	case s.State == guided.Skipped:
		return one(kittui.StyleHint, textGdLeftOut)
	case s.State == guided.Done && s.Counts.Missed > 0:
		return one(kittui.StyleWarn, textGdDoneMissed, s.Counts.Missed)
	case s.State == guided.Done:
		return one(kittui.StyleOK, textGdDoneLine)
	}
	return nil
}

// guideOwnStatus is what single steps add: the targets and the snapshot chosen, the host service and the doctor.
func (m *Model) guideOwnStatus(s guided.StepView) []guideText {
	g, t := &m.bk.guide, m.text
	one := func(style kittui.TextStyle, id kittui.TextID, args ...any) []guideText {
		return []guideText{{style, t.Lookup(id, args...), false}}
	}
	switch s.ID {
	case guided.StepTarget:
		return m.guideTargets()
	case guided.StepSnapshot:
		if g.view.Snapshot != "" {
			return one(kittui.StyleText, textGdFrom, kittui.Escape(g.view.Snapshot), kittui.Escape(g.view.Target))
		} else if len(g.step.others) > 0 {
			return one(kittui.StyleHint, textGdHosts)
		}
	case guided.StepQhost:
		if g.svc.waiting {
			return one(kittui.StyleHint, textGdService)
		} else if g.svc.failed {
			return one(kittui.StyleWarn, textGdServiceLost)
		}
	case guided.StepDoctor:
		if r := g.checked.report(); s.State == guided.Done || r == nil {
			return nil
		} else if r.HasError() {
			return one(kittui.StyleWarn, textGdDoctorErrors)
		}
		return one(kittui.StyleOK, textGdDoctorClean)
	}
	return nil
}

// guideTargets lists the targets that are connected.
func (m *Model) guideTargets() []guideText {
	if len(m.bk.st.Targets) == 0 {
		return nil
	}
	out := []guideText{{kittui.StyleHint, m.text.Lookup(textGdTargets), false}}
	for _, name := range slices.Sorted(maps.Keys(m.bk.st.Targets)) {
		out = append(out, guideText{kittui.StyleText, kittui.Escape(name), true})
	}
	return out
}

// guideBefore is what to know before the step runs: the old server, the steps it builds on, the conflicts the
// comparison found and what the plan leaves out. None of it locks anything.
func (m *Model) guideBefore(s guided.StepView) []guideText {
	g, t := &m.bk.guide, m.text
	var out, builds []guideText
	for _, id := range s.Before {
		if id == guided.StepOldOff {
			out = append(out, guideText{kittui.StyleWarn, t.Lookup(textGdOldOn), false})
			continue
		}
		builds = append(builds, guideText{kittui.StyleHint, t.Lookup(guideTitle(id)), true})
	}
	if len(builds) > 0 {
		out = append(append(out, guideText{kittui.StyleHint, t.Lookup(textGdBuilds), false}), builds...)
	}
	if m.guideComparesAgain(s.ID) {
		out = append(out, guideText{kittui.StyleHint, t.Lookup(textGdCompareAgain), false})
	}
	for _, text := range m.guideConflicts(s.ID) {
		out = append(out, guideText{kittui.StyleWarn, t.Lookup(textBkCompareConflict) + ": " + text, false})
	}
	if step, _ := guided.Lookup(s.ID); g.step.read && step.Command != "" {
		out = append(out, m.guidePlanTexts()...)
	}
	return out
}

// guidePlanTexts say that the plan leaves the step or parts of it out.
func (m *Model) guidePlanTexts() []guideText {
	s, t := &m.bk.guide.step, m.text
	var out []guideText
	if s.news() && len(m.guideTicked()) == 0 {
		out = append(out, guideText{kittui.StyleHint, t.Lookup(textGdNoneTicked), false})
	}
	if !s.news() {
		out = append(out, guideText{kittui.StyleHint, t.Lookup(textGdNothingNew), false})
	}
	if len(s.unclear) > 0 {
		out = append(out, guideText{kittui.StyleWarn, t.Lookup(textGdUnclear), false})
		for _, part := range s.unclear {
			out = append(out, guideText{kittui.StyleWarn, m.guidePart(part), true})
		}
	}
	return out
}

// guideCompared is the comparison of the snapshot in this session; nil in a new login, since only its choice is noted.
func (m *Model) guideCompared() *compareView {
	v, g := m.bk.compare, &m.bk.guide
	if v == nil || v.target != g.view.Target || v.snapshot != g.view.Snapshot {
		return nil
	}
	return v
}

// guideComparesAgain says that the comparison could name conflicts of the step, had this session one.
func (m *Model) guideComparesAgain(id guided.ID) bool {
	if m.bk.guide.view.Snapshot == "" || m.guideCompared() != nil {
		return false
	}
	for _, steps := range guideRules {
		if slices.Contains(steps, id) {
			return true
		}
	}
	return false
}

// guideConflicts are the possible conflicts the comparison of this session found for a step.
func (m *Model) guideConflicts(id guided.ID) []string {
	v := m.guideCompared()
	if v == nil {
		return nil
	}
	var out []string
	for _, f := range v.rowsOf("finding") {
		if f.Status == "possible-conflict" && slices.Contains(guideRules[f.ID], id) {
			text, _ := m.findingWords(f)
			out = append(out, kittui.Escape(text))
		}
	}
	return out
}

// guideRules are the steps a rule of the comparison matters for.
var guideRules = map[string][]guided.ID{
	"account-number": {guided.StepAccounts}, "account-uid": {guided.StepAccounts}, "group-number": {guided.StepAccounts},
	"ports": {guided.StepStacks}, "ssh-port": {guided.StepFirewall, guided.StepSSH},
	"memory": {guided.StepStacks}, "memory-tight": {guided.StepStacks}, "memory-unknown": {guided.StepStacks}, "swap": {guided.StepStacks},
	"cpu": {guided.StepStacks}, "cpu-tight": {guided.StepStacks}, "stack-load": {guided.StepStacks},
	"disk": {guided.StepData, guided.StepStacks}, "disk-tight": {guided.StepData, guided.StepStacks},
	"architecture": {guided.StepPackages, guided.StepStacks}, "distribution": {guided.StepPackages, guided.StepServices},
	"distribution-version": {guided.StepPackages, guided.StepServices}, "cpu-features": {guided.StepStacks}, "gpu": {guided.StepStacks},
	"timezone": {guided.StepServices}, "docker-missing": {guided.StepRecipes}, "docker-older": {guided.StepRecipes, guided.StepStacks},
	"docker-rootless": {guided.StepDeploy}, "recipes": {guided.StepRecipes}, "qhost-version": {guided.StepQhost},
}

// guideFoot is all there is to know about the marked row, a line for each part.
func (m *Model) guideFoot(width int) []string {
	g := &m.bk.guide
	id, ok := g.step.list.Selected()
	if !ok {
		return nil
	}
	var texts []string
	if g.step.read {
		for _, e := range g.step.entries {
			if e.ID == string(id) {
				texts = append(m.guideDetail(e.Detail), m.guideReasons(e.Reason)...)
			}
		}
	} else {
		for _, r := range m.guideStepView(g.open).Results {
			if r.ID == string(id) {
				texts = m.guideReasons(r.Reason)
			}
		}
	}
	if len(texts) == 0 {
		return nil
	}
	lines := []string{""}
	for _, text := range texts {
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, kittui.Escape(text), width)...)
	}
	return lines
}
