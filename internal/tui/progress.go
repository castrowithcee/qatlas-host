package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The progress of an update in the Stacks area. The service answers an update only when its last step is done, so
// the view follows what it can read meanwhile: the run the status names as active for the stack, and the log of
// each run of the stack, read again every logInterval. An update over several major versions makes one run per
// version; each appears as the status names it, and the answer of the stack names every one of them at the end.

// updateProgress is the view of the update started last. It lives from the confirmation to the next update; open
// is set while the person has not closed it.
type updateProgress struct {
	open bool
	// gen is the gen of the sequence the view belongs to.
	gen  int
	plan plan
	// runs holds the runs of each stack of the plan, in the order they started.
	runs [][]progressRun
	// outcomes are the answers of the stacks once the update ended; while it runs they are those of the sequence.
	outcomes []outcome
	logTail
	err error
	// busy is set while a read is under way, pending while the timer of the next read runs.
	busy, pending bool
}

// logTail is the log of one run below a progress: shown is the run whose log the view holds, consumed the part of that
// log it holds, complete lines only while the run is active.
type logTail struct {
	view     *kittui.LogView
	shown    runRef
	consumed string
}

// newLogTail returns an empty log view with the keys of the page.
func (m *Model) newLogTail() (logTail, error) {
	keys := logKeys()
	// The view follows one run; a period would only hide its lines.
	keys.Filter = ""
	view, err := kittui.NewLogView(kittui.LogViewSpec{Lines: logBufferLines, Keys: keys, Now: m.now}, m.pageKeys(), m.text)
	return logTail{view: view}, err
}

// follow shows the log of run; when that is another run than before, the view starts over with it.
func (l *logTail) follow(run runRef) {
	if run.id != l.shown.id {
		l.view.Clear()
		l.shown, l.consumed = run, ""
	}
}

// feed hands the view what is new in the log of the run it shows; live keeps a line still being written out.
func (l *logTail) feed(m *Model, text string, live bool) {
	text = completeLines(text, live)
	if !strings.HasPrefix(text, l.consumed) {
		// The log was rewritten; start over rather than guess what is new.
		l.view.Clear()
		l.consumed = ""
	}
	if delta := text[len(l.consumed):]; delta != "" {
		l.consumed = text
		l.view.Append(m.logLines(delta)...)
	}
}

// progressRun is one run of an update as its log tells it.
type progressRun struct {
	id string
	// final is set once the log was read after the run ended: nothing more comes. answered is set once the stack
	// answered, which it does only after its last run ended.
	final, answered bool
	// change is the version change the first line of the log names.
	change string
	steps  []runStep
	// result is the result the last line names, ended its time; last is the time of the last line read.
	result      string
	ended, last time.Time
}

// runStep is a step line of a run log: the step lasts until the next one starts or the run ends.
type runStep struct {
	name  string
	start time.Time
}

// progressMsg is the timer of the next read when tick is set, else the answer of a read.
type progressMsg struct {
	gen  int
	tick bool
	read progressRead
	err  error
}

// progressRead is what one read found: the active run of each stack it asked about, by the index in the plan, the
// runs whose log it asked for and the log of each it could read.
type progressRead struct {
	active map[int]string
	asked  map[string]bool
	logs   map[string]string
}

// progressWatch is a stack whose runs a read asks for.
type progressWatch struct {
	index         int
	stack, engine string
	ctx           context.Context
	runs          []string
}

// startProgress opens the progress view for the sequence just started when it is an update, and reads at once.
func (m *Model) startProgress() tea.Cmd {
	r := m.run
	if r == nil || r.plan.kind != kindUpdate {
		return nil
	}
	tail, err := m.newLogTail()
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	m.sf.progress = updateProgress{open: true, gen: r.gen, plan: r.plan, runs: make([][]progressRun, len(r.plan.stacks)), logTail: tail}
	m.setZone(kittui.ZoneRows)
	return m.readProgress()
}

// progressRunning is the sequence of the update the view belongs to while it runs, nil once it ended.
func (m *Model) progressRunning() *running {
	if r := m.run; r != nil && r.gen == m.sf.progress.gen && r.plan.kind == kindUpdate && m.sf.progress.view != nil {
		return r
	}
	return nil
}

// progressOutcomes are the answers of the stacks that have answered.
func (m *Model) progressOutcomes() []outcome {
	if r := m.progressRunning(); r != nil {
		return r.outcomes
	}
	return m.sf.progress.outcomes
}

