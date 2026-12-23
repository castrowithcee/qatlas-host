package tui

import (
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	hostareas "github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The setup from a file: the person pastes a setup file, or gives it with --file, the page checks it against the host,
// shows per entry what fits with every change and its commands, and one confirmation runs the changes this login can
// run one after another. The file is never written anywhere and its bytes are overwritten once planned.

const (
	formFsFile         formKind = 923
	formFsFilePassword formKind = 924

	fieldFsFile = "setupfile"
)

// dropFile overwrites the setup file that waits.
func (s *setupState) dropFile() {
	zeroAll(s.file)
	s.file = nil
}

// fsKeepFile overwrites the setup file that waits once no password form holds it; the forms call it when they change.
func (m *Model) fsKeepFile() {
	if f := m.set.form; f == nil || f.kind != formFsFilePassword {
		m.sec.setup.dropFile()
	}
}

// fsFileOK says a setup file can be planned in this phase: this login has a step of the setup to run.
func (m *Model) fsFileOK(p setupPhase) bool {
	switch p {
	case setupAdmin, setupStep, setupOffer, setupDone:
		return m.sec.setup.file == nil
	}
	return false
}

// fsFileForm asks for the text of the setup file.
func (m *Model) fsFileForm() tea.Cmd {
	f := m.newSettingsForm(formFsFile, textTitleFsFile, []kittui.FormField{
		{ID: fieldFsFile, Kind: kittui.FieldMaskedBlock, Label: textFieldFsFile, Hint: textHintFsFile}})
	if f != nil {
		f.form.SetLead(textLeadFsFile)
	}
	return m.openForm(f)
}

func (m *Model) submitFsFile(_ *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	data := []byte(v[fieldFsFile].Text)
	m.dropForm()
	m.sec.setup.profile = false
	return m.fsPlanFile(data)
}

// fsTakeFile decides on a file given with --file after a reading: it is planned where this login runs a step, waits
// while this login has a change to confirm, and is dropped otherwise.
func (m *Model) fsTakeFile() tea.Cmd {
	s := &m.sec.setup
	if s.file == nil || m.modal != nil || m.set.form != nil {
		return nil
	}
	phase, _ := m.fsNext()
	switch phase {
	case setupAdmin, setupStep, setupOffer, setupDone:
		data := s.file
		s.file, s.profile = nil, false
		return m.fsPlanFile(data)
	case setupPortConfirm, setupFirewallConfirm:
		return nil
	}
	s.dropFile()
	m.result = m.text.Lookup(textFsFileUnused)
	return nil
}

// fsFileInput is what the plan takes from the host and the page.
func (m *Model) fsFileInput(password []byte) firstsetup.FileInput {
	s := &m.sec.setup
	in := firstsetup.FileInput{Password: password, OpenPorts: s.ports, NoPortList: s.noPortList, KnownAreas: hostareas.Known}
	in.Refusal = func(id string, args []string) string {
		_, refusal := m.planHost(hostAsk{id: id, args: args})
		return refusal
	}
	if s.src.SuggestPort != nil {
		in.SuggestPort = s.src.SuggestPort()
	}
	if days, start, ok := m.fsUpdatesTime(); ok {
		in.Days, in.Start, in.Zone = days, start, s.sched.Zone
	}
	return in
}

// fsPlanFile checks the file against the host and shows the overview, after asking for the password of a new
// administrator that the file lacks. data is overwritten here or, while that question is open, when it closes.
func (m *Model) fsPlanFile(data []byte) tea.Cmd {
	s := &m.sec.setup
	plan, err := s.st.FromFile(data, m.fsFileInput(nil))
	switch {
	case err != nil:
		m.failure = m.text.Lookup(textFsFileBad, err.Error())
	case plan.NeedPassword:
		s.dropFile()
		s.file = data
		return m.fsFilePasswordForm()
	}
	zeroAll(data)
	if err == nil {
		m.fsOverview(plan, nil, false)
	}
	return nil
}

func (m *Model) fsFilePasswordForm() tea.Cmd {
	f := m.newSettingsForm(formFsFilePassword, textTitleFsFilePassword, []kittui.FormField{
		maskedField(fieldUserFirst, textFieldInitial, textHintFsPassword),
		maskedField(fieldUserRepeat, textFieldRepeat, textHintRepeat)})
	if f == nil {
		m.sec.setup.dropFile()
		return nil
	}
	f.form.SetLead(textLeadFsFilePassword)
	return m.openForm(f)
}

// newFilePassword makes the random password of the administrator of a setup file; tests replace it with a fixed one.
var newFilePassword = firstsetup.RandomPassword

func (m *Model) submitFsFilePassword(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	s := &m.sec.setup
	password, random := v[fieldUserFirst].Text, false
	if password == "" && v[fieldUserRepeat].Text == "" {
		var err error
		if password, err = newFilePassword(); err != nil {
			f.problem(err.Error(), m.text.Lookup(textFormFix))
			return nil
		}
		random = true
	} else if ps := m.secretProblems(password, v[fieldUserRepeat].Text); len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	data := s.file
	s.file = nil
	m.dropForm()
	pw := []byte(password)
	plan, err := s.st.FromFile(data, m.fsFileInput(pw))
	zeroAll(data)
	if err != nil {
		zeroAll(pw)
		m.failure = m.text.Lookup(textFsFileBad, err.Error())
		return nil
	}
	m.fsOverview(plan, pw, random)
	return nil
}

// fsRunnable are the leading actions this login may run: the session of root stops before an action that must run
// from the administrator's login, any login before one that must come in through another port.
func (m *Model) fsRunnable(acts []firstsetup.Action) []firstsetup.Action {
	s := &m.sec.setup
	i := slices.IndexFunc(acts, func(a firstsetup.Action) bool {
		return a.FromAdmin && s.src.ActingUID == 0 || a.FromPort != 0 && a.FromPort != s.login
	})
	if i < 0 {
		return acts
	}
	return acts[:i]
}

// fsFileAreas are the choices of the purpose areas the plan writes after its actions; none when the run stops before
// its end or the page cannot write them.
func (m *Model) fsFileAreas(plan firstsetup.FilePlan, whole bool) []fsAreaChange {
	if !whole || plan.Areas == nil || m.sec.setup.src.SetArea == nil {
		return nil
	}
	var out []fsAreaChange
	for _, c := range areaChoices {
		if on, ok := plan.Areas[c.area]; ok {
			out = append(out, fsAreaChange{c.area, on})
		}
	}
	return out
}

// fsFileRun is what one confirmation runs: the actions as a chain of questions asked once, then the areas.
type fsFileRun struct {
	asks  []hostAsk
	areas []fsAreaChange
	lines []kittui.DialogLine
	// danger and irreversible are set when one of the changes is asked that way on its own.
	danger, irreversible bool
}

// fsFileChain builds the chain of the actions with the lines that show each with its commands. password, when set, is
// the password of a new administrator that no message may show. The secrets of acts are copied into the chain.
func (m *Model) fsFileChain(acts []firstsetup.Action, password []byte) (fsFileRun, string) {
	t := m.text
	var r fsFileRun
	for i, a := range acts {
		ask := m.fsAskOf(a)
		if a.ID == hostchange.ActionUserCreate {
			ask.mask = [][]byte{fsCreatePassword(a.Secret, password)}
		}
		r.asks = append(r.asks, ask)
		p, refusal := m.planHost(ask)
		if refusal != "" {
			r.wipe()
			return fsFileRun{}, refusal
		}
		r.lines = append(r.lines, kittui.DialogLine{Text: t.Lookup(textFsFileStep, i+1, ask.question)})
		r.lines = append(r.lines, ask.lead...)
		if ask.risk != "" {
			r.lines = append(r.lines, kittui.DialogLine{Text: ask.risk, Style: kittui.StyleWarn})
		}
		for _, c := range p.commands {
			r.lines = append(r.lines, kittui.DialogLine{Prefix: "$ ", Text: c, Style: kittui.StyleHint})
		}
		r.danger = r.danger || ask.danger || ask.risk != "" || p.notReversible != ""
		r.irreversible = r.irreversible || ask.risk != "" || p.notReversible != ""
	}
	for i := range len(r.asks) - 1 {
		r.asks[i].next = &r.asks[i+1]
	}
	return r, ""
}

// fsCreatePassword is the password inside the input of user.create, as a buffer of its own to mask and overwrite.
func fsCreatePassword(secret, typed []byte) []byte {
	if len(typed) > 0 {
		return slices.Clone(typed)
	}
	var in hostchange.CreateInput
	if json.Unmarshal(secret, &in) != nil {
		return nil
	}
	return []byte(in.Password)
}

// wipe overwrites the secrets of every action of the run, linked or not.
func (r fsFileRun) wipe() {
	for _, a := range r.asks {
		zeroAll(append([][]byte{a.secret}, a.mask...)...)
	}
}

// fsOverview shows what the file does and asks once for all of it. password is the one typed or made for a new
// administrator, random says it was made and is shown here once; it and the secrets of the plan are overwritten here,
// the copies in the chain when it ran or the question is dropped.
func (m *Model) fsOverview(plan firstsetup.FilePlan, password []byte, random bool) {
	t, s := m.text, &m.sec.setup
	acts := m.fsRunnable(plan.Actions)
	run, refusal := m.fsFileChain(acts, password)
	for _, a := range plan.Actions {
		zeroAll(a.Secret)
	}
	defer zeroAll(password)
	if refusal != "" {
		m.failure = t.Lookup(kittui.TextError, refusal)
		return
	}
	run.areas = m.fsFileAreas(plan, len(acts) == len(plan.Actions))
	lead := m.fsOverviewLead(plan, acts, run, password, random)
	finish := func() { s.fromFile, s.fileOpen = true, plan.Open }
	if len(run.asks) == 0 && len(run.areas) == 0 {
		finish()
		m.fsFileNotice(m.fsWording(textFsFileNothing, textFsProfileNothing), lead)
		return
	}
	if n := len(run.asks); n > 0 {
		last := &run.asks[n-1]
		areas := run.areas
		last.then = func(applied bool) tea.Cmd {
			if applied && len(areas) > 0 {
				return tea.Batch(m.fsWriteAreas(areas), m.readFirstSetup())
			}
			return m.readFirstSetup()
		}
	}
	yes := func() tea.Cmd {
		finish()
		if len(run.asks) == 0 {
			return m.fsWriteAreas(run.areas)
		}
		return m.runHostChange(run.asks[0])
	}
	if slices.ContainsFunc(run.asks, installsRecipe) {
		apply := yes
		yes = func() tea.Cmd { return m.beforeInstall(apply, run.wipe) }
	}
	m.fsAskFile(m.fsWording(textAskFsFile, textAskFsProfile), t.Lookup(textFsFileWhat, len(run.asks)+len(run.areas)), run, lead, yes)
}

// fsAreaLabel is the label of a purpose area.
func fsAreaLabel(area string) kittui.TextID {
	for _, c := range areaChoices {
		if c.area == area {
			return c.label
		}
	}
	return kittui.TextID(area)
}

// fsAskFile shows the one question of the run. The overview can be long, so the details scroll with the keys too.
func (m *Model) fsAskFile(question, consequence string, run fsFileRun, lead []kittui.DialogLine, yes func() tea.Cmd) {
	spec := kittui.DialogSpec{Title: m.fsTitle(), Question: question, Consequence: consequence, Details: lead,
		Irreversible: run.irreversible, Answers: []kittui.Answer{{Action: actYes, Label: textAnswerRunChange}, {Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: fsScrollKeys()}
	if run.danger {
		spec.Danger = actYes
	}
	dialog, err := m.newDialog(spec)
	if err != nil {
		run.wipe()
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(m.fsTitle()), dialog: dialog, yes: yes, drop: run.wipe}
}

// fsFileNotice shows the overview of a file of which nothing runs in this login.
func (m *Model) fsFileNotice(title string, lines []kittui.DialogLine) {
	if len(lines) == 0 {
		lines = []kittui.DialogLine{{Text: m.text.Lookup(textFsNothing)}}
	}
	dialog, err := m.newDialog(kittui.DialogSpec{Title: m.fsTitle(), Question: title, Notice: true, Details: lines,
		Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo, Keys: fsScrollKeys()})
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(m.fsTitle()), dialog: dialog}
}

func fsScrollKeys() kittui.DialogKeys {
	return kittui.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown}
}

// fsFileTexts are the sentences about the setup file below those of the phase.
func (m *Model) fsFileTexts(phase setupPhase) []string {
	t, s := m.text, &m.sec.setup
	var out []string
	switch {
	case phase == setupAdmin:
		out = append(out, t.Lookup(textFsFileOr))
	case s.file != nil && (phase == setupPortConfirm || phase == setupFirewallConfirm):
		out = append(out, t.Lookup(textFsFileWaits))
	case s.fromFile && slices.Contains([]setupPhase{setupWait, setupContinue, setupPortLogin, setupFirewallConfirm}, phase):
		out = append(out, m.fsWording(textFsFileAgain, textFsProfileAgain))
	}
	if open := m.fsOpenTexts(s.fileOpen); len(open) > 0 {
		out = append(out, strings.Join(open, "\n"))
	}
	return out
}
