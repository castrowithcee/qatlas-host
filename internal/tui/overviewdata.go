package tui

import (
	"slices"
	"strconv"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// overviewRuns is the most runs the overview lists.
const overviewRuns = 5

// ovCard is a value of the overview and the area it opens.
type ovCard struct {
	key   string
	title string
	value string
	note  string
	tone  kittui.TextStyle // of the value; StyleText draws it highlighted, as any card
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
	case r.limitNear > 0 && r.limitNear == r.warnings:
		return textOvReasonLimitNear, true
	case r.warnings > 0:
		return textOvReasonWarnings, true
	case len(r.blocked) > 0:
		return textOvReasonBlockedPort, true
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
		case stateStopped, stateStoppedOutside:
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

// overviewData groups what the overview shows by area, in the order of the areas. A section is built by its area and
// is left out when the area has nothing to show; another area joins by adding its builder to the list.
func (m *Model) overviewData() ovData {
	var rows []stackRow
	read := m.stackDataRead()
	if read {
		rows = buildRows(m.snap)
	}
	var d ovData
	for _, build := range []func(rows []stackRow, read bool) (ovSection, bool){m.hostSection, m.securitySection, m.monitoringSection, m.netShowSection, m.deploymentSection} {
		if s, ok := build(rows, read); ok {
			d.sections = append(d.sections, s)
		}
	}
	return d
}

func (m *Model) count(ok bool, n int) string {
	if !ok {
		return m.text.Lookup(textNoValue)
	}
	return strconv.Itoa(n)
}

// hostSection is the host service, the open proposals of the host, what needs attention on the host and the
// changes that wait for a confirmation.
func (m *Model) hostSection(_ []stackRow, _ bool) (ovSection, bool) {
	t := m.text
	word, tone := m.hostServiceWord()
	var lines []ovLine
	if d := m.free.display; d.known && d.info.Name != "" {
		lines = append(lines, ovLine{key: "host:name", label: t.Lookup(textOvDisplayName), word: kittui.Escape(d.info.Name), tone: kittui.StyleText, area: areaPlatform})
	}
	lines = append(lines, ovLine{key: "svc:host", label: t.Lookup(textOvServiceHost), word: t.Lookup(word), tone: tone, area: areaSystem})
	prop := ovLine{key: "host:proposals", label: t.Lookup(textOvCardProposals), word: t.Lookup(textNoValue), tone: kittui.StyleHint, area: areaInbox}
	if hp := &m.sys.prop; hp.read && hp.err == nil {
		n := openProposals(hp.items)
		prop.word = strconv.Itoa(n)
		if n > 0 {
			prop.tone = kittui.StyleWarn
		}
	}
	s := ovSection{area: areaHost, title: textAreaHost}
	if r := m.revertLines(); len(r) > 0 {
		s.groups = append(s.groups, ovGroup{rank: rankRevert, kind: ovRevert, title: textRevertTitle, lines: r})
	}
	if r := m.unfinishedLines(); len(r) > 0 {
		s.groups = append(s.groups, ovGroup{rank: rankRevert, kind: ovRevert, title: textUnfinishedTitle, lines: r})
	}
	if r := m.restoreLines(); len(r) > 0 {
		s.groups = append(s.groups, ovGroup{rank: rankRevert, kind: ovLines, lines: r})
	}
	s.groups = append(s.groups, ovGroup{rank: rankCards, kind: ovLines, lines: append(lines, prop)})
	if h := m.hostHints(); len(h) > 0 {
		s.groups = append(s.groups, ovGroup{rank: rankAttention, kind: ovLines, title: textOvTitleAttention, lines: h})
	}
	return s, true
}

// monitoringSection is the load of the host. Its area has no page yet, so nothing in it opens anything.
func (m *Model) monitoringSection(_ []stackRow, _ bool) (ovSection, bool) {
	return ovSection{title: textOvAreaMonitoring, groups: []ovGroup{{rank: rankUsage, kind: ovUsage}}}, true
}

// deploymentSection is the stacks, the containers, the deploy services, what needs attention and the runs. It is
// left out while Deployment is switched off.
func (m *Model) deploymentSection(rows []stackRow, read bool) (ovSection, bool) {
	if !m.deployShown() {
		return ovSection{}, false
	}
	return ovSection{area: areaDeployment, title: textAreaDeployment, groups: []ovGroup{
		{rank: rankCards, kind: ovCards, cards: m.overviewCards(rows, read)},
		{rank: rankServices, kind: ovLines, title: textOvTitleServices, lines: m.overviewServices()},
		{rank: rankAttention, kind: ovLines, title: textOvTitleAttention, empty: textOvNoAttention, lines: m.deployHints(rows)},
		{rank: rankRuns, kind: ovLines, title: textOvTitleRuns, empty: textOvNoRuns, lines: m.overviewRunLines()},
	}}, true
}

func (m *Model) overviewCards(rows []stackRow, read bool) []ovCard {
	count := m.count
	running, stopped, paused, updates := stackCounts(rows)
	issues := 0
	for _, r := range rows {
		if _, ok := stackAttention(r); ok {
			issues++
		} else if _, ok := stackWarning(r); ok {
			issues++
		}
	}
	proposals := 0
	if m.prop.loaded && m.prop.err == nil {
		proposals = openProposals(m.prop.list)
	}
	card := func(key string, title kittui.TextID, value string, area kittui.AreaID) ovCard {
		return ovCard{key: key, title: m.text.Lookup(title), value: value, area: area}
	}
	return []ovCard{
		card("running", textOvCardRunning, count(read, running), areaStacks),
		card("stopped", textOvCardStopped, count(read, stopped), areaStacks),
		card("paused", textOvCardPaused, count(read, paused), areaStacks),
		card("findings", textOvCardFindings, count(read, issues), areaStacks),
		card("updates", textOvCardUpdates, count(read, updates), areaStacks),
		card("unhealthy", textOvCardUnhealthy, count(m.ct.loaded, m.unhealthyContainers()), areaContainers),
		card("proposals", textOvCardProposals, count(m.prop.loaded && m.prop.err == nil, proposals), areaInbox),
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

// overviewServices is a line per deploy service.
func (m *Model) overviewServices() []ovLine {
	t := m.text
	engines := m.engines()
	if len(engines) == 0 {
		engines = []string{""}
	}
	var out []ovLine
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

// hostHints lists what needs attention on the host: a restart of the host first, then the failed system services and
// the processes the kernel ended.
func (m *Model) hostHints() []ovLine {
	var out []ovLine
	if h, ok := m.rebootHint(); ok {
		out = append(out, h)
	}
	return append(append(out, m.alertHints()...), m.profileHint()...)
}

// deployHints lists what needs attention in Deployment: a missing or silent deploy service, the new stacks that wait for
// a decision and the stacks that need it.
func (m *Model) deployHints(rows []stackRow) []ovLine {
	t := m.text
	var out []ovLine
	if m.notSetUp || m.down != downNone {
		word := textOvStateMissing
		if m.down != downNone {
			word = textOvStateUnreachable
		}
		out = append(out, ovLine{key: "hint:deploy", label: t.Lookup(textOvServiceDeploy), word: t.Lookup(word),
			tone: kittui.StyleFail, area: areaStacks})
	}
	out = append(out, m.heldHints()...)
	multi := m.multiEngine()
	for _, r := range rows {
		if reason, ok := stackAttention(r); ok {
			out = append(out, ovLine{key: "hint:" + r.engine + "/" + r.name, label: stackLabel(multi, r.engine, r.name), word: m.attentionWord(r, reason),
				tone: kittui.StyleFail, stack: stackRef{r.engine, r.name}, area: areaStacks})
		}
	}
	// Warnings follow the errors; the glyph and the word keep them readable without colour.
	for _, r := range rows {
		if _, bad := stackAttention(r); bad {
			continue
		}
		if reason, ok := stackWarning(r); ok {
			out = append(out, ovLine{key: "hint:" + r.engine + "/" + r.name, label: stackLabel(multi, r.engine, r.name), word: m.styles.Glyph(kittui.GlyphWarning) + " " + m.warningWord(r, reason),
				tone: kittui.StyleWarn, stack: stackRef{r.engine, r.name}, area: areaStacks})
		}
	}
	return append(out, m.outsideHints(rows)...)
}

// stackLabel is the name of a stack, with its engine where the host has several.
func stackLabel(multi bool, engine, name string) string {
	if multi && engine != "" {
		return kittui.Escape(name) + " (" + kittui.Escape(engine) + ")"
	}
	return kittui.Escape(name)
}

// overviewRunLines are the newest runs, the running ones first.
func (m *Model) overviewRunLines() []ovLine {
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
	multi := m.multiEngine()
	for _, r := range runs[:min(len(runs), overviewRuns)] {
		word, tone := m.runResult(r)
		started := m.text.Lookup(textNoValue)
		if !r.started.IsZero() {
			started = r.started.In(m.loc).Format(lastRunLayout)
		}
		out = append(out, ovLine{key: "run:" + r.engine + "/" + r.id, label: stackLabel(multi, r.engine, r.stack), mid: started, word: word,
			tone: tone, stack: stackRef{r.engine, r.stack}, area: areaRuns})
	}
	return out
}

// securitySection is the open suspicions and findings of the security watch, and a card per urgency with the number of
// open findings of the assessment, with a line that says so while the checks that need root did not run. It is left out
// while neither has anything to show. The cards and that line open the Assessment page.
func (m *Model) securitySection(_ []stackRow, _ bool) (ovSection, bool) {
	a := &m.sec.as
	s := ovSection{area: areaSecurity, title: textAreaSecurity}
	if l := m.securityWatchLines(); len(l) > 0 {
		s.groups = append(s.groups, ovGroup{rank: rankRevert, kind: ovLines, lines: l})
	}
	if !a.read {
		return s, len(s.groups) > 0
	}
	t, o := m.text, a.rep.Open
	card := func(key string, title kittui.TextID, n int, tone kittui.TextStyle) ovCard {
		if n == 0 {
			tone = kittui.StyleText
		}
		return ovCard{key: key, title: t.Lookup(title), value: strconv.Itoa(n), tone: tone, area: areaSecurity}
	}
	s.groups = append(s.groups, ovGroup{rank: rankCards, kind: ovCards, cards: []ovCard{
		card("sec:critical", textOvAsCritical, o.Critical, kittui.StyleFail), card("sec:important", textOvAsImportant, o.Important, kittui.StyleWarn),
		card("sec:note", textOvAsNote, o.Note, kittui.StyleText)}})
	if !a.rep.CheckedWithRoot {
		s.groups = append(s.groups, ovGroup{rank: rankCards, kind: ovLines, lines: []ovLine{{key: "sec:root", label: t.Lookup(textOvAsNotChecked),
			word: m.styles.Glyph(kittui.GlyphWarning) + " " + t.Lookup(textOvAsRootHint), tone: kittui.StyleWarn, area: areaSecurity}}})
	}
	return s, true
}
