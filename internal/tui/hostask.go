package tui

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A change of the host is asked in three parts: a sentence in plain words in the language of the interface, the
// exact commands dimmed below it, and y or n. Only y hands the terminal to sudo; the root command checks every
// rule again and stays the authority.

// hostAsk is one change the person asked for. secret is the standard input of an action that reads one; it is
// overwritten when the run is over or the question is dropped. mask are texts inside it that no message may show.
type hostAsk struct {
	id     string
	args   []string
	secret []byte
	mask   [][]byte
	// emptyInput gives an action that reads standard input an empty one, as the creation of an empty file does.
	emptyInput bool
	// question is the sentence of the confirmation.
	question string
	// risk names why the change touches root, a system account or a system group; it makes the question red.
	risk string
	// note is a sentence in front of the consequence that does not make the question red.
	note string
	// final replaces the consequence of a change that cannot be undone with one that names what goes.
	final string
	// lead are the lines in front of the commands, as the processes a change ends.
	lead []kittui.DialogLine
	// next, when set, runs after this change was applied: a chain of changes asked once. A step that is not applied
	// ends the chain; chained marks a step reached through it, after which a refusal still reads the host again.
	next    *hostAsk
	chained bool
	// danger makes the confirming answer red without a risk, as a delete does.
	danger bool
	// self is set where the change gives the person behind the interface the group qhost.
	self bool
	// apply, when set, replaces the command after qhost, as for a proposal, where the root command takes the change
	// from the proposal, or a recipe with secret settings: id and args only describe the change here.
	apply []string
	// undo marks the undo of a journal entry, whose report names the new entry, which is not undone in turn.
	undo bool
	// then, when set, runs after a run that may have changed the host, as to read again what the page shows;
	// applied says the report names the change as applied.
	then func(applied bool) tea.Cmd
	// live lets the progress of the command show in the terminal while it runs, as for a package update.
	live bool
	// output, with live, keeps what the command writes while it runs; the result shows its last lines, as the
	// findings of a check that would vanish with the terminal.
	output *bytes.Buffer
	// capture, when set, takes the standard error of the change, which holds the configuration of a device with its
	// private key. A change that stood shows it through showDevice; the buffer is overwritten when the run is over.
	capture *bytes.Buffer
	// shown, with capture, takes what the change that stood wrote to the standard error and says whether it dealt with
	// it; the result is then not shown in its place.
	shown func(captured []byte) bool
	// revertAfter, when set, is the deadline (such as 10m) after which the root helper takes the change back unless a new
	// login confirms it.
	revertAfter string
	// doneBack, when set, is the note of the result of a change with a deadline, given the journal ID, in place of the
	// standard one.
	doneBack func(journalID string) string
	// doneNote, when set, is the note of a result that stood, in place of the standard one.
	doneNote string
}

// wipe overwrites the secret of the change and of the changes chained to it.
func (a hostAsk) wipe() {
	for p := &a; p != nil; p = p.next {
		zeroAll(append([][]byte{p.secret}, p.mask...)...)
	}
}

// hostPlanned is a change the registry accepted, ready to be confirmed.
type hostPlanned struct {
	ask           hostAsk
	commands      []string
	notReversible string
}

// planHost describes the change without running or reading anything; the text is the reason it is refused.
func (m *Model) planHost(a hostAsk) (hostPlanned, string) {
	plan, err := m.hostRegistry().Describe(a.id, a.args, a.secret)
	if err != nil {
		return hostPlanned{}, err.Error()
	}
	commands := make([]string, len(plan.Commands))
	for i, c := range plan.Commands {
		commands[i] = c.Display()
	}
	return hostPlanned{ask: a, commands: commands, notReversible: plan.NotReversible}, ""
}

// askHost plans the change and shows its confirmation; a refused plan goes to the form that asked, or to the
// toast. It reports whether the confirmation is open.
func (m *Model) askHost(a hostAsk, f *settingsForm) bool {
	p, refusal := m.planHost(a)
	if refusal != "" {
		a.wipe()
		if f != nil {
			f.problem(refusal, m.text.Lookup(textFormFix))
		} else {
			m.fail(refusal)
		}
		return false
	}
	m.confirmHost(p)
	return m.modal != nil
}

