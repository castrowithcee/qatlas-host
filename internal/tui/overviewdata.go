package tui

import (
	"slices"
	"strconv"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// overviewRuns is the most runs the overview lists.
const overviewRuns = 5

// ovCard is a count of the overview and the area it opens.
type ovCard struct {
	key   string
	title kittui.TextID
	value string
	area  kittui.AreaID
}

// ovLine is a selectable line of the overview with a word at its end: a service with its state, a stack that needs
// attention with its reason or a run with its result. A line with a stack opens its detail, else the area.
type ovLine struct {
	key   string
	label string
	mid   string // the start of a run
	word  string
	tone  kittui.TextStyle
	stack stackRef
	area  kittui.AreaID
}

// ovData is what the overview shows of the data the other areas read.
type ovData struct {
	cards    []ovCard
	services []ovLine
	hints    []ovLine
	reverts  []ovLine
	runs     []ovLine
}

// stackAttention is why a stack needs attention, in one word; false when it does not.
func stackAttention(r stackRow) (kittui.TextID, bool) {
	switch {
	case r.state == stateRollbackPause:
		return textOvReasonRollback, true
	case r.state == stateFailed:
		return textOvReasonFailed, true
	case r.state == stateNeedsDirs:
		return textOvReasonData, true
	case r.state == stateUnreadable:
		return textOvReasonUnreadable, true
	case r.state == stateContainerFailed:
		return textOvReasonContainer, true
	case r.state == stateRepairHalted:
		return textOvReasonHalted, true
	case r.errors > 0:
		return textOvReasonFindings, true
	}
	return "", false
}

// stackWarning is why a stack that has no error still deserves a look, in one word: check warnings, uncommitted
// changes or a last run that did not become ready; false when it has none.
func stackWarning(r stackRow) (kittui.TextID, bool) {
	switch {
	case r.warnings > 0:
		return textOvReasonWarnings, true
	case r.uncommitted:
		return textOvReasonUncommitted, true
	case r.lastResult == "not-ready":
		return textOvReasonNotReady, true
	}
	return "", false
}

// stackCounts counts the stacks by state. A stack with a finding stays in the count of its state as well.
func stackCounts(rows []stackRow) (running, stopped, paused, updates int) {
	for _, r := range rows {
		switch r.state {
		case stateStopped:
			stopped++
		case statePaused, stateRollbackPause:
			paused++
		case stateRemoved, stateNotDeployed, stateUnreadable, stateContainerFailed, stateRepairHalted:
		default:
			running++
		}
		if r.avail == availUpdate || r.avail == availMajor {
			updates++
		}
	}
	return running, stopped, paused, updates
}

// stackDataRead tells whether the stacks of the deploy service were read.
func (m *Model) stackDataRead() bool { return m.loaded && !m.notSetUp && m.down == downNone }

// unhealthyContainers counts the containers that are unhealthy or restart.
func (m *Model) unhealthyContainers() int {
	n := 0
	for _, g := range m.ct.groups {
		for _, c := range g.Containers {
			if c.State == control.ContainerUnhealthy || c.State == control.ContainerRestarting {
				n++
			}
		}
	}
	return n
}

// openProposalCount counts the open proposals of both services; ok is false when neither could be read.
func (m *Model) openProposalCount() (n int, ok bool) {
	if m.prop.loaded && m.prop.err == nil {
		n, ok = openProposals(m.prop.list), true
	}
	if hp := &m.sys.prop; hp.read && hp.err == nil {
		n, ok = n+openProposals(hp.items), true
	}
	return n, ok
}

func (m *Model) overviewData() ovData {
	var d ovData
	var rows []stackRow
	read := m.stackDataRead()
	if read {
		rows = buildRows(m.snap)
	}
	d.cards = m.overviewCards(rows, read)
	d.services = m.overviewServices()
	d.hints = m.overviewHints(rows)
	d.runs = m.overviewRunLines()
	d.reverts = m.revertLines()
	return d
}

func (m *Model) overviewCards(rows []stackRow, read bool) []ovCard {
	count := func(ok bool, n int) string {
		if !ok {
			return m.text.Lookup(textNoValue)
		}
		return strconv.Itoa(n)
	}
	running, stopped, paused, updates := stackCounts(rows)
	issues := 0
	for _, r := range rows {
		if _, ok := stackAttention(r); ok {
			issues++
		} else if _, ok := stackWarning(r); ok {
			issues++
		}
	}
	proposals, propsRead := m.openProposalCount()
	// Open proposals of the host service only, or all while Deployment is hidden, are in System, not in Proposals.
	propArea := areaProposals
	if hp := &m.sys.prop; !m.deployShown() || openProposals(m.prop.list) == 0 && hp.read && hp.err == nil && openProposals(hp.items) > 0 {
		propArea = areaSystem
	}
	if !m.deployShown() {
		return []ovCard{{"proposals", textOvCardProposals, count(propsRead, proposals), propArea}}
	}
	return []ovCard{
		{"running", textOvCardRunning, count(read, running), areaStacks},
		{"stopped", textOvCardStopped, count(read, stopped), areaStacks},
		{"paused", textOvCardPaused, count(read, paused), areaStacks},
		{"findings", textOvCardFindings, count(read, issues), areaStacks},
		{"updates", textOvCardUpdates, count(read, updates), areaStacks},
		{"unhealthy", textOvCardUnhealthy, count(m.ct.loaded, m.unhealthyContainers()), areaContainers},
		{"proposals", textOvCardProposals, count(propsRead, proposals), propArea},
	}
}

// hostServiceWord is the state of the host service as far as the interface has seen it.
func (m *Model) hostServiceWord() (kittui.TextID, kittui.TextStyle) {
	u := &m.ov.usage
	hp := &m.sys.prop
	switch {
	case u.err != nil:
		return textOvStateUnreachable, kittui.StyleFail
	case u.cur != nil:
		return textOvStateReachable, kittui.StyleOK
	case m.usageSrc == nil && hp.read && hp.err == nil:
		return textOvStateReachable, kittui.StyleOK
	case m.usageSrc == nil && hp.read && hp.err != errNoHostProposals:
		return textOvStateUnreachable, kittui.StyleFail
	}
	return textNoValue, kittui.StyleHint
}

// deployServiceWord is the state of the deploy service of one engine; engine is empty for a host with one.
func (m *Model) deployServiceWord(engine string) (kittui.TextID, kittui.TextStyle) {
	switch {
	case m.notSetUp:
		return textOvStateMissing, kittui.StyleWarn
	case m.down != downNone:
		return textOvStateUnreachable, kittui.StyleFail
	case !m.loaded:
		return textNoValue, kittui.StyleHint
	case slices.ContainsFunc(m.notChecked(), func(n control.EngineNotChecked) bool { return n.Engine == engine }):
		return textOvStateUnreachable, kittui.StyleFail
	}
	return textOvStateReachable, kittui.StyleOK
}

func (m *Model) overviewServices() []ovLine {
	t := m.text
	word, tone := m.hostServiceWord()
	out := []ovLine{{key: "svc:host", label: t.Lookup(textOvServiceHost), word: t.Lookup(word), tone: tone, area: areaSystem}}
	if !m.deployShown() {
		// The line is the way back: it opens Settings, where the switch is.
		return append(out, ovLine{key: "svc:deploy:", label: t.Lookup(textOvServiceDeploy), word: t.Lookup(textOvDeploymentOff),
			tone: kittui.StyleHint, area: areaSettings})
	}
	engines := m.engines()
	if len(engines) == 0 {
		engines = []string{""}
	}
	for _, e := range engines {
		label := t.Lookup(textOvServiceDeploy)
		if e != "" && len(engines) > 1 {
			label += " " + kittui.Escape(e)
		}
		word, tone := m.deployServiceWord(e)
		out = append(out, ovLine{key: "svc:deploy:" + e, label: label, word: t.Lookup(word), tone: tone, area: areaStacks})
	}
	return out
}

// overviewHints lists what needs attention: a restart of the host first, then a missing or silent deploy service
// and the stacks that need it.
func (m *Model) overviewHints(rows []stackRow) []ovLine {
	t := m.text
	var out []ovLine
	// The restart of the host is no matter of Deployment, so it comes before the check of it.
	if h, ok := m.rebootHint(); ok {
		out = append(out, h)
	}
	out = append(out, m.alertHints()...)
	if !m.deployShown() {
		return out
	}
	if m.notSetUp || m.down != downNone {
		word := textOvStateMissing
		if m.down != downNone {
			word = textOvStateUnreachable
		}
		out = append(out, ovLine{key: "hint:deploy", label: t.Lookup(textOvServiceDeploy), word: t.Lookup(word),
			tone: kittui.StyleFail, area: areaStacks})
	}
	for _, r := range rows {
		if reason, ok := stackAttention(r); ok {
			out = append(out, ovLine{key: "hint:" + r.engine + "/" + r.name, label: m.stackLabel(r.engine, r.name), word: t.Lookup(reason),
				tone: kittui.StyleFail, stack: stackRef{r.engine, r.name}, area: areaStacks})
		}
	}
	// Warnings follow the errors; the glyph and the word keep them readable without colour.
	for _, r := range rows {
		if _, bad := stackAttention(r); bad {
			continue
		}
		if reason, ok := stackWarning(r); ok {
			out = append(out, ovLine{key: "hint:" + r.engine + "/" + r.name, label: m.stackLabel(r.engine, r.name), word: m.styles.Glyph(kittui.GlyphWarning) + " " + t.Lookup(reason),
				tone: kittui.StyleWarn, stack: stackRef{r.engine, r.name}, area: areaStacks})
		}
	}
	return out
}

// stackLabel is the name of a stack, with its engine where the host has several.
func (m *Model) stackLabel(engine, name string) string {
	if m.multiEngine() && engine != "" {
		return kittui.Escape(name) + " (" + kittui.Escape(engine) + ")"
	}
	return kittui.Escape(name)
}

// overviewRunLines are the newest runs, the running ones first.
func (m *Model) overviewRunLines() []ovLine {
	if !m.deployShown() {
		return nil
	}
	runs := slices.Clone(m.runData)
	slices.SortStableFunc(runs, func(a, b runRow) int {
		switch {
		case a.active && !b.active:
			return -1
		case b.active && !a.active:
			return 1
		}
		return 0
	})
	var out []ovLine
	for _, r := range runs[:min(len(runs), overviewRuns)] {
		word, tone := m.runResult(r)
		started := m.text.Lookup(textNoValue)
		if !r.started.IsZero() {
			started = r.started.In(m.loc).Format(lastRunLayout)
		}
		out = append(out, ovLine{key: "run:" + r.engine + "/" + r.id, label: m.stackLabel(r.engine, r.stack), mid: started, word: word,
			tone: tone, stack: stackRef{r.engine, r.stack}, area: areaRuns})
	}
	return out
}
