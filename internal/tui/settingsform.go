package tui

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

type formKind int

const formNotifyEdit formKind = formSchedule + 1

const (
	formCred formKind = iota
	formWindow
	formNotifyBasics
	formNotifyDetail
)

// settingsForm is an open form of the Settings area. Its masked fields are read once, when the person saves;
// nothing of them is kept in the model.
type settingsForm struct {
	kind  formKind
	title kittui.TextID
	form  *kittui.Form
	pathState
	// notify is what the first step of a channel collected.
	notify control.NotifyAddArgs
	// edit is the channel an edit form changes.
	edit *control.NotifyChannelInfo
	stackSettings
	// dirs and stackDir are the missing directories and the stack folder a data directory form is about.
	dirs     []control.DirInfo
	stackDir string
	// lists are the editors of the list fields of the form by field; editor is the one that is open.
	lists  map[kittui.FieldID]*listEditor
	editor *listEditor
	// eff and shown are the proposal a secret form belongs to: its content and the state it was shown in.
	eff   *kindEffect
	shown *proposalCtx
	// user is what a form of Host > Users is about, group what a form of Host > Groups is about.
	user  *userForm
	group *hostadmin.Group
	// suspicion is what a form that clears a suspicion is about.
	suspicion *control.HostSuspicion
	// rekey is the host key a rekey form is about.
	rekey *rekeyFlow
	// src is the profile source a host key form is about.
	src *profileSourceFlow
	// removal is the stack a form of removing a stack is about.
	removal *stackRemoveFlow
	// hov is the approval of a handover that a form belongs to.
	hov *handoverFlow
	// exported is the profile that the save form of the Profiles page writes.
	exported string
	// folder is the folder a form of Host > Folders changes.
	folder *hostadmin.Folder
	// hprop is the proposal of the host a password form belongs to.
	hprop *hostProposalDetail
	// offer is the approval of a proposed profile whose new administrator the password form is about.
	offer *profileOffer
	// engine is the deploy service a window form sets the own window of; empty for the host window.
	engine string
	// limits are the limits a form of the page Limits changes.
	limits control.StackLimitsResult
	// station is what a form of Host > Control stations is about: the group to turn on, or the role the invitation
	// showed last.
	station string
	// titleArg is the name of the host the title of the form names.
	titleArg string
	// file is the archive file a restore from a file reads.
	file string
	// setup is what the stack of a grant form has set up.
	setup *grantSetup
	// csug is the suggested HTTP check of a check form.
	csug *checkSuggest
	// bk is what the forms of a new backup target collected.
	bk *backupDraft
	// xp is what the forms of the export of a stack collected.
	xp *exportDraft
	// imp is what the form of the import of a stack collected.
	imp *importDraft
	// rcp is the recipe a form of Software sets up.
	rcp *recipeForm
	as  *assessForm // the finding a reason form of the Assessment page is about
	// ctl is the form of the view of the control station it shows.
	ctl *controlview.Form
}

// input is the input focus of the form, or of the editor that is open in it.
func (f *settingsForm) input() kittui.InputFocus {
	if f.editor != nil {
		return f.editor.input()
	}
	return f.form.Input()
}

// pasteTo is the form that takes a paste: the entry form of the open editor, else the form.
func (f *settingsForm) pasteTo() *kittui.Form {
	if f.editor != nil {
		return f.editor.entry
	}
	return f.form
}

// problem shows a problem without a field above the form.
func (f *settingsForm) problem(cause, next string) {
	f.form.SetProblems([]kittui.FormProblem{{Cause: cause, NextStep: next}})
}

func (f *settingsForm) problems(ps ...kittui.FormProblem) { f.form.SetProblems(ps) }

// openForm shows a form; nil, from a form the kit refused, shows nothing.
func (m *Model) openForm(f *settingsForm) tea.Cmd {
	if f != nil {
		m.set.form = f
	}
	m.fsKeepFile()
	return nil
}