// confirmHost shows the confirmation of a planned change; y runs it, every other answer drops its secret.
func (m *Model) confirmHost(p hostPlanned) {
	t, a := m.text, p.ask
	consequence := t.Lookup(textHostReversible)
	irreversible := false
	if p.notReversible != "" {
		consequence, irreversible = a.final, true
		if consequence == "" {
			consequence = t.Lookup(textHostIrreversible)
		}
	}
	if a.note != "" {
		consequence, irreversible = a.note+" "+consequence, true
	}
	danger := a.danger || p.notReversible != ""
	if a.risk != "" {
		consequence, irreversible, danger = a.risk+" "+consequence, true, true
	}
	yes := func() tea.Cmd { return m.runHostChange(a) }
	if installsRecipe(a) {
		run := yes
		yes = func() tea.Cmd { return m.beforeInstall(run, a.wipe) }
	}
	m.askChange(a.question, consequence, irreversible, danger, a.lead, p.commands, yes, a.wipe)
}

// askChange shows the question of a change of the host: the sentence, the consequence, the lead lines and the exact
// commands dimmed below them, and y or n. y calls yes; every other answer, and a dialog that cannot be shown, calls
// drop where it is set. danger makes the yes red.
func (m *Model) askChange(question, consequence string, irreversible, danger bool, lead []kittui.DialogLine, commands []string,
	yes func() tea.Cmd, drop func()) {
	m.askCommands(textTitleHostChange, question, consequence, irreversible, danger, lead, commands, yes, drop)
}

