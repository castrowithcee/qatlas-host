package tui

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The chosen groups of Deployment > Changes are committed and rolled out by one `sudo qhost source rollout`, also
// where the interface runs as root: one process does all of it, so sudo asks once, and the interface stays usable. The
// command writes its progress as lines of JSON to standard error, which rolloutFeed takes while it runs, and the
// result of every group to standard output, also when it ends with a failure.

// The results of a group or a stack as the command names them, and the states of its progress.
const (
	rollSucceeded      = "succeeded"
	rollNoRun          = "committed, no run"
	rollRolledBack     = "rolled back"
	rollNotReady       = "not ready"
	rollFailed         = "failed"
	rollRollbackFailed = "rollback failed"
	rollUnknown        = "unknown"
	rollInterrupted    = "interrupted"
	rollNotStarted     = "not started"

	rollChecking   = "checking"
	rollCommitting = "committing"
	rollRunning    = "running"
	rollDone       = "done"
)

// changeRollout is the commit started last, with its progress and then its result. It lives until the next one; open
// is set while the person has not closed its view.
type changeRollout struct {
	open, running bool
	gen           int
	started       time.Time
	items         []rolloutItem
	// at is the group the command works on.
	at   int
	pipe *rolloutFeed
	// problem says why the command ended without the result of every group.
	problem string
	list    *kittui.List
	rows    map[kittui.ItemID]rolloutRow
	tones   map[string]kittui.TextStyle
	logTail
	// logged is set once a read of the log began after the command had ended: nothing more comes.
	logged bool
}

// rolloutItem is one group of the commit with what the command said of it.
type rolloutItem struct {
	group                         changeGroup
	state, commit, result, reason string
	runs                          []rolloutRun
}

// rolloutRun is what became of one stack of a group.
type rolloutRun struct {
	Stack  string `json:"stack"`
	Run    string `json:"run"`
	Result string `json:"result"`
	Reason string `json:"reason"`
}

// rolloutLine is a line of the progress.
type rolloutLine struct {
	Index  int    `json:"index"`
	State  string `json:"state"`
	Stack  string `json:"stack"`
	Commit string `json:"commit"`
	Run    string `json:"run"`
	Result string `json:"result"`
	Reason string `json:"reason"`
}

// rolloutReport is what the command prints at its end.
type rolloutReport struct {
	Groups []struct {
		Index  int          `json:"index"`
		Commit string       `json:"commit"`
		Result string       `json:"result"`
		Reason string       `json:"reason"`
		Runs   []rolloutRun `json:"runs"`
	} `json:"groups"`
}

// maxFeedText is how much of the other lines of the standard error is kept for the reason of a failure.
const maxFeedText = 8 << 10

// rolloutFeed takes the standard error of the command while it runs. The command writes from its own goroutine and the
// event loop takes the lines, so both go through the lock.
type rolloutFeed struct {
	mu    sync.Mutex
	rest  []byte
	lines []rolloutLine
	other strings.Builder
}

func (f *rolloutFeed) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rest = append(f.rest, p...)
	for {
		i := bytes.IndexByte(f.rest, '\n')
		if i < 0 {
			return len(p), nil
		}
		f.line(f.rest[:i])
		f.rest = f.rest[i+1:]
	}
}

// line sorts a complete line: the progress, or anything else, such as the failure qhost reports.
func (f *rolloutFeed) line(raw []byte) {
	raw = bytes.TrimSpace(raw)
	var l rolloutLine
	if bytes.HasPrefix(raw, []byte("{")) && json.Unmarshal(raw, &l) == nil && l.State != "" {
		f.lines = append(f.lines, l)
		return
	}
	if len(raw) > 0 && f.other.Len()+len(raw) < maxFeedText {
		f.other.Write(append(slices.Clone(raw), '\n'))
	}
}

// take returns the lines that came since the last call.
func (f *rolloutFeed) take() []rolloutLine {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.lines
	f.lines = nil
	return out
}

// end takes what the command left without a line end and returns the other lines.
func (f *rolloutFeed) end() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.line(f.rest)
	f.rest = nil
	return f.other.String()
}