// changesSaved reports whether the form changes values that are saved: it compares with them and offers to save once one
// differs. Every other form is a step to an action and may be right as it opens, so its buttons always stand.
func (k formKind) changesSaved() bool {
	switch k {
	case formNotifyEdit, formUserGroups, formGroupMembers, formHostFolder, formStackLimits, formResources, formPropFilter:
		return true
	}
	return (&settingsForm{kind: k}).isPage()
}

func (m *Model) newSettingsForm(kind formKind, title kittui.TextID, fields []kittui.FormField) *settingsForm {
	return m.newSectionForm(kind, title, nil, fields)
}

// newSectionForm is newSettingsForm with named sections; every field names one of them.
func (m *Model) newSectionForm(kind formKind, title kittui.TextID, sections []kittui.FormSection, fields []kittui.FormField) *settingsForm {
	// The buttons of a form with one field stand always: without them tab, which the hints name, leads nowhere.
	spec := kittui.FormSpec{Fields: fields, Sections: sections, Keys: formKeys(), Creates: !kind.changesSaved(), ButtonsBelow: len(fields) == 1,
		Buttons: []kittui.FormButton{{Action: actSave, Label: textKeySave, Primary: true}, {Action: actBack, Label: kittui.TextKeyDiscard}}}
	if kind == formGeneral {
		// The preferences of the device take effect at once, so there is nothing to save.
		spec.Keys.Save, spec.Buttons, spec.Apply = "", nil, m.applyGeneral
	}
	form, err := kittui.NewForm(spec, m.pageKeys(), m.text)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	return &settingsForm{kind: kind, title: title, form: form}
}

func (m *Model) notifyBasicsForm() *settingsForm {
	events := m.eventChoices()
	return m.newSettingsForm(formNotifyBasics, textTitleNotify, []kittui.FormField{
		textField("name", textFieldName, textHintName, ""),
		{ID: "type", Kind: kittui.FieldChoice, Label: textFieldType, Hint: textHintType, Choices: []kittui.Choice{
			choice(control.NotifyWebhook, textTypeWebhook), choice(control.NotifySlack, textTypeSlack),
			choice(control.NotifyTelegram, textTypeTelegram), choice(control.NotifySMTP, textTypeSMTP)}},
		{ID: "events", Kind: kittui.FieldMultiple, Label: textFieldEvents, Hint: textHintEvents, Choices: events},
	})
}

// notifySecretFields are the masked fields of the secret parts of a channel type, in the order they are asked.
// The password of an SMTP channel counts only with a user.
func notifySecretFields(typ string) []kittui.FormField {
	switch typ {
	case control.NotifyWebhook:
		return []kittui.FormField{maskedField("secret", textFieldWebhookURL, textHintWebhookURL),
			maskedField("key", textFieldSigningKey, textHintSigningKey)}
	case control.NotifySlack:
		return []kittui.FormField{maskedField("secret", textFieldSlackURL, textHintSlackURL)}
	case control.NotifyTelegram:
		return []kittui.FormField{maskedField("secret", textFieldBotToken, textHintBotToken)}
	case control.NotifySMTP:
		return []kittui.FormField{maskedField("secret", textFieldPassword, textHintPassword)}
	}
	return nil
}

// notifyDetailForm asks for the settings and secret parts of the type the first step chose.
func (m *Model) notifyDetailForm(basics control.NotifyAddArgs) *settingsForm {
	var fields []kittui.FormField
	switch basics.Type {
	case control.NotifyWebhook:
		fields = notifySecretFields(basics.Type)
	case control.NotifySlack:
		fields = notifySecretFields(basics.Type)
	case control.NotifyTelegram:
		fields = []kittui.FormField{notifySecretFields(basics.Type)[0],
			textField("chat_id", textFieldChatID, textHintChatID, ""), textField("base_url", textFieldBaseURL, textHintBaseURL, "")}
	case control.NotifySMTP:
		fields = []kittui.FormField{textField("host", textFieldHost, textHintHost, ""), textField("port", textFieldPort, textHintPort, ""),
			{ID: "security", Kind: kittui.FieldChoice, Label: textFieldSecurity, Hint: textHintSecurity,
				Choices: []kittui.Choice{choice("starttls", textSecStartTLS), choice("tls", textSecTLS)}},
			textField("user", textFieldUser, textHintUser, ""), notifySecretFields(basics.Type)[0],
			textField("from", textFieldFrom, textHintFrom, ""), textField("to", textFieldTo, textHintTo, "")}
		fields = append(fields, lookFields(m, control.NotifyChannelInfo{}, false)...)
	}
	fields = append(append(fields, m.immediateFields(basics.Type, nil, textHintImmediateAdd)...), notifyLogsField())
	fields = append(fields, m.reportFields(control.NotifyReportWeekly)...)
	f := m.newSettingsForm(formNotifyDetail, textTitleNotifyDetail, fields)
	if f != nil {
		f.notify = basics
	}
	return f
}