// askCommands is askChange under the title of the action.
func (m *Model) askCommands(title kittui.TextID, question, consequence string, irreversible, danger bool, lead []kittui.DialogLine,
	commands []string, yes func() tea.Cmd, drop func()) {
	details := append([]kittui.DialogLine{}, lead...)
	for _, c := range commands {
		details = append(details, kittui.DialogLine{Prefix: "$ ", Text: c, Style: kittui.StyleHint})
	}
	spec := kittui.DialogSpec{Title: title, Question: question, Consequence: consequence, Details: details,
		Irreversible: irreversible, Answers: []kittui.Answer{{Action: actYes, Label: textAnswerRunChange}, {Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: dialogScrollKeys()}
	if danger {
		spec.Danger = actYes
	}
	dialog, err := m.newDialog(spec)
	if err != nil {
		if drop != nil {
			drop()
		}
		m.fail(err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(title), dialog: dialog, yes: yes, drop: drop}
}

// runHostChange runs host apply and shows what it reported. The lists are read again afterwards: the host may
// have changed even when the run failed and was restored.
func (m *Model) runHostChange(a hostAsk) tea.Cmd {
	secret, mask := a.secret, a.mask
	if hostchange.ChangesRecipeFiles(a.id) {
		// The run wipes what it gets; a second run after a change by hand needs them, so it gets a copy.
		secret, mask = slices.Clone(secret), make([][]byte, len(a.mask))
		for i, m := range a.mask {
			mask[i] = slices.Clone(m)
		}
	}
	req := HostRequest{Args: hostApplyArgs(a), Secret: secret, EmptyInput: a.emptyInput, Live: a.live}
	if a.output != nil {
		req.Output = a.output
	}
	after := func(out []byte, err error) tea.Cmd { return m.hostChangeRan(a, out, err) }
	if a.capture != nil {
		req.Capture, after = a.capture, m.captured(a, after)
	}
	if len(a.secret) > 0 || a.emptyInput {
		return m.runHostSecret(req, mask, after)
	}
	return m.runHost(req, after)
}

// hostChangeRan takes what a run of host apply printed: the next change of a chain, the result, and the reads after it.
func (m *Model) hostChangeRan(a hostAsk, out []byte, err error) tea.Cmd {
	if a.apply != nil {
		m.decided() // only a proposal brings its own arguments
	}
	report, ok := parseReport(out)
	if cmd, open := m.askAboutChangedFiles(a, report); open {
		return cmd
	}
	if ok && m.offerPermanent(a, report) {
		return nil
	}
	if ok && a.next != nil && report.Result == hostchange.ResultApplied {
		next := *a.next
		next.chained = true
		return m.runHostChange(next)
	}
	if ok {
		m.hostResult(report, a)
	} else {
		m.hostFailed(out, err, true)
	}
	if ok && report.Result == hostchange.ResultRefused && (!a.chained || a.then == nil) {
		return nil
	}
	var then tea.Cmd
	if a.then != nil {
		then = a.then(ok && report.Result == hostchange.ResultApplied)
	}
	return tea.Batch(m.loadSystem(true), m.afterHostChange(), then)
}

// hostApplyArgs are the arguments of the host apply that runs the change.
func hostApplyArgs(a hostAsk) []string {
	if a.apply != nil {
		return a.apply
	}
	argv := []string{"host", "apply", "--confirm", "--output", "json"}
	if a.revertAfter != "" {
		argv = append(argv, "--revert-after", a.revertAfter)
	}
	return append(append(argv, "--", a.id), a.args...)
}

// hostResult shows the report of a change. A failure is no red button: red stays with the confirming button of a
// destructive question.
func (m *Model) hostResult(r hostReport, a hostAsk) {
	t := m.text
	var title string
	var note kittui.DialogLine
	switch r.Result {
	case hostchange.ResultApplied:
		title = t.Lookup(textHostDone, a.question)
		note = kittui.DialogLine{Text: t.Lookup(textHostDoneUndo, r.JournalID), Style: kittui.StyleHint}
		switch {
		case a.undo:
			note = kittui.DialogLine{Text: t.Lookup(textUndoDone, r.JournalID), Style: kittui.StyleHint}
		case !r.Reversible:
			note = kittui.DialogLine{Text: t.Lookup(textHostDoneFinal), Style: kittui.StyleHint}
		case a.revertAfter != "":
			note = kittui.DialogLine{Text: t.Lookup(textHostDoneBack, r.JournalID, a.revertAfter), Style: kittui.StyleWarn}
			if a.doneBack != nil {
				note.Text = a.doneBack(r.JournalID)
			}
		}
		if a.doneNote != "" && !a.undo {
			note = kittui.DialogLine{Text: a.doneNote, Style: kittui.StyleHint}
		}
	case hostchange.ResultRefused:
		title, note = t.Lookup(textHostRefused, r.Error), kittui.DialogLine{Text: t.Lookup(textHostRefusedNote), Style: kittui.StyleWarn}
		r.Error = ""
	case hostchange.ResultUnchanged:
		title, note = t.Lookup(textHostUnchanged, a.question), kittui.DialogLine{Text: t.Lookup(textHostUnchangedNote), Style: kittui.StyleHint}
		r.Error, r.Warning = r.Warning, ""
	case hostchange.ResultRestored:
		title, note = t.Lookup(textHostRestored, a.question), kittui.DialogLine{Text: t.Lookup(textHostRestoredNote), Style: kittui.StyleWarn}
	default:
		title, note = t.Lookup(textHostFailed, a.question), kittui.DialogLine{Text: t.Lookup(textHostFailedNote), Style: kittui.StyleWarn}
	}
	if r.NotRestored != "" {
		title = t.Lookup(textHostNotRestored, a.question)
		note = kittui.DialogLine{Text: m.notRestoredNext(r.NotRestored, r.SecondAttemptAt), Style: kittui.StyleWarn}
	}
	details := []kittui.DialogLine{note}
	if more := m.resultMore(r, a); len(more) > 0 {
		details = append(append(details, kittui.DialogLine{}), more...)
	}
	m.hostNotice(title, details)
}

// resultMore are the lines of a result below its note: the error, the check, a warning and the output kept.
func (m *Model) resultMore(r hostReport, a hostAsk) []kittui.DialogLine {
	t := m.text
	var more []kittui.DialogLine
	if r.Error != "" {
		more = append(more, kittui.DialogLine{Text: r.Error, Style: kittui.StyleWarn})
	}
	switch r.Check {
	case hostchange.CheckPassed:
		more = append(more, kittui.DialogLine{Text: t.Lookup(textHostCheckPassed), Style: kittui.StyleHint})
	case hostchange.CheckFailed:
		more = append(more, kittui.DialogLine{Text: t.Lookup(textHostCheckFailed, r.CheckError), Style: kittui.StyleWarn})
	}
	if r.Warning != "" {
		more = append(more, kittui.DialogLine{Text: t.Lookup(textHostAuditWarning, r.Warning), Style: kittui.StyleWarn})
	}
	if a.self && r.Result == hostchange.ResultApplied && m.euid() != 0 {
		more = append(more, kittui.DialogLine{Text: t.Lookup(textHostRegroup), Style: kittui.StyleWarn})
	}
	if a.output != nil {
		more = append(more, outputLines(a.output.String())...)
	}
	return more
}

// maxOutputLines bounds the lines of the output a result shows: the last ones, where a command reports its findings.
const maxOutputLines = 12

// outputLines are the last lines of what a command wrote, without colours and control characters, cut to fit a dialog.
func outputLines(out string) []kittui.DialogLine {
	var lines []kittui.DialogLine
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimRight(ansi.Strip(l), " \r"); strings.TrimSpace(l) != "" {
			lines = append(lines, kittui.DialogLine{Prefix: "  ", Text: kittui.Escape(ansi.Truncate(l, 200, "…")), Style: kittui.StyleHint})
		}
	}
	return lines[max(len(lines)-maxOutputLines, 0):]
}

// hostNotice shows a calm message about a run through sudo.
func (m *Model) hostNotice(title string, details []kittui.DialogLine) {
	dialog, err := m.newDialog(kittui.DialogSpec{Title: textTitleHostResult, Question: title, Notice: true, Details: details,
		Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo, Keys: dialogScrollKeys()})
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleHostResult), dialog: dialog}
}

