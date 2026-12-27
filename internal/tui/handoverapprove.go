package tui

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The three proposals of a handover are approved with `sudo qhost proposal approve` in two runs: the first, bound to the
// fingerprint of the proposal, prints the whole effect and the fingerprint of that effect and changes nothing; the second
// repeats the effect fingerprint with --confirm and does the work. The person reads the whole effect between the two.

const (
	formHandoverImport formKind = 991
	formHandoverRemove formKind = 992
)

// isHandoverKind says the kind is one of the proposals of a handover.
func isHandoverKind(kind string) bool { return slices.Contains(control.HandoverProposalKinds(), kind) }

// handoverFlow is one approval as far as the person has come.
type handoverFlow struct {
	id, engine, fingerprint, kind string
	stack, peer                   string
	// compare is what the person compares with the other host: the fingerprint of the key of an export, the checksum of an
	// import; empty for a removal.
	compare string
	// flags choose the place of an import.
	flags []string
	// effect are the lines of the whole effect and effectFP the fingerprint of it.
	effect   []string
	effectFP string
	// ports are the ports of a removal that the person may have closed.
	ports []string
	// confirm is the part of the last command that only a removal has: the typed name and the ports to close, closing those.
	confirm, closing []string
}

// handoverTexts are the words of one kind of the proposals.
type handoverTexts struct{ title, ask, what, sheetAsk, sheetWhat, done kittui.TextID }

var handoverKindTexts = map[string]handoverTexts{
	control.ProposalKindStackHandoverExport: {textTitleHovExport, textAskHovExport, textWhatHovExport, textAskHovExportSheet, textWhatHovExportSheet, textDoneHovExport},
	control.ProposalKindStackHandoverImport: {textTitleHovImport, textAskHovImport, textWhatHovImport, textAskHovImportSheet, textWhatHovImportSheet, textDoneHovImport},
	control.ProposalKindStackHandoverRemove: {textTitleHovRemove, textAskHovRemove, textWhatHovRemove, textAskHovRemoveSheet, textWhatHovRemoveSheet, textDoneHovRemove},
}

// handoverAction takes the approval of a handover proposal, and in the list of the handovers the key that ends one.
func (m *Model) handoverAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	v := &m.pv
	if id != actApprove {
		return nil, false
	}
	switch {
	case v.hov != "":
		return m.askHandoverResolve(), true
	case !isHandoverKind(v.info.Kind):
		return nil, false
	case m.settingsBusy():
		m.info(m.text.Lookup(textActionBusy))
	case !v.loaded || v.info.State != control.ProposalOpen:
		m.info(m.text.Lookup(textPropNotOpen))
	default:
		return m.beginHandoverApproval(), true
	}
	return nil, true
}

// handoverApprovable says the open proposal of a handover can be approved here.
func (m *Model) handoverApprovable() bool {
	v := &m.pv
	return v.open && v.loaded && v.info.State == control.ProposalOpen && v.err == nil
}

// handoverContent reads the content of the proposal into a flow; false for content this version does not know.
func (m *Model) handoverContent() (*handoverFlow, bool) {
	v := &m.pv
	f := &handoverFlow{id: v.id, engine: v.engine, fingerprint: v.info.Fingerprint, kind: v.info.Kind}
	var ok bool
	switch f.kind {
	case control.ProposalKindStackHandoverExport:
		var c control.ProposalHandoverExport
		ok = json.Unmarshal(v.info.Content, &c) == nil && control.ValidHandoverRecipient(c.Recipient)
		f.stack, f.peer, f.compare = c.Stack, c.TargetName, control.HandoverFingerprint(c.Recipient)
	case control.ProposalKindStackHandoverImport:
		var c control.ProposalHandoverImport
		ok = json.Unmarshal(v.info.Content, &c) == nil && control.ValidHandoverSum(c.SHA256)
		f.stack, f.peer, f.compare = c.Stack, c.SourceName, c.SHA256
	default:
		var c control.ProposalHandoverRemove
		ok = json.Unmarshal(v.info.Content, &c) == nil
		f.stack, f.peer = c.Stack, c.TargetName
	}
	return f, ok && control.ValidStationStackName(f.stack)
}

// beginHandoverApproval starts the approval: an import first asks where the stack goes, the others read the effect.
func (m *Model) beginHandoverApproval() tea.Cmd {
	f, ok := m.handoverContent()
	if !ok {
		m.warn(m.text.Lookup(textPropContentBad))
		return nil
	}
	if f.kind == control.ProposalKindStackHandoverImport {
		return m.openForm(m.handoverImportForm(f))
	}
	m.askHandoverEffect(f)
	return nil
}