// submitForm checks a saved form and, when it holds up, opens the confirmation of what it would change. A form
// that does not hold up stays open with its problems under the fields.
func (m *Model) submitForm() tea.Cmd {
	f := m.set.form
	if f == nil || m.formBlocked() {
		return nil
	}
	v := f.form.Values()
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	switch f.kind {
	case formHost:
		return m.submitHost(f)
	case formFolder:
		return m.submitFolderForm(f, text("path"))
	case formFolderURL:
		return m.submitFolderURL(f, text("url"))
	case formFolderInclude:
		return m.submitFolderInclude(v)
	case formFolderEngine:
		return m.submitFolderEngine(v)
	case formAdoptTarget, formAdoptMulti:
		return m.submitAdoptTarget(v)
	case formPropFilter, formProposalReject, formBatchReject, formProposalSecrets:
		return m.submitProposalForm(f, v)
	case formGrantExpiry:
		return m.submitGrantExpiry(f, text("expires"))
	case formCred:
		return m.submitCredential(f, string(v["kind"].Choice), text("host"), text("user"), v["token"].Text)
	case formWindow, formSchedule:
		return m.submitWindowOrSchedule(f, text)
	case formNotifyBasics:
		return m.submitNotifyBasics(f, text("name"), string(v["type"].Choice), v["events"].Selected)
	case formNotifyDetail:
		return m.submitNotifyDetail(f, v)
	case formNotifyEdit:
		return m.submitNotifyEdit(f, v)
	case formHookListen:
		return m.submitHookListen(f, text("listen"))
	case formGrant:
		return m.submitGrant(f, v)
	case formSecret:
		return m.submitSecret(f, text("key"), v["value"].Text)
	case formDataDirs:
		return m.submitDataDirs(f, text("owner"), text("mode"))
	case formUpdate:
		return m.submitUpdate(f, v)
	case formBackup:
		return m.submitBackup(f, v)
	case formCompose:
		return m.submitCompose(f)
	case formCheck:
		return m.submitCheck(f, v)
	case formKey:
		return m.submitKey(f, v)
	case formUserCreate:
		return m.submitUserCreate(f, v)
	case formUserGroups:
		return m.submitUserGroups(f, v)
	case formUserSecret:
		return m.submitUserSecret(f, v)
	}
	return m.submitHostForm(f, v)
}

func (m *Model) bad(field string, cause kittui.TextID, args ...any) kittui.FormProblem {
	return kittui.FormProblem{Field: kittui.FieldID(field), Cause: m.text.Lookup(cause, args...), NextStep: m.text.Lookup(textFormFix)}
}

// splitList splits a comma list and drops blanks.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var channelNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

func (m *Model) submitNotifyBasics(f *settingsForm, name, typ string, events []kittui.ChoiceID) tea.Cmd {
	if !channelNameRe.MatchString(name) {
		f.problems(m.bad("name", textProblemChannelName))
		return nil
	}
	args := control.NotifyAddArgs{Name: name, Type: typ}
	for _, e := range events {
		args.Events = append(args.Events, string(e))
	}
	return m.openForm(m.notifyDetailForm(args))
}