// progressAt is the index of the stack the update works on, -1 once it ended.
func (m *Model) progressAt() int {
	if r := m.progressRunning(); r != nil && len(r.outcomes) < len(r.plan.stacks) {
		return len(r.outcomes)
	}
	return -1
}

// takeAnswerRuns puts the runs of each stack that answered in the order its answer names them; a run that started
// and ended between two reads is known only from there.
func (m *Model) takeAnswerRuns() {
	p := &m.sf.progress
	for i, o := range m.progressOutcomes() {
		if i >= len(p.runs) || len(o.runs) == 0 {
			continue
		}
		var ordered []progressRun
		for _, ref := range o.runs {
			if j := slices.IndexFunc(p.runs[i], func(r progressRun) bool { return r.id == ref.id }); j >= 0 {
				ordered = append(ordered, p.runs[i][j])
			} else {
				ordered = append(ordered, progressRun{id: ref.id})
			}
		}
		for _, r := range p.runs[i] {
			if !slices.ContainsFunc(ordered, func(o progressRun) bool { return o.id == r.id }) {
				ordered = append(ordered, r)
			}
		}
		for j := range ordered {
			ordered[j].answered = true
		}
		p.runs[i] = ordered
	}
}

// progressWatches are the stacks a read asks about: the one the update works on, and every stack with a run whose
// log may still grow.
func (m *Model) progressWatches() []progressWatch {
	p := &m.sf.progress
	var out []progressWatch
	for i, runs := range p.runs {
		w := progressWatch{index: i, stack: p.plan.stacks[i], engine: p.plan.engineAt(i), ctx: m.engineCtx(p.plan.engineAt(i))}
		for _, r := range runs {
			if !r.final {
				w.runs = append(w.runs, r.id)
			}
		}
		if len(w.runs) > 0 || i == m.progressAt() {
			out = append(out, w)
		}
	}
	return out
}

// readProgress reads the status and then the logs of the watched stacks. The status comes first: a run that is not
// active in it has written its last line before its log is read.
func (m *Model) readProgress() tea.Cmd {
	p := &m.sf.progress
	m.takeAnswerRuns()
	watches := m.progressWatches()
	if len(watches) == 0 {
		return nil
	}
	p.busy = true
	b, gen := m.backend, p.gen
	return func() tea.Msg {
		msg := progressMsg{gen: gen, read: progressRead{active: map[int]string{}, asked: map[string]bool{}, logs: map[string]string{}}}
		for _, w := range watches {
			st, err := b.Status(w.ctx)
			if err != nil {
				return progressMsg{gen: gen, err: err}
			}
			active := statusActiveRun(st, w.stack, w.engine)
			msg.read.active[w.index] = active
			ids := w.runs
			if active != "" && !slices.Contains(ids, active) {
				ids = append(ids, active)
			}
			for _, id := range ids {
				msg.read.asked[id] = true
				res, err := b.Log(w.ctx, id)
				if err != nil {
					msg.err = err
					continue
				}
				msg.read.logs[id] = res.Text
			}
		}
		return msg
	}
}

// statusActiveRun is the run the status names as active for the stack, empty when none is.
func statusActiveRun(st control.StatusResult, stack, engine string) string {
	for _, s := range st.Engine.Stacks {
		if s.Name == stack && inEngine(s.Engine, engine) && s.ActiveRun != "" {
			return s.ActiveRun
		}
	}
	return ""
}

// applyProgress takes the timer or a read of the progress view.
func (m *Model) applyProgress(msg progressMsg) tea.Cmd {
	p := &m.sf.progress
	if msg.gen != p.gen || p.view == nil {
		return nil
	}
	if msg.tick {
		p.pending = false
		if p.busy {
			return nil
		}
		return m.readProgress()
	}
	p.busy, p.err = false, msg.err
	if msg.read.active != nil {
		m.takeProgress(msg.read)
	}
	return m.followProgress()
}