// hostFailed explains a run that gave no usable answer. change says a host change was asked for, where an
// interrupted or failed run leaves open what was done.
func (m *Model) hostFailed(out []byte, err error, change bool) {
	t := m.text
	kind, exit := classifyRun(out, err)
	reason := stderrLines(err)
	title := t.Lookup(textHostReadFailed)
	if change {
		title = t.Lookup(textHostChangeFailed)
	}
	var text string
	switch {
	case noCredential(reason) && ranWithoutPrompt(err):
		text = t.Lookup(textHostErrNoCredential)
	case noCredential(reason):
		// With the terminal sudo asked itself, so the words mean that the prompt was given up before the command
		// started: nothing was changed, whatever was asked for.
		text = t.Lookup(textHostErrAbortedRead)
	case change && reason != "" && !strings.HasPrefix(reason, "sudo:") && (kind == failDenied || kind == failExit):
		// A line of sudo itself ("sudo: 3 incorrect password attempts") keeps the message about sudo; anything else
		// is the reason qhost gave.
		text = t.Lookup(textHostErrReported, reason)
	default:
		switch kind {
		case failNoSudo:
			text = t.Lookup(textHostErrNoSudo)
			if err != nil && !strings.Contains(err.Error(), ErrNoSudo.Error()) && err != errNoRunner {
				text = t.Lookup(textHostErrStart, err.Error())
			}
		case failDenied:
			text = t.Lookup(textHostErrDenied)
		case failAborted:
			text = t.Lookup(textHostErrAbortedRead)
			if change {
				text = t.Lookup(textHostErrAbortedChange)
			}
		case failExit:
			text = t.Lookup(textHostErrExitRead, exit)
			if change {
				text = t.Lookup(textHostErrExitChange, exit)
			}
		default:
			text = t.Lookup(textHostErrOutput)
		}
	}
	m.hostNotice(title, []kittui.DialogLine{{Text: text, Style: kittui.StyleWarn}})
}

// readUserKeys reads the SSH keys of a user as root with `host user`, for an interface that cannot read them
// itself; then is given the user with the keys read.
func (m *Model) readUserKeys(u hostadmin.User, then func(hostadmin.User) tea.Cmd) tea.Cmd {
	return m.runHost(HostRequest{Args: []string{"host", "user", "--output", "json", "--", u.Name}}, func(out []byte, err error) tea.Cmd {
		var read struct {
			SSHKeys []hostadmin.SSHKey `json:"ssh_keys"`
		}
		dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(out)))
		if err != nil || dec.Decode(&read) != nil || read.SSHKeys == nil {
			m.hostFailed(out, err, false)
			return nil
		}
		u.SSHKeys = read.SSHKeys
		return then(u)
	})
}
