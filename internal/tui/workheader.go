package tui

import (
	"fmt"
	"slices"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The running work of the header: what the interface itself does and every run and maintenance window the
// status names, whoever started it. It takes no room while nothing runs.
const (
	// pulseEvery steps the wait indicator and the running times.
	pulseEvery = time.Second
	// fastRefresh is how often the status is read while work runs; the service logs every request, so only then.
	fastRefresh = 5 * time.Second
	// endShown is how long the header shows how a work ended.
	endShown = 10 * time.Second
)

// windowRef stands for the work of the maintenance window among the runs.
var windowRef = stackRef{name: "\x00window"}

// hostWork is the state of the header's running work.
type hostWork struct {
	// armed is set while a pulse is under way, so there is never more than one.
	armed bool
	step  int
	// read is when the status was read last.
	read time.Time
	// own are the runs of the sequence of the interface; they show as its action, not as runs of their own.
	own  map[stackRef]bool
	ends []workEnd
}

// workItem is one work under way: what it does on which target, since when (zero where unknown).
type workItem struct {
	label string
	start time.Time
	// ref is the stack of a host work, one entry per stack whatever it does; run is the run it names, if any.
	ref stackRef
	run string
	// update marks a work with a progress view: an update, or a commit of chosen changes.
	update bool
}

// workEnd is how a work ended, shown until a moment.
type workEnd struct {
	text  string
	kind  kittui.StatusKind
	until time.Time
}

// pulseMsg is the timer of the header's running work.
type pulseMsg struct{}

func (pulseMsg) step(m *Model) tea.Cmd {
	w := &m.hw
	w.armed = false
	w.step++
	now := m.now()
	w.ends = slices.DeleteFunc(w.ends, func(e workEnd) bool { return !now.Before(e.until) })
	if len(m.workItems()) == 0 || m.pushing() || m.notSetUp || m.run != nil && m.run.sudo || now.Sub(w.read) < fastRefresh {
		return nil
	}
	w.read = now
	return m.reload()
}

// pulseCmd arms the pulse while work runs or an end is shown; it returns nil otherwise.
func (m *Model) pulseCmd() tea.Cmd {
	if m.hw.armed || len(m.hw.ends) == 0 && len(m.workItems()) == 0 {
		return nil
	}
	m.hw.armed = true
	return m.pulse(pulseEvery, func(time.Time) tea.Msg { return pulseMsg{} })
}

// workItems is the work under way: the action of the interface first, then the runs and the window.
func (m *Model) workItems() []workItem {
	var items []workItem
	if r := m.run; r != nil && m.deployShown() {
		items = append(items, workItem{label: m.runLabel(r, true), start: r.started, update: r.plan.kind == kindUpdate && !r.container})
	}
	if r := &m.chg.ro; r.running && m.deployShown() {
		items = append(items, workItem{label: m.rolloutLabel(), start: r.started, update: true})
	}
	if w := m.set.work; w.on {
		items = append(items, workItem{label: m.workLabel(w), start: w.start})
	} else if m.set.busy || m.sys.busy && !m.chg.ro.running {
		items = append(items, workItem{label: m.text.Lookup(textWorkGeneric)})
	}
	return append(items, m.hostItems()...)
}

// hostItems are the work the status names per stack, but that of the interface's own sequence, and the window. A
// run shows as a run; work without a run shows by its word. The kind comes from the field alone.
func (m *Model) hostItems() []workItem {
	var items []workItem
	if !m.deployShown() {
		// The runs of stacks and the window belong to Deployment and lead into areas that are hidden.
		return nil
	}
	for _, st := range m.snap.status.Engine.Stacks {
		ref := stackRef{st.Engine, st.Name}
		if st.ActiveRun == "" && st.Busy == "" || m.hw.own[ref] || m.ownStack(st.Engine, st.Name) {
			continue
		}
		if st.ActiveRun == "" {
			items = append(items, workItem{label: m.text.Lookup(textWorkAction, upperFirst(st.Busy), st.Name), ref: ref})
			continue
		}
		started, _ := time.Parse(runIDLayout, st.ActiveRun[:min(len(st.ActiveRun), len(runIDLayout))])
		items = append(items, workItem{label: m.text.Lookup(textWorkRun, st.Name), start: started, ref: ref, run: st.ActiveRun})
	}
	if w := m.snap.status.Window; w != nil && w.Running {
		items = append(items, workItem{label: m.windowWorkLabel(w.WaitingFor), start: w.LastRun, ref: windowRef})
	}
	return items
}

// windowWorkLabel names the work of the maintenance window and, while it waits for its turn among the heavy tasks of
// the host, what it waits for. An unknown kind counts as other.
func (m *Model) windowWorkLabel(waiting string) string {
	kinds := map[string]kittui.TextID{"window": textHeavyWindow, "backup": textHeavyBackup, "host-update": textHeavyUpdate, "report": textHeavyReport}
	switch kind, ok := kinds[waiting]; {
	case waiting == "":
		return m.text.Lookup(textWorkWindow)
	case ok:
		return m.text.Lookup(textWorkWindowWait, m.text.Lookup(kind))
	default:
		return m.text.Lookup(textWorkWindowWait, m.text.Lookup(textHeavyOther))
	}
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// ownStack reports whether the stack belongs to the sequence of the interface under way. A read that answers after
// the sequence moved on still shows the run of a stack it worked on, so every stack of the plan counts.
func (m *Model) ownStack(engine, name string) bool {
	if m.chg.ro.owns(engine, name) {
		return true
	}
	r := m.run
	if r == nil || r.container {
		return false
	}
	for i, stack := range r.plan.stacks {
		if stack == name && inEngine(engine, r.plan.engineAt(i)) {
			return true
		}
	}
	return false
}

// runLabel names the action of a sequence: its word and the stack it works on, or every stack once it ended.
func (m *Model) runLabel(r *running, now bool) string {
	t := m.text
	word := []rune(t.Lookup(kindTexts[r.plan.kind].word))
	word[0] = unicode.ToUpper(word[0])
	switch {
	case r.plan.kind == kindCheckAll:
		return string(word)
	case len(r.plan.stacks) == 1 || !now:
		return t.Lookup(textWorkAction, string(word), m.subject(r.plan))
	}
	n := min(len(r.outcomes)+1, r.plan.steps())
	return t.Lookup(textBusyRun, string(word), n, r.plan.steps(), r.plan.stacks[n-1])
}

// noteHostEnds takes a refresh: it remembers the runs of the own sequence and shows how each work that was
// running before ended.
func (m *Model) noteHostEnds(before []workItem) {
	w := &m.hw
	w.read = m.now()
	active := map[stackRef]bool{}
	for _, st := range m.snap.status.Engine.Stacks {
		if st.ActiveRun == "" && st.Busy == "" {
			continue
		}
		ref := stackRef{st.Engine, st.Name}
		active[ref] = true
		if m.ownStack(st.Engine, st.Name) {
			if w.own == nil {
				w.own = map[stackRef]bool{}
			}
			w.own[ref] = true
		}
	}
	still := m.hostItems()
	for _, it := range before {
		if !w.own[it.ref] && !slices.ContainsFunc(still, func(n workItem) bool { return n.ref == it.ref }) {
			m.addEnd(it.label, m.runVerdict(it))
		}
	}
	for ref := range w.own {
		if !active[ref] {
			delete(w.own, ref)
		}
	}
}

// runVerdict is the result the run record read with the status names; without one the work just ended.
func (m *Model) runVerdict(it workItem) kittui.StatusKind {
	for _, r := range m.snap.runs.Runs {
		if it.run == "" || r.ID != it.run || r.Engine != it.ref.engine {
			continue
		}
		switch r.Result {
		case "succeeded":
			return kittui.StatusOK
		case "not-ready":
			return kittui.StatusWarn
		case "failed", "rolled-back", "rollback-failed":
			return kittui.StatusFail
		}
	}
	return ""
}

// ownEnded shows how the sequence of the interface ended.
func (m *Model) ownEnded(r *running) {
	ok, failed := countOutcomes(r.outcomes)
	kind := kittui.StatusOK
	switch {
	case failed > 0:
		kind = kittui.StatusFail
	case ok < len(r.outcomes):
		kind = kittui.StatusWarn
	}
	m.addEnd(m.runLabel(r, false), kind)
}

func (m *Model) addEnd(label string, kind kittui.StatusKind) {
	m.hw.ends = append(m.hw.ends, workEnd{text: m.text.Lookup(textWorkEnd, label, m.text.Lookup(verdictTexts[kind])),
		kind: kind, until: m.now().Add(endShown)})
}

// verdictTexts are the words of each way a work ends; they carry it without colour.
var verdictTexts = map[kittui.StatusKind]kittui.TextID{
	kittui.StatusOK: textWorkOK, kittui.StatusWarn: textWorkNotReady, kittui.StatusFail: textWorkFailed, "": textWorkEnded,
}

// workMarks are the marks of the header: the running work, counted, and the end shown last. Both open the list.
func (m *Model) workMarks() []kittui.StatusMark {
	var marks []kittui.StatusMark
	if items := m.workItems(); len(items) > 0 {
		full, short := m.itemText(items[0]), items[0].label
		if more := len(items) - 1; more > 0 {
			full, short = fmt.Sprintf("%s +%d", full, more), fmt.Sprintf("%s +%d", short, more)
		}
		marks = append(marks, kittui.StatusMark{Kind: kittui.StatusBusy, Text: full,
			Short: []string{short, m.text.Lookup(textWorkCount, len(items))}, Rank: kittui.MarkAlways,
			Spin: true, Step: m.hw.step, Action: actWork})
	}
	if n := len(m.hw.ends); n > 0 {
		e := m.hw.ends[n-1]
		text := e.text
		if n > 1 {
			text = fmt.Sprintf("%s +%d", text, n-1)
		}
		marks = append(marks, kittui.StatusMark{Kind: e.kind, Text: text, Rank: kittui.MarkBeforeBack, Action: actWork})
	}
	return marks
}

// itemText is the label of a work with its running time where that is known.
func (m *Model) itemText(it workItem) string {
	if it.start.IsZero() {
		return it.label
	}
	return it.label + " " + clockText(m.now().Sub(it.start))
}

// clockText is a running time as m:ss, or h:mm:ss from an hour on.
func clockText(d time.Duration) string {
	s := max(int(d/time.Second), 0)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// workKey opens the list of the running work for its key, on every screen without a question, the help or a
// form that takes every key.
func (m *Model) workKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if id, ok := m.pageKeys().Match(msg, m.input()); !ok || id != actWork || m.modal != nil || m.helpOpen ||
		m.area == areaRuns && m.log.open && m.log.view.FilterOpen() {
		return nil, false
	}
	m.notice, m.result, m.keep = "", "", ""
	return m.openWorkList(), true
}

// openWorkList shows every work under way with its running time and the ends still shown; an update and a
// commit of the interface offer their progress view.
func (m *Model) openWorkList() tea.Cmd {
	t := m.text
	items := m.workItems()
	var lines []kittui.DialogLine
	update := false
	for _, it := range items {
		lines = append(lines, kittui.DialogLine{Text: m.itemText(it)})
		update = update || it.update
	}
	for _, e := range slices.Backward(m.hw.ends) {
		lines = append(lines, kittui.DialogLine{Text: e.text, Style: endStyles[e.kind]})
	}
	if len(lines) == 0 {
		m.result = t.Lookup(textWorkNone)
		return nil
	}
	answers := []kittui.Answer{{Action: actNo, Label: textAnswerClose}}
	if update {
		answers = append(answers, kittui.Answer{Action: actShowLog, Label: textAnswerProgress})
	}
	dialog, err := newDialog(kittui.DialogSpec{Title: textTitleWork, Question: t.Lookup(textWorkCount, len(items)),
		Notice: true, Details: lines, Answers: answers, Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}}, m.pageKeys(), t)
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return nil
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleWork), dialog: dialog,
		on: map[kittui.ActionID]func() tea.Cmd{actShowLog: m.showProgress}}
	return nil
}

var endStyles = map[kittui.StatusKind]kittui.TextStyle{kittui.StatusWarn: kittui.StyleWarn, kittui.StatusFail: kittui.StyleFail, "": kittui.StyleHint}

// showProgress opens the progress view of the update under way in Stacks, or of the commit under way in Changes.
func (m *Model) showProgress() tea.Cmd {
	if m.chg.ro.running {
		cmd := m.showTab(areaDeployment, kittui.TabID(areaChanges), false)
		m.chg.ro.open = true
		return cmd
	}
	cmd := m.enter(areaStacks)
	m.sf.progress.open = true
	return cmd
}

func workKeys() []kittui.Action {
	return []kittui.Action{act(actWork, kittui.LevelGlobal, textKeyWork, "f3")}
}
