package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Every step runs as actions of the register: one question shows the first action with its commands and the actions
// that follow it in the same step with theirs, and y runs them one after another.

const (
	formFsAdmin formKind = 917
	formFsPort  formKind = 918
)

const fieldFsRootKeys = "rootkeys"

// fsRun starts the next step: a form where the step needs input, else its question.
func (m *Model) fsRun() tea.Cmd {
	phase, acts := m.fsNext()
	switch phase {
	case setupAdmin:
		return m.fsAdminForm()
	case setupPortConfirm:
		st := m.sec.setup.st
		return m.askFsConfirm(st.TrialID, m.text.Lookup(textAskFsConfirm, st.NewPort), m.text.Lookup(textFsPortThen))
	case setupFirewallConfirm:
		return m.askFsConfirm(m.sec.setup.st.FirewallTrial, m.text.Lookup(textAskFsFwConfirm), m.text.Lookup(textFsFwConfirmThen))
	case setupOffer:
		switch m.fsOffered() {
		case firstsetup.StepPort:
			return m.fsPortForm()
		case firstsetup.StepAreas:
			return m.fsAreasForm()
		case firstsetup.StepRestore:
			m.fsLeave(firstsetup.StepRestore)
			m.bk.page = bkWhole
			return m.enter(areaBackups)
		}
	}
	if len(acts) == 0 {
		return nil
	}
	ask, refusal := m.fsAsk(acts)
	if refusal != "" {
		ask.wipe()
		m.failure = m.text.Lookup(kittui.TextError, refusal)
		return nil
	}
	m.askHost(ask, nil)
	return nil
}

// fsAsk chains the actions of one step into one question. refusal is the reason an action after the first is
// refused; the first one's is shown by the question itself.
func (m *Model) fsAsk(acts []firstsetup.Action) (hostAsk, string) {
	var next *hostAsk
	var lead []kittui.DialogLine
	for i := len(acts) - 1; i >= 0; i-- {
		a := m.fsAskOf(acts[i])
		a.next = next
		next = &a
		if i == 0 {
			break
		}
		p, refusal := m.planHost(a)
		if refusal != "" {
			return *next, refusal
		}
		lines := []kittui.DialogLine{{Text: m.text.Lookup(textFsThen, a.question)}}
		for _, c := range p.commands {
			lines = append(lines, kittui.DialogLine{Prefix: "$ ", Text: c, Style: kittui.StyleHint})
		}
		lead = append(append(lines, a.lead...), lead...)
	}
	first := *next
	first.lead = append(first.lead, lead...)
	return first, ""
}

// fsAskOf is one action of the setup with the sentence and the notes of its question.
func (m *Model) fsAskOf(a firstsetup.Action) hostAsk {
	t := m.text
	ask := hostAsk{id: a.ID, args: a.Args, secret: slices.Clone(a.Secret), then: func(bool) tea.Cmd { return m.readFirstSetup() }}
	switch a.ID {
	case hostchange.ActionUserCreate:
		ask.question = t.Lookup(textAskFsCreate, a.Args[0])
	case hostchange.ActionUserSetAdmin:
		ask.question = t.Lookup(textAskFsAdmin, a.Args[0])
	case hostchange.ActionUserAddKey:
		k, _ := hostchange.ParseKey(string(a.Secret))
		ask.question = t.Lookup(textAskFsKey, a.Args[0], k.Fingerprint)
	case hostchange.ActionSSHHarden:
		ask.question, ask.lead = t.Lookup(textAskSSH), m.sshHardenLead()
	case hostchange.ActionUserLock:
		ask.question = t.Lookup(textAskFsLock)
		ask.risk = t.Lookup(textRiskRoot) + " " + t.Lookup(textFsRootRisk, m.sec.setup.st.Admin)
	case hostchange.ActionFirewallOpen:
		ask.question = t.Lookup(textAskSSHPortOpen, a.Args[0])
	case hostchange.ActionSSHPort:
		port := a.Args[0]
		ask.question, ask.revertAfter = t.Lookup(textAskSSHPort, port), sshRevertAfter
		ask.lead = []kittui.DialogLine{{Text: t.Lookup(textAskSSHPortBack, port, sshRevertAfter), Style: kittui.StyleWarn}}
		ask.doneBack = func(id string) string { return t.Lookup(textFsPortDone, id, sshRevertAfter, port) }
	case hostchange.ActionSSHPortFinish:
		ask.question = t.Lookup(textAskSSHFinish, a.Args[0])
		ask.lead = []kittui.DialogLine{{Text: t.Lookup(textAskSSHFinishWhat, a.Args[0])}}
	case hostchange.ActionFirewallClose:
		ask.question, ask.danger = t.Lookup(textAskSSHClose, a.Args[0]), true
	default:
		m.fsOptionalAsk(a, &ask)
	}
	return ask
}