// takeProgress adds the runs the status names and reads the logs into them. A run that is no longer active is final
// with this read, even when its log could not be read, so a lost log is not asked for again and again.
func (m *Model) takeProgress(read progressRead) {
	p := &m.sf.progress
	for i, active := range read.active {
		if active != "" && !slices.ContainsFunc(p.runs[i], func(r progressRun) bool { return r.id == active }) {
			p.runs[i] = append(p.runs[i], progressRun{id: active})
		}
		for j := range p.runs[i] {
			r := &p.runs[i][j]
			if r.final || !read.asked[r.id] {
				continue
			}
			r.final = r.id != active
			if text, ok := read.logs[r.id]; ok {
				r.parse(m, completeLines(text, r.live()))
			}
		}
	}
	m.feedProgress(read)
}

// completeLines is the text without a line still being written while the run is active.
func completeLines(text string, active bool) string {
	if active {
		return text[:strings.LastIndexByte(text, '\n')+1]
	}
	return text
}

// feedProgress hands the log of the latest run of the stack in front to the view; when that is another run than
// before, the view starts over with it.
func (m *Model) feedProgress(read progressRead) {
	p := &m.sf.progress
	i := m.progressFocus()
	if i < 0 || len(p.runs[i]) == 0 {
		return
	}
	r := p.runs[i][len(p.runs[i])-1]
	p.follow(runRef{id: r.id, stack: p.plan.stacks[i], engine: p.plan.engineAt(i)})
	if text, ok := read.logs[r.id]; ok {
		p.feed(m, text, r.live())
	}
}

// progressFocus is the index of the stack the view puts first: the one the update works on, once it ended the one
// whose log it shows, else the last one with a run; -1 when there is none.
func (m *Model) progressFocus() int {
	if i := m.progressAt(); i >= 0 {
		return i
	}
	p := &m.sf.progress
	for i, name := range p.plan.stacks {
		if p.shown.id != "" && name == p.shown.stack && p.plan.engineAt(i) == p.shown.engine {
			return i
		}
	}
	for i := len(p.runs) - 1; i >= 0; i-- {
		if len(p.runs[i]) > 0 {
			return i
		}
	}
	return -1
}

// followProgress arms the timer of the next read while the update runs or a log may still grow. It reads on with the
// view closed, so a run that starts meanwhile is not missed.
func (m *Model) followProgress() tea.Cmd {
	p := &m.sf.progress
	if p.view == nil || p.busy || p.pending {
		return nil
	}
	m.takeAnswerRuns()
	if !m.progressWanted() {
		return nil
	}
	p.pending = true
	gen := p.gen
	return m.after(logInterval, func(time.Time) tea.Msg { return progressMsg{gen: gen, tick: true} })
}

// progressWanted reports whether another read can find something new.
func (m *Model) progressWanted() bool {
	if m.progressRunning() != nil {
		return true
	}
	for _, runs := range m.sf.progress.runs {
		if slices.ContainsFunc(runs, func(r progressRun) bool { return !r.final }) {
			return true
		}
	}
	return false
}

// parse reads the step lines of the log of the run: the first one names the run and its version change, each
// further one starts a step; the result line ends the run.
func (r *progressRun) parse(m *Model, text string) {
	r.change, r.steps, r.result, r.ended, r.last = "", nil, "", time.Time{}, time.Time{}
	for _, raw := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		l := m.logLine(raw)
		if !l.Time.IsZero() {
			r.last = l.Time
		}
		switch {
		case l.Source == "step" && len(r.steps) == 0 && strings.HasPrefix(l.Text, "run "):
			r.change = runChange(l.Text)
		case l.Source == "step":
			r.steps = append(r.steps, runStep{name: l.Text, start: l.Time})
		case l.Source == "result":
			r.result, _, _ = strings.Cut(l.Text, " ")
			r.ended = l.Time
		}
	}
}

// runChange is the version change in the first line of a run log, "run <stack> at <commit> (<trigger> <change>)";
// empty for a run without one.
func runChange(head string) string {
	i := strings.LastIndex(head, " (")
	if i < 0 {
		return ""
	}
	_, change, _ := strings.Cut(strings.TrimSuffix(head[i+2:], ")"), " ")
	return change
}

// stepEnd is when step i of the run ended: when the next started or the run ended; the step under way lasts until
// now.
func (r progressRun) stepEnd(i int, now time.Time) time.Time {
	switch {
	case i+1 < len(r.steps):
		return r.steps[i+1].start
	case !r.ended.IsZero():
		return r.ended
	case r.live():
		return now
	}
	return r.last
}

// live reports whether the run may still be under way.
func (r progressRun) live() bool { return !r.final && !r.answered }