func (m *Model) submitNotifyDetail(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	secret := func(id string) string { return v[kittui.FieldID(id)].Text }
	args := f.notify
	var ps []kittui.FormProblem
	needSecret := func(id string) string {
		s := secret(id)
		if !validCredentialValue(s) {
			ps = append(ps, m.bad(id, textProblemSecret))
		}
		return s
	}
	require := func(id string) string {
		s := text(id)
		if s == "" {
			ps = append(ps, m.bad(id, textProblemRequired))
		}
		return s
	}
	logo := ""
	args.SendLogs, args.Report = v["send_logs"].Choice == choiceOn, string(v["report"].Choice)
	switch args.Type {
	case control.NotifyWebhook:
		args.Secret, args.Key = needSecret("secret"), needSecret("key")
	case control.NotifySlack:
		args.Secret = needSecret("secret")
	case control.NotifyTelegram:
		args.Secret, args.ChatID, args.BaseURL = needSecret("secret"), require("chat_id"), text("base_url")
	case control.NotifySMTP:
		var sps []kittui.FormProblem
		logo, sps = m.smtpAddArgs(&args, v)
		ps = append(ps, sps...)
	}
	if args.ImmediateEvents = immediateValues(v, args.Type); len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	ctx := m.settingsCtx()
	m.askSetting(settingChange{title: textTitleNotify, question: m.text.Lookup(textAskNotifyAdd, args.Name, args.Type),
		consequence: m.notifyAddConsequence(args), op: opNotifyAdd, name: args.Name,
		direct: func(b Backend) (any, error) { return b.NotifyAdd(ctx, args) },
		args:   m.settingsArgs(notifyAddCommand(args, logo)),
		input:  secretInput(notifyAddInput(args)),
		decode: decodeNotifyAdd})
	return nil
}

// formKeyStep hands a key to the open form.
func (m *Model) formKeyStep(msg tea.KeyPressMsg) tea.Cmd {
	f := m.set.form
	if f.editor != nil {
		return m.editorKey(f, msg)
	}
	act, handled := f.form.Update(msg)
	if act == actEnter && handled && m.openEditor(f) {
		return nil
	}
	if cmd, done := m.formAct(act, handled); done {
		return cmd
	}
	if id, ok := m.pageKeys().Match(msg, f.form.Input()); ok {
		switch {
		case id == actForceQuit:
			return m.quit()
		case id == actUp && !handled && f.isPage():
			// Up above the first field leaves the form for the line above it.
			return m.leaveForm(func() tea.Cmd { m.setZone(m.above()); return nil })
		}
	}
	return nil
}

// formAct runs what a key or a click of the form reported; done is false where the form did not take it.
func (m *Model) formAct(act kittui.ActionID, handled bool) (cmd tea.Cmd, done bool) {
	m.resetOwnServer()
	switch {
	case act == actSave && handled:
		return m.submitForm(), true
	case act == actBack:
		return m.discardForm(), true
	}
	return nil, handled
}

// dropForm closes the open form.
func (m *Model) dropForm() {
	m.set.form = nil
	m.fsKeepFile()
}

func (m *Model) settingsBusy() bool { return m.set.busy }

// formBlocked says the open form takes no input: a write of the service is under way. The General form stays
// usable, as saving it reaches no service.
func (m *Model) formBlocked() bool {
	f := m.set.form
	return m.settingsBusy() && (f == nil || f.kind != formGeneral)
}

// discardForm ends the form; nothing is kept of it. A form with changes asks first and stays open until the
// answer, the question names no value.
func (m *Model) discardForm() tea.Cmd {
	f := m.set.form
	if f.isPage() {
		// A page stays its form; discarding starts it again and leaves it for the line above.
		return m.leaveForm(func() tea.Cmd { m.discardPage(f); m.setZone(m.above()); return nil })
	}
	if !f.form.Changed() {
		m.dropForm()
		return nil
	}
	m.ask(textTitleDiscard, m.text.Lookup(textAskDiscard), m.text.Lookup(textWhatDiscard), nil, true, func() tea.Cmd {
		if m.set.form == f {
			m.dropForm()
		}
		return nil
	})
	return nil
}
