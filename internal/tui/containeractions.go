package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ctActionKinds maps the keys that act on a container. They are the keys of the stack actions, which the
// Stacks area reads; the area decides which one is meant.
var ctActionKinds = map[kittui.ActionID]actionKind{
	actStackStart: kindStart, actStackStop: kindStop, actStackRestart: kindRestart,
}

// ctActionTexts are the question and the sentence on what follows of each container action.
var ctActionTexts = map[actionKind]struct{ ask, consequence kittui.TextID }{
	kindStart:   {textAskCtStart, textWhatCtStart},
	kindStop:    {textAskCtStop, textWhatCtStop},
	kindRestart: {textAskCtRestart, textWhatCtRestart},
}

// ctVerbs are the verbs of `qhost container` of each action.
var ctVerbs = map[actionKind]string{kindStart: "start", kindStop: "stop", kindRestart: "restart"}

var ctDoneTexts = map[actionKind]kittui.TextID{
	kindStart: textDoneCtStart, kindStop: textDoneCtStop, kindRestart: textDoneCtRestart,
}

var ctNotReadyTexts = map[string]kittui.TextID{
	"exited": textCtNotReadyExited, "restarting": textCtNotReadyRestarting, "not-running": textCtNotReadyNotRunning,
	"unhealthy": textCtNotReadyUnhealthy, "starting": textCtNotReadyStarting,
}

// ctReadMsg carries the detail read before the question, so the question names what is there now.
type ctReadMsg struct {
	gen    int
	kind   actionKind
	engine string
	name   string
	res    control.ContainerDetail
	err    error
	// covered is set when a grant covers the action, so it runs without sudo.
	covered bool
}

// ctDoneMsg carries the answer of the confirmed action. problem is the plain words of a run through sudo that gave
// no answer.
type ctDoneMsg struct {
	gen     int
	kind    actionKind
	detail  control.ContainerDetail
	res     control.ContainerActionResult
	err     error
	problem string
}

// containerAction takes S, X and Z in the Containers area; ok is false when the key means nothing there.
func (m *Model) containerAction(id kittui.ActionID) (cmd tea.Cmd, ok bool) {
	kind, known := ctActionKinds[id]
	if !known || m.area != areaContainers || m.clogShown() {
		return nil, false
	}
	return m.beginContainerAction(kind), true
}

// containerTarget is the name and the engine of the container the open detail shows or the list marks; a group
// row and a row of an engine without a deploy service have none. The engine is empty while one engine is shown.
func (m *Model) containerTarget() (name, engine string) {
	if m.ctv.open {
		return m.ctv.name, m.ctv.engine
	}
	if ref, ok := m.ctSelected(); ok {
		return ref.name, ref.engine
	}
	return "", ""
}

// beginContainerAction reads the container, then asks. Nothing reaches the service before the answer.
func (m *Model) beginContainerAction(kind actionKind) tea.Cmd {
	if m.busy() {
		m.info(m.text.Lookup(textActionBusy))
		return nil
	}
	name, engine := m.containerTarget()
	if name == "" {
		return nil
	}
	m.ct.actGen++
	ctx, b, gen, uid := m.engineCtx(engine), m.backend, m.ct.actGen, m.humanUID()
	if m.euid() == 0 {
		uid = 0
	}
	return func() tea.Msg {
		res, err := b.Container(ctx, name)
		covered := err == nil && kind == kindRestart && res.Kind == control.ContainerKindOwn && res.Project != "" &&
			uid != 0 && grantCovers(b, uid, func(b Backend) (control.GrantListResult, error) { return b.GrantList(ctx, res.Project) },
			control.GrantActionContainerRestart, res.Project)
		return ctReadMsg{gen: gen, kind: kind, engine: engine, name: name, res: res, err: err, covered: covered}
	}
}