// rolloutArgs are the arguments after qhost that commit the groups. A group is named by its first stack, which stands
// for all of it, and carries the state the person saw, so a group that changed since is left out.
func rolloutArgs(groups []changeGroup) []string {
	args := []string{"source", "rollout", "--yes", "--output", "json", "--progress", "json", "--"}
	for _, g := range groups {
		arg := g.folder + ":"
		if len(g.Stacks) > 0 {
			arg += g.Stacks[0]
		}
		if g.State != "" {
			arg += "@" + g.State
		}
		args = append(args, arg)
	}
	return args
}

// askRollout asks once for all groups: every stack with its files, what follows and the exact command.
func (m *Model) askRollout(groups []changeGroup) {
	if m.busy() || m.settingsBusy() || m.sys.busy {
		m.warn(m.text.Lookup(textActionBusy))
		return
	}
	t, args := m.text, rolloutArgs(groups)
	question := t.Lookup(textAskRollout, len(groups))
	if len(groups) == 1 {
		question = t.Lookup(textAskRolloutOne, m.groupName(groups[0]))
	}
	// The groups are fixed while the question is open, and drawing a thousand of them takes too long for every key.
	var lines []string
	drawn := 0
	body := func(width int) []string {
		if width == drawn {
			return lines
		}
		lines, drawn = nil, width
		for _, g := range groups {
			lines = append(lines, "", m.pair(detailMargin, m.groupName(g), g.folder, kittui.StyleHint, width))
			for _, f := range g.Files {
				lines = append(lines, m.pair(detailIndent, f.Path, changeKind(t, f.Kind), kittui.StyleHint, width))
			}
		}
		lines = append(lines, m.commandLines(args, width)...)
		return lines
	}
	m.askSheet(textTitleRollout, question, t.Lookup(textWhatRollout), body,
		[]kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}},
		func() tea.Cmd { return m.startRollout(groups, args) })
}

// startRollout opens the progress and runs the command; after the password the interface stays usable.
func (m *Model) startRollout(groups []changeGroup, args []string) tea.Cmd {
	tail, err := m.newLogTail()
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	items := make([]rolloutItem, len(groups))
	for i, g := range groups {
		items[i] = rolloutItem{group: g}
	}
	feed := &rolloutFeed{}
	m.chg.ro = changeRollout{open: true, running: true, gen: m.chg.ro.gen + 1, started: m.now(), items: items, pipe: feed, logTail: tail}
	m.setZone(kittui.ZoneRows)
	m.fillRollout()
	gen := m.chg.ro.gen
	run := m.runHost(HostRequest{Args: args, EmptyInput: true, Capture: feed}, func(out []byte, err error) tea.Cmd {
		return m.endRollout(gen, out, err)
	})
	return tea.Batch(run, m.rolloutTimer())
}

// rolloutMsg is the timer of the next look at the progress when tick is set, else the answer of a read of the log.
type rolloutMsg struct {
	gen  int
	tick bool
	run  runRef
	text string
	err  error
}

func (m *Model) rolloutTimer() tea.Cmd {
	gen := m.chg.ro.gen
	return m.after(logInterval, func(time.Time) tea.Msg { return rolloutMsg{gen: gen, tick: true} })
}

func (msg rolloutMsg) step(m *Model) tea.Cmd {
	r := &m.chg.ro
	if msg.gen != r.gen {
		return nil
	}
	if msg.tick {
		m.takeRolloutLines()
		if r.shown.id != "" && !r.logged {
			return m.readRolloutLog()
		}
		if !r.running {
			return nil
		}
		return m.rolloutTimer()
	}
	if msg.err == nil && msg.run.id == r.shown.id {
		r.feed(m, msg.text, !r.logged)
	}
	if r.logged {
		return nil
	}
	return m.rolloutTimer()
}

// readRolloutLog reads the log of the run shown. The read that begins after the command ended is the last one.
func (m *Model) readRolloutLog() tea.Cmd {
	r := &m.chg.ro
	r.logged = !r.running
	gen, run, b, ctx := r.gen, r.shown, m.backend, m.engineCtx(r.shown.engine)
	return func() tea.Msg {
		res, err := b.Log(ctx, run.id)
		return rolloutMsg{gen: gen, run: run, text: res.Text, err: err}
	}
}