// handoverImportForm asks where the stack goes: into a new folder or into a source that exists, as the import by hand does.
func (m *Model) handoverImportForm(f *handoverFlow) *settingsForm {
	fields := []kittui.FormField{textField(fieldImportFolder, textFieldImportFolder, textHintImportFolder, "")}
	if targets := m.importTargets(); len(targets) > 0 {
		fields = append([]kittui.FormField{m.importIntoField(targets)}, fields...)
	}
	form := m.newSettingsForm(formHandoverImport, textTitleHovImportInto, fields)
	if form != nil {
		form.hov = f
	}
	return form
}

// submitHandoverImport takes the place of the import and reads the effect.
func (m *Model) submitHandoverImport(form *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	f, folder := form.hov, strings.TrimSpace(v[fieldImportFolder].Text)
	into := string(v[fieldImportInto].Choice)
	switch {
	case into == importOwn:
		into = ""
	case into != "" && folder != "":
		form.problems(m.bad(fieldImportFolder, textProblemImportFolderInto))
		return nil
	}
	switch {
	case folder != "" && !filepath.IsAbs(folder):
		form.problems(m.bad(fieldImportFolder, textProblemHovFolderAbs))
		return nil
	case folder != "":
		f.flags = []string{"--folder", folder}
	case into != "":
		f.flags = []string{"--into", into}
	}
	m.askHandoverEffect(f)
	return nil
}

// approveArgs are the arguments after qhost of the first run, and of the last one when confirm is set.
func (f *handoverFlow) approveArgs(confirm bool) []string {
	args := append([]string{"proposal", "approve", f.id, "--fingerprint", f.fingerprint}, f.flags...)
	if !confirm {
		return append(args, "--plan") // the command has the terminal and would ask by itself
	}
	args = append(args, "--confirm", "--expect-effect", f.effectFP)
	return append(append(args, f.confirm...), "--output", "json")
}

// askHandoverEffect asks to read the effect: the command shown changes nothing.
func (m *Model) askHandoverEffect(f *handoverFlow) {
	t, texts := m.text, handoverKindTexts[f.kind]
	args := m.engineArgs(f.engine, f.approveArgs(false))
	m.askSudo(sudoAsk{title: texts.title, question: t.Lookup(textAskHovEffect, kittui.Escape(proposalShort(f.id)), kittui.Escape(proposalShort(f.stack))),
		consequence: t.Lookup(textWhatHovEffect), args: args,
		run: func() tea.Cmd { return m.runHandoverEffect(f, args) }})
}

// handoverEffectFor reads the effect and its fingerprint from what the first run wrote to standard error; effect is empty
// where the run printed none, as for an effect the command refused, and the lines are then all it said.
func handoverEffectFor(stderr string) (lines []string, effect string) {
	for _, l := range strings.Split(ansi.Strip(stderr), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Effect fingerprint: "); ok {
			effect = strings.TrimSpace(rest)
			break
		}
		lines = append(lines, strings.TrimRight(l, " \t\r"))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, effect
}

// closablePort is the line of the effect of a removal that names a port the person may have closed.
var closablePort = regexp.MustCompile(`^\s*port (\d{1,5}/(?:tcp|udp)) stays open in the firewall unless you have it closed$`)