func (m *Model) applyContainerRead(msg ctReadMsg) {
	if msg.gen != m.ct.actGen || m.modal != nil || m.busy() || m.area != areaContainers {
		return
	}
	if msg.err != nil {
		m.warnAs("container.read:"+msg.engine+"/"+msg.name, m.containerActionError(msg.err))
		return
	}
	m.msgs.Settle("container.read:" + msg.engine + "/" + msg.name)
	if m.euid() != 0 && !msg.covered {
		m.askSudo(m.containerSudo(msg.kind, msg.engine, msg.res))
		return
	}
	dialog, err := m.containerDialog(msg.kind, msg.res)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: msg.kind.screen(), dialog: dialog, yes: func() tea.Cmd { return m.startContainerAction(msg.kind, msg.engine, msg.res) }}
}

// containerKindText names the kind and the project of a container in the question.
func (m *Model) containerKindText(d control.ContainerDetail) string {
	switch d.Kind {
	case control.ContainerKindOwn:
		return m.text.Lookup(textCtKindOwn, kittui.Escape(d.Project))
	case control.ContainerKindForeign:
		return m.text.Lookup(textCtKindForeign, kittui.Escape(d.Project))
	}
	return m.text.Lookup(textCtKindSingle)
}

// stateText is the state of a container with the word of the engine and its health.
func (m *Model) stateText(s control.ContainerSummary) string {
	word, _ := m.stateWord(s.State)
	if s.EngineState != "" {
		word += " (" + kittui.Escape(s.EngineState) + ")"
	}
	if s.Health != "" {
		word += ", " + kittui.Escape(s.Health)
	}
	return word
}

// containerQuestion is the question of an action, what follows and the state before.
func (m *Model) containerQuestion(kind actionKind, d control.ContainerDetail) (question, consequence string, lead []kittui.DialogLine) {
	t := m.text
	info := ctActionTexts[kind]
	consequence = t.Lookup(info.consequence)
	if kind == kindStop {
		what := textWhatCtStop
		if d.Kind == control.ContainerKindOwn {
			what = textWhatCtStopOwn
		}
		consequence = t.Lookup(what, control.ContainerDefaultGraceSeconds)
	}
	return t.Lookup(info.ask, kittui.Escape(d.Name), m.containerKindText(d)), consequence,
		dialogLines([]string{t.Lookup(textCtStateBefore, m.stateText(d.ContainerSummary))})
}

// containerDialog is the question. Cancel is the default answer, so a stray enter does nothing.
func (m *Model) containerDialog(kind actionKind, d control.ContainerDetail) (*kittui.Dialog, error) {
	question, consequence, lead := m.containerQuestion(kind, d)
	return m.newDialog(kittui.DialogSpec{Title: kindTexts[kind].word, Question: question, Consequence: consequence, Details: lead,
		Answers: []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}})
}

// containerSudo is the question of an interface without root, which runs `sudo qhost container <verb>`, with
// --engine when an engine is told apart; the answer is read as the service gives it.
func (m *Model) containerSudo(kind actionKind, engine string, d control.ContainerDetail) sudoAsk {
	question, consequence, lead := m.containerQuestion(kind, d)
	var gen int
	return sudoAsk{title: kindTexts[kind].word, question: question, consequence: consequence, lead: lead,
		args:  withEngineFlag([]string{"container", ctVerbs[kind], "--yes", "--output", "json", "--", containerRef(d)}, engine),
		begin: func() { gen = m.beginContainerRun(kind, d) },
		done: func(r sudoRun) tea.Cmd {
			msg := ctDoneMsg{gen: gen, kind: kind, detail: d}
			if !r.decode(&msg.res) || msg.res.Name == "" {
				msg.res, msg.problem = control.ContainerActionResult{}, r.problem
			}
			return m.applyContainerDone(msg)
		}}
}

// containerRef names the container by ID, so a name given to another container meanwhile cannot hit that one.
func containerRef(d control.ContainerDetail) string {
	if d.ID != "" {
		return d.ID
	}
	return d.Name
}

// beginContainerRun borrows the plan for the busy mark of the header and the guard against a second action; it
// returns the generation of the run.
func (m *Model) beginContainerRun(kind actionKind, d control.ContainerDetail) int {
	m.runGen++
	m.run = &running{gen: m.runGen, plan: plan{kind: kind, stacks: []string{d.Name}}, container: true, started: m.now()}
	return m.runGen
}