// fsAdminForm asks for the administrator; the keys of root are offered to take over.
func (m *Model) fsAdminForm() tea.Cmd {
	s := &m.sec.setup
	s.keys = nil
	if s.src.RootKeys != nil {
		keys, err := s.src.RootKeys()
		if err != nil {
			m.failure = m.text.Lookup(kittui.TextError, err.Error())
		}
		s.keys = keys
	}
	fields := []kittui.FormField{
		textField(fieldUserName, textFieldUserName, textHintUserName, ""),
		maskedField(fieldUserFirst, textFieldInitial, textHintFsPassword),
		maskedField(fieldUserRepeat, textFieldRepeat, textHintRepeat),
	}
	if len(s.keys) > 0 {
		choices := make([]kittui.Choice, len(s.keys))
		for i, k := range s.keys {
			choices[i] = kittui.Choice{ID: kittui.ChoiceID(strconv.Itoa(i)), Label: dataLabel(strings.TrimSpace(k.Type + " " + k.Comment + " " + k.Fingerprint))}
		}
		fields = append(fields, kittui.FormField{ID: fieldFsRootKeys, Kind: kittui.FieldMultiple, Label: textFieldFsRootKeys,
			Hint: textHintFsRootKeys, Choices: choices})
	}
	fields = append(fields, kittui.FormField{ID: fieldUserKeys, Kind: kittui.FieldMaskedBlock, Label: textFieldKeys, Hint: textHintFsKeys})
	f := m.newSettingsForm(formFsAdmin, textTitleFsAdmin, fields)
	if f != nil {
		f.form.SetLead(textLeadFsAdmin)
	}
	return m.openForm(f)
}