// takeRolloutLines applies the progress that came since the last look.
func (m *Model) takeRolloutLines() {
	r := &m.chg.ro
	lines := r.pipe.take()
	for _, l := range lines {
		if l.Index < 0 || l.Index >= len(r.items) {
			continue
		}
		it := &r.items[l.Index]
		r.at, it.state = l.Index, l.State
		if l.Commit != "" {
			it.commit = l.Commit
		}
		if l.State == rollDone {
			it.result, it.reason = l.Result, l.Reason
			continue
		}
		if l.Run != "" {
			it.noteRun(l.Stack, l.Run)
			r.follow(runRef{id: l.Run, stack: l.Stack, engine: it.group.engine})
		}
	}
	if len(lines) > 0 {
		m.fillRollout()
	}
}

// noteRun keeps the run just seen for the stack.
func (it *rolloutItem) noteRun(stack, run string) {
	i := slices.IndexFunc(it.runs, func(r rolloutRun) bool { return r.Stack == stack })
	if i < 0 {
		it.runs = append(it.runs, rolloutRun{Stack: stack, Run: run})
		return
	}
	it.runs[i].Run = run
}

// endRollout takes the end of the command: the result of every group from what it printed, and what is known from the
// progress where it printed none.
func (m *Model) endRollout(gen int, out []byte, err error) tea.Cmd {
	r := &m.chg.ro
	if gen != r.gen {
		return nil
	}
	said := r.pipe.end()
	m.takeRolloutLines()
	r.running = false
	var rep rolloutReport
	if json.Unmarshal(bytes.TrimSpace(out), &rep) != nil || len(rep.Groups) == 0 {
		if said != "" && err != nil {
			err = &hostRunError{err: err, stderr: said, noPrompt: true}
		}
		r.problem = m.sudoProblem(out, err)
	}
	for _, g := range rep.Groups {
		if g.Index >= 0 && g.Index < len(r.items) {
			it := &r.items[g.Index]
			it.state, it.commit, it.result, it.reason, it.runs = rollDone, g.Commit, g.Result, g.Reason, g.Runs
		}
	}
	if !slices.ContainsFunc(r.items, func(it rolloutItem) bool { return it.state != "" }) {
		// Nothing began, as without a password: the ticks stay and the line says why.
		r.open = false
		m.failure = m.text.Lookup(kittui.TextError, r.problem)
		return m.readChangesPage()
	}
	for i := range r.items {
		it := &r.items[i]
		if it.result == "" {
			it.result = rollNotStarted
			if it.state != "" {
				it.result = rollUnknown
			}
		}
		if it.result == rollSucceeded || it.result == rollNoRun {
			delete(m.chg.ticked, it.group.key())
		}
	}
	m.fillRollout()
	m.addEnd(m.rolloutLabel(), r.verdict())
	m.tellRollout()
	return tea.Batch(m.reloadNow(), m.readChangesPage())
}

// verdict is how the whole commit ended, for the header.
func (r *changeRollout) verdict() kittui.StatusKind {
	kind := kittui.StatusOK
	for _, it := range r.items {
		switch it.result {
		case rollSucceeded:
		case rollNoRun, rollNotReady:
			if kind == kittui.StatusOK {
				kind = kittui.StatusWarn
			}
		default:
			return kittui.StatusFail
		}
	}
	return kind
}

// owns reports whether the stack belongs to the commit under way, so the header shows its run as part of it.
func (r *changeRollout) owns(engine, stack string) bool {
	return r.running && slices.ContainsFunc(r.items, func(it rolloutItem) bool {
		return inEngine(engine, it.group.engine) && slices.Contains(it.group.Stacks, stack)
	})
}

// rolloutRest are the names of the groups the commit has not reached yet.
func (m *Model) rolloutRest() []string {
	r := &m.chg.ro
	var out []string
	if r.running {
		for _, it := range r.items[min(r.at+1, len(r.items)):] {
			out = append(out, m.groupName(it.group))
		}
	}
	return out
}