// startContainerAction makes the confirmed call.
func (m *Model) startContainerAction(kind actionKind, engine string, d control.ContainerDetail) tea.Cmd {
	gen := m.beginContainerRun(kind, d)
	ctx, b, target := m.engineCtx(engine), m.backend, containerRef(d)
	return func() tea.Msg {
		var res control.ContainerActionResult
		var err error
		switch kind {
		case kindStart:
			res, err = b.ContainerStart(ctx, target)
		case kindStop:
			res, err = b.ContainerStop(ctx, target)
		default:
			res, err = b.ContainerRestart(ctx, target)
		}
		return ctDoneMsg{gen: gen, kind: kind, detail: d, res: res, err: err}
	}
}

// applyContainerDone shows the result and reads the list and the open detail again at once.
func (m *Model) applyContainerDone(msg ctDoneMsg) tea.Cmd {
	if m.run == nil || msg.gen != m.run.gen {
		return nil
	}
	r := m.run
	m.run = nil
	o := m.containerOutcome(msg)
	r.outcomes = []outcome{o}
	m.ownEnded(r)
	t := m.text
	failed := 0
	if o.failed {
		failed = 1
	}
	md := &modal{kind: modalSummary, screen: msg.kind.screen(), outcomes: []outcome{o}}
	md.title = t.Lookup(textSummaryTitle, t.Lookup(kindTexts[msg.kind].word), 1-failed, failed)
	dialog, err := m.newDialog(kittui.DialogSpec{Title: kindTexts[msg.kind].word, Question: md.title,
		Consequence: t.Lookup(textSummaryNoteCt), Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}})
	if err != nil {
		m.fail(err.Error())
	} else {
		md.dialog, m.modal = dialog, md
	}
	return tea.Batch(m.reloadNow(), m.rereadContainers())
}

// containerOutcome turns the answer into what the result shows. A container that is not ready counts as a
// failure, like the command does.
func (m *Model) containerOutcome(msg ctDoneMsg) outcome {
	t := m.text
	o := outcome{stack: msg.detail.Name}
	if msg.problem != "" {
		o.failed = true
		o.lines = []string{msg.problem}
		return o
	}
	if msg.err != nil {
		o.failed = true
		o.lines = []string{m.containerActionError(msg.err)}
		return o
	}
	done := t.Lookup(ctDoneTexts[msg.kind])
	if reason := msg.res.NotReady; reason != "" {
		o.failed = true
		if id, ok := ctNotReadyTexts[reason]; ok {
			reason = t.Lookup(id)
		}
		done = t.Lookup(textDoneCtNotReady, done, kittui.Escape(reason))
	}
	o.lines = []string{done, t.Lookup(textCtStateAfter, m.stateText(msg.res.ContainerSummary))}
	return o
}

// containerActionError says in plain words why a container action could not be made.
func (m *Model) containerActionError(err error) string {
	t := m.text
	var remote *control.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return t.Lookup(textErrCtSlow)
	case errors.As(err, &remote):
		switch remote.Code {
		case control.CodeRunActive:
			return t.Lookup(textErrRunActive)
		case control.CodeNotFound:
			return t.Lookup(textErrCtGone)
		case control.CodeDockerUnreachable:
			return t.Lookup(textErrCtUnreachable)
		case control.CodeDockerPermission:
			return t.Lookup(textErrCtPermission)
		case control.CodeDockerTimeout:
			return t.Lookup(textErrCtEngineSlow)
		}
	}
	return m.serviceText(err)
}

// rereadContainers reads the list and the open detail now, even when a read is under way: that one may have
// read before the change, so its answer is dropped by the generation.
func (m *Model) rereadContainers() tea.Cmd {
	m.ct.readGen++
	m.ct.loading = false
	if m.ctv.open {
		m.ctv.gen++
		m.ctv.loading = false
	}
	return tea.Batch(m.readContainers(), m.readContainer())
}

// containerActionHints are the keys of the container actions in the key line.
func containerActionHints() []kittui.Hint {
	return []kittui.Hint{
		{Action: actStackStart, Label: textKeyStart, Priority: 3}, {Action: actStackStop, Label: textKeyStop, Priority: 3},
		{Action: actStackRestart, Label: textKeyRestart, Priority: 3},
	}
}