// effectFingerprintShape is what the fingerprint of an effect looks like; anything else is no answer of the command.
var effectFingerprintShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:+/=_.-]{7,199}$`)

// runHandoverEffect runs the first command and shows what it printed.
func (m *Model) runHandoverEffect(f *handoverFlow, args []string) tea.Cmd {
	return m.runHost(HostRequest{Args: args}, func(out []byte, err error) tea.Cmd {
		var re *hostRunError
		stderr := ""
		if errors.As(err, &re) {
			stderr = re.stderr
		}
		f.effect, f.effectFP = handoverEffectFor(stderr)
		if f.effectFP != "" && !effectFingerprintShape.MatchString(f.effectFP) {
			f.effectFP = ""
		}
		if len(f.effect) == 0 && f.effectFP == "" {
			m.failAs("handover.effect:"+f.id, m.sudoProblem(out, err))
			return nil
		}
		m.msgs.Settle("handover.effect:" + f.id)
		m.showHandoverEffect(f)
		return nil
	})
}

// showHandoverEffect shows the whole effect in a sheet that scrolls. Only an effect with a fingerprint leads on.
func (m *Model) showHandoverEffect(f *handoverFlow) {
	t, texts := m.text, handoverKindTexts[f.kind]
	body := func(width int) []string { return m.handoverEffectLines(f, width) }
	stack, peer := kittui.Escape(proposalShort(f.stack)), kittui.Escape(proposalShort(f.peer))
	if f.effectFP == "" {
		m.askSheet(texts.title, t.Lookup(textAskHovRefused, stack), t.Lookup(textWhatHovRefused), body, nil, nil)
		return
	}
	f.ports = f.ports[:0]
	for _, l := range f.effect {
		if p := closablePort.FindStringSubmatch(l); p != nil {
			f.ports = append(f.ports, p[1])
		}
	}
	cont := []kittui.Answer{{Action: actYes, Label: textAnswerContinue}, {Action: actNo, Label: textAnswerCancel}}
	m.askSheet(texts.title, t.Lookup(texts.sheetAsk, stack, peer), t.Lookup(texts.sheetWhat), body, cont, func() tea.Cmd {
		if f.kind == control.ProposalKindStackHandoverRemove {
			return m.openForm(m.handoverRemoveForm(f))
		}
		m.askHandoverRun(f)
		return nil
	})
}

// handoverEffectLines are the value to compare, in front, and below it every line of the effect as the command wrote it.
func (m *Model) handoverEffectLines(f *handoverFlow, width int) []string {
	t := m.text
	var lines []string
	if f.compare != "" {
		head, hint := textHovCompareKey, textHovCompareKeyHint
		if f.kind == control.ProposalKindStackHandoverImport {
			head, hint = textHovCompareSum, textHovCompareSumHint
		}
		lines = append(lines, "", m.line(detailMargin, kittui.StyleActive, t.Lookup(head), width))
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, f.compare, width)...)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(hint), width)...)
		lines = append(lines, "")
	}
	for _, l := range f.effect {
		style := kittui.StyleText
		if strings.HasPrefix(strings.TrimSpace(l), "warning:") || strings.HasPrefix(strings.TrimSpace(l), "blocked:") {
			style = kittui.StyleWarn
		}
		lines = append(lines, m.wrapped(detailMargin, style, l, width)...)
	}
	return lines
}

// handoverRemoveForm asks for the name of the stack and, for each port that can be closed, whether to close it.
func (m *Model) handoverRemoveForm(f *handoverFlow) *settingsForm {
	fields := []kittui.FormField{textField("name", textFieldStackRemove, textHintStackRemove, "")}
	for i, p := range f.ports {
		fields = append(fields, choiceField("port"+strconv.Itoa(i), dataLabel(p), textHintStackRemovePort, yesNoChoices(), choiceNo))
	}
	form := m.newSettingsForm(formHandoverRemove, textTitleHovRemoveName, fields)
	if form != nil {
		form.hov = f
		form.form.SetLead(textLeadHovRemove)
	}
	return form
}

// submitHandoverRemove takes the removal only when the name is typed exactly.
func (m *Model) submitHandoverRemove(form *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	f := form.hov
	if v["name"].Text != f.stack {
		form.problems(m.bad("name", textProblemStackRemove))
		return nil
	}
	f.confirm, f.closing = []string{"--confirm-stack", f.stack}, nil
	for i, p := range f.ports {
		if v[kittui.FieldID("port"+strconv.Itoa(i))].Choice == choiceYes {
			f.confirm, f.closing = append(f.confirm, "--close-port", p), append(f.closing, p)
		}
	}
	m.askHandoverRun(f)
	return nil
}

// askHandoverRun asks for the last command, which does the work. The progress it writes shows on the terminal.
func (m *Model) askHandoverRun(f *handoverFlow) {
	t, texts := m.text, handoverKindTexts[f.kind]
	if m.settingsBusy() {
		m.info(t.Lookup(textActionBusy))
		return
	}
	var gen int
	var closing []string
	for _, p := range f.closing {
		closing = append(closing, t.Lookup(textDetailRmClose, p))
	}
	m.askSudo(sudoAsk{title: texts.title, question: m.askedWithReason(m.openReason(f.id), t.Lookup(texts.ask, kittui.Escape(proposalShort(f.id)), kittui.Escape(proposalShort(f.stack)), kittui.Escape(proposalShort(f.peer)))),
		consequence: t.Lookup(texts.what), lead: dialogLines(closing), danger: f.kind == control.ProposalKindStackHandoverRemove, live: true,
		args:  m.engineArgs(f.engine, f.approveArgs(true)),
		begin: func() { gen = m.beginSetting() },
		done: func(r sudoRun) tea.Cmd {
			msg := settingMsg{gen: gen, op: opProposalApply, name: f.id}
			var res handoverResult
			if r.decode(&res) && res.Handover != "" && res.Stack != "" {
				msg.res = proposalDone{res: handoverApplied{kind: f.kind, handoverResult: res}}
			} else {
				// The proposal may be locked or failed by now, so the view reads it again.
				msg.res = proposalDone{err: sudoFailed(r.problem, r.code)}
			}
			return m.applySetting(msg)
		}})
}