func (m *Model) submitFsAdmin(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	s := &m.sec.setup
	name := strings.TrimSpace(v[fieldUserName].Text)
	var ps []kittui.FormProblem
	if !accountName.MatchString(name) || name == "root" {
		ps = append(ps, m.bad(fieldUserName, textProblemUserName))
	}
	i := slices.IndexFunc(s.st.Users, func(u hostadmin.User) bool { return u.Name == name })
	password, random := v[fieldUserFirst].Text, false
	switch {
	case i >= 0:
		password = ""
	case password == "" && v[fieldUserRepeat].Text == "":
		var err error
		if password, err = firstsetup.RandomPassword(); err != nil {
			f.problem(err.Error(), m.text.Lookup(textFormFix))
			return nil
		}
		random = true
	default:
		ps = append(ps, m.secretProblems(password, v[fieldUserRepeat].Text)...)
	}
	keys, problem := m.fsKeys(v)
	switch {
	case problem != "":
		ps = append(ps, m.bad(fieldUserKeys, problem, maxFormKeys))
	case len(keys) == 0 && (i < 0 || len(s.st.Users[i].SSHKeys) == 0):
		ps = append(ps, m.bad(fieldUserKeys, textProblemFsKey))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	return m.askFsAdmin(f, firstsetup.Input{Admin: name, Password: []byte(password), Keys: keys}, random)
}

// fsKeys are the keys pasted and the keys of root ticked.
func (m *Model) fsKeys(v map[kittui.FieldID]kittui.FormValue) ([]string, kittui.TextID) {
	keys, problem := parseKeys(v[fieldUserKeys].Text)
	for _, id := range v[fieldFsRootKeys].Selected {
		n, err := strconv.Atoi(string(id))
		if err == nil && n < len(m.sec.setup.keys) && !slices.Contains(keys, m.sec.setup.keys[n].Line) {
			keys = append(keys, m.sec.setup.keys[n].Line)
		}
	}
	return keys, problem
}

// askFsAdmin asks for the actions that make the administrator. A random password is shown once, in the question.
func (m *Model) askFsAdmin(f *settingsForm, in firstsetup.Input, random bool) tea.Cmd {
	t := m.text
	acts, err := m.sec.setup.st.Plan(in)
	if err != nil {
		f.problem(err.Error(), t.Lookup(textFormFix))
		return nil
	}
	acts = stepActions(acts)
	ask, refusal := m.fsAsk(acts)
	for _, a := range acts {
		zeroAll(a.Secret)
	}
	if refusal != "" {
		ask.wipe()
		f.problem(refusal, t.Lookup(textFormFix))
		return nil
	}
	if acts[0].ID == hostchange.ActionUserCreate {
		ask.mask = [][]byte{in.Password}
		note := []kittui.DialogLine{{Text: t.Lookup(textFsMustChange, in.Admin)}}
		if random {
			note = append(note, kittui.DialogLine{Text: t.Lookup(textFsPassword, in.Admin, string(in.Password)), Style: kittui.StyleWarn})
		}
		ask.lead = append(note, ask.lead...)
	}
	if m.askHost(ask, f) {
		m.dropForm()
	}
	return nil
}

// fsPortForm asks for the new port of SSH, with a suggestion.
func (m *Model) fsPortForm() tea.Cmd {
	s := &m.sec.setup
	suggested := ""
	if s.src.SuggestPort != nil {
		if p := s.src.SuggestPort(); p > 0 {
			suggested = strconv.Itoa(p)
		}
	}
	f := m.newSettingsForm(formFsPort, textTitleSSHPort, []kittui.FormField{textField(fieldSSHPort, textFieldSSHPort, textHintSSHPort, suggested)})
	if f != nil {
		lead := textLeadSSHPortForeig
		if s.st.Leads() {
			lead = textLeadSSHPortUFW
		}
		f.form.SetLead(lead)
	}
	return m.openForm(f)
}

func (m *Model) submitFsPort(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	port := strings.TrimSpace(v[fieldSSHPort].Text)
	n, err := strconv.Atoi(port)
	if err != nil || strconv.Itoa(n) != port || n < firstsetup.MinPort || n > firstsetup.MaxPort {
		f.problems(m.bad(fieldSSHPort, textProblemFsPort, firstsetup.MinPort, firstsetup.MaxPort))
		return nil
	}
	acts, err := m.sec.setup.st.Plan(firstsetup.Input{Port: n})
	acts = slices.DeleteFunc(acts, func(a firstsetup.Action) bool { return a.Step != firstsetup.StepPort })
	if err != nil || len(acts) == 0 {
		f.problems(m.bad(fieldSSHPort, textProblemFsPort, firstsetup.MinPort, firstsetup.MaxPort))
		return nil
	}
	ask, refusal := m.fsAsk(acts)
	if refusal != "" {
		ask.wipe()
		f.problems(kittui.FormProblem{Field: fieldSSHPort, Cause: refusal, NextStep: m.text.Lookup(textFormFix)})
		return nil
	}
	if m.askHost(ask, f) {
		m.dropForm()
	}
	return nil
}

// askFsConfirm asks to confirm the change of the journal entry id from this login: the move of the port, which came in
// through the new port, or the firewall.
func (m *Model) askFsConfirm(id, question, then string) tea.Cmd {
	t := m.text
	m.askChange(question, then, false, false, nil, []string{"qhost host confirm " + id},
		func() tea.Cmd {
			return m.runHost(HostRequest{Args: []string{"host", "confirm", id}, Terminal: true}, func(out []byte, err error) tea.Cmd {
				if err != nil {
					m.hostFailed(out, err, true)
				} else {
					m.result = t.Lookup(textRevertDone)
				}
				return tea.Batch(m.readRevert(), m.readFirstSetup())
			})
		}, nil)
	return nil
}
