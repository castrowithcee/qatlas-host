package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	textHintDigestWebhook kittui.TextID = "hint.digestwebhook"
	textFieldImmediate    kittui.TextID = "field.immediate"
	textHintImmediateAdd  kittui.TextID = "hint.immediateadd"
	textHintImmediateEdit kittui.TextID = "hint.immediateedit"
	textHintEventsEdit    kittui.TextID = "hint.eventsedit"
	textTitleNotifyEdit   kittui.TextID = "title.notifyedit"
	textAskNotifyEdit     kittui.TextID = "ask.notifyedit"
	textWhatNotifyEdit    kittui.TextID = "what.notifyedit"
	textDoneNotifyChanged kittui.TextID = "done.notifychanged"
)

func notifyEditEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldImmediate:    "Immediate events",
		textHintImmediateAdd:  "events sent at once, besides rollback-failed and recovery-failed which always are. Space ticks",
		textHintImmediateEdit: "events sent at once, besides rollback-failed and recovery-failed which always are. Space ticks. None ticked leaves the stored list as it is",
		textHintEventsEdit:    "space ticks. None ticked leaves the stored list as it is",
		textTitleNotifyEdit:   "Change the notification channel %s",
		textAskNotifyEdit:     "Change the settings of the channel %s?",
		textWhatNotifyEdit:    "The service checks the channel again and keeps its secret parts as they are.",
		textDoneNotifyChanged: "The channel %s is changed.",
	}
}

func notifyEditGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldImmediate:    "Sofortige Ereignisse",
		textHintImmediateAdd:  "Ereignisse, die sofort gehen, außer rollback-failed und recovery-failed, die es immer tun. Leertaste hakt an",
		textHintImmediateEdit: "Ereignisse, die sofort gehen, außer rollback-failed und recovery-failed, die es immer tun. Leertaste hakt an. Nichts angehakt lässt die gespeicherte Liste, wie sie ist",
		textHintEventsEdit:    "Leertaste hakt an. Nichts angehakt lässt die gespeicherte Liste, wie sie ist",
		textTitleNotifyEdit:   "Benachrichtigungskanal %s ändern",
		textAskNotifyEdit:     "Die Einstellungen des Kanals %s ändern?",
		textWhatNotifyEdit:    "Der Dienst prüft den Kanal erneut und lässt seine geheimen Teile, wie sie sind.",
		textDoneNotifyChanged: "Der Kanal %s ist geändert.",
	}
}

// hostOnlyEvents are the events only a channel of the host can select.
var hostOnlyEvents = map[string]bool{control.NotifyEventRebootRequired: true, control.NotifyEventChangeTakenBack: true,
	control.NotifyEventOOMKilled: true, control.NotifyEventServiceFailed: true, control.NotifyEventServiceRecovered: true,
	control.NotifyEventLoginNewOrigin: true, control.NotifyEventLoginRoot: true, control.NotifyEventLoginFailures: true,
	control.NotifyEventBreakInSuspicion: true, control.NotifyEventAutostartAdded: true, control.NotifyEventRootAccessAdded: true,
	control.NotifyEventProgramChanged: true, control.NotifyEventSystemFilesChanged: true, control.NotifyEventBreakInReaction: true,
	control.NotifyEventAdminAdded: true, control.NotifyEventSSHKeyAdded: true, control.NotifyEventPortOpened: true,
	control.NotifyEventBackupFailed: true, control.NotifyEventBackupDone: true, control.NotifyEventBackupCheckFailed: true,
	control.NotifyEventResourceWarning: true, control.NotifyEventResourceCritical: true, control.NotifyEventResourceResolved: true,
	control.NotifyEventSecurityAlert: true, control.NotifyEventSecurityFinding: true, control.NotifyEventStationAction: true}

// channelEvents are the events the channels of the page shown can receive, in the order of the notifier. Only the
// channels of the host get the events of the host itself.
func (m *Model) channelEvents() []string {
	var out []string
	for _, e := range notifyEvents {
		if !hostOnlyEvents[e.id] || m.set.page == pageHostNotify {
			out = append(out, e.id)
		}
	}
	return out
}

// defaultEvents are the events a channel without a stored list receives: all of the page but proposal-submitted, which
// a channel gets only when it selects it.
func (m *Model) defaultEvents() []string {
	return slices.DeleteFunc(m.channelEvents(), func(e string) bool { return e == control.NotifyEventProposalSubmitted })
}

func (m *Model) eventChoices() []kittui.Choice {
	var out []kittui.Choice
	for _, e := range notifyEvents {
		if slices.Contains(m.channelEvents(), e.id) {
			out = append(out, choice(e.id, e.text))
		}
	}
	return out
}

func choiceIDs(ids []string) []kittui.ChoiceID {
	var out []kittui.ChoiceID
	for _, id := range ids {
		out = append(out, kittui.ChoiceID(id))
	}
	return out
}

func idStrings(ids []kittui.ChoiceID) []string {
	var out []string
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

// immediateFields are the immediate events of a channel that collects events; a webhook gets every event at once,
// so it has none.
func (m *Model) immediateFields(typ string, immediate []string, hint kittui.TextID) []kittui.FormField {
	if typ == control.NotifyWebhook {
		return nil
	}
	return []kittui.FormField{{ID: "immediate", Kind: kittui.FieldMultiple, Label: textFieldImmediate, Hint: hint, Choices: m.eventChoices(),
		Value: kittui.FormValue{Selected: choiceIDs(immediate)}}}
}

// immediateValues reads the immediate events of a form; empty when nothing is ticked or the channel is a webhook.
func immediateValues(v map[kittui.FieldID]kittui.FormValue, typ string) []string {
	if typ == control.NotifyWebhook {
		return nil
	}
	return idStrings(v["immediate"].Selected)
}

// notifyEditForm changes a stored channel: its events, digest settings and the settings of its type that are no secret.
func (m *Model) notifyEditForm(c control.NotifyChannelInfo) *settingsForm {
	events := c.Events
	if len(events) == 0 {
		events = m.defaultEvents()
	}
	fields := []kittui.FormField{{ID: "events", Kind: kittui.FieldMultiple, Label: textFieldEvents, Hint: textHintEventsEdit,
		Choices: m.eventChoices(), Value: kittui.FormValue{Selected: choiceIDs(events)}}}
	fields = append(fields, m.immediateFields(c.Type, c.ImmediateEvents, textHintImmediateEdit)...)
	fields = append(fields, m.reportFields(c.Report)...)
	switch c.Type {
	case control.NotifyTelegram:
		fields = append(fields, textField("chat_id", textFieldChatID, textHintChatID, c.ChatID),
			textField("base_url", textFieldBaseURL, textHintBaseURL, c.BaseURL))
	case control.NotifySMTP:
		fields = append(fields, m.smtpEditFields(c)...)
	}
	f := m.newSettingsForm(formNotifyEdit, textTitleNotifyEdit, fields)
	if f != nil {
		f.edit, f.titleArg = &c, c.Name
	}
	return f
}

func (m *Model) smtpEditFields(c control.NotifyChannelInfo) []kittui.FormField {
	port := ""
	if c.Port > 0 {
		port = strconv.Itoa(c.Port)
	}
	security := c.Security
	if security == "" {
		security = "starttls"
	}
	fields := []kittui.FormField{textField("host", textFieldHost, textHintHost, c.Host), textField("port", textFieldPort, textHintPort, port),
		{ID: "security", Kind: kittui.FieldChoice, Label: textFieldSecurity, Hint: textHintSecurity,
			Choices: []kittui.Choice{choice("starttls", textSecStartTLS), choice("tls", textSecTLS)},
			Value:   kittui.FormValue{Choice: kittui.ChoiceID(security)}}}
	// A login cannot be added to a channel without one, as its password cannot be set here.
	if c.User != "" {
		fields = append(fields, textField("user", textFieldUser, textHintUser, c.User))
	}
	fields = append(fields, textField("from", textFieldFrom, textHintFrom, c.From), textField("to", textFieldTo, textHintTo, strings.Join(c.To, ",")))
	return append(fields, lookFields(m, c, true)...)
}

// notifySetArgs reads the edit form into the arguments of notify.set and the logo path for the command; what is empty
// stays unchanged, except the own look of an smtp channel, where empty removes the value. Events are sent
// only when ticked differently from what the channel receives now.
func (m *Model) notifySetArgs(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) (control.NotifySetArgs, string, []kittui.FormProblem) {
	c := *f.edit
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	a := control.NotifySetArgs{Name: c.Name, Host: text("host"), From: text("from"), User: text("user"), ChatID: text("chat_id"),
		BaseURL: text("base_url"), Security: string(v["security"].Choice), To: splitList(text("to"))}
	var ps []kittui.FormProblem
	if p := text("port"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			ps = append(ps, m.bad("port", textProblemPort))
		}
		a.Port = n
	}
	a.ImmediateEvents = immediateValues(v, c.Type)
	if r := string(v["report"].Choice); r != "" && r != storedReport(c.Report) {
		a.Report = r
	}
	stored := c.Events
	if len(stored) == 0 {
		stored = m.defaultEvents()
	}
	if ticked := idStrings(v["events"].Selected); len(ticked) > 0 && !slices.Equal(ticked, stored) {
		a.Events = ticked
	}
	logo := ""
	if c.Type == control.NotifySMTP {
		var lps []kittui.FormProblem
		logo, lps = m.setLook(&a, c, text)
		ps = append(ps, lps...)
	}
	return a, logo, ps
}

func (m *Model) submitNotifyEdit(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	args, logo, ps := m.notifySetArgs(f, v)
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	ctx := m.settingsCtx()
	m.askSetting(settingChange{title: textTitleNotifyEdit, question: m.text.Lookup(textAskNotifyEdit, args.Name),
		consequence: m.text.Lookup(textWhatNotifyEdit), op: opNotifySet, name: args.Name,
		direct: func(b Backend) (any, error) {
			info, err := b.NotifySet(ctx, args)
			return notifyChanged{info}, err
		},
		args:   m.settingsArgs(notifySetCommand(args, logo)),
		decode: decodeNotifyChanged})
	return nil
}

// notifySetCommand is `notify set` for the settings of the arguments; there is no secret part in it.
func notifySetCommand(a control.NotifySetArgs, logoPath string) []string {
	argv := []string{"notify", "set"}
	list := func(flag string, v []string) {
		if len(v) > 0 {
			argv = append(argv, flag, strings.Join(v, ","))
		}
	}
	list("--events", a.Events)
	list("--immediate-events", a.ImmediateEvents)
	list("--to", a.To)
	if a.Report != "" {
		argv = append(argv, "--report", a.Report)
	}
	if a.Port != 0 {
		argv = append(argv, "--port", strconv.Itoa(a.Port))
	}
	for _, flag := range []struct{ name, value string }{{"--host", a.Host}, {"--security", a.Security}, {"--user", a.User},
		{"--from", a.From}, {"--chat-id", a.ChatID}, {"--base-url", a.BaseURL}} {
		if flag.value != "" {
			argv = append(argv, flag.name, flag.value)
		}
	}
	argv = append(argv, setLookFlags(a, logoPath)...)
	return append(argv, "--output", "json", "--", a.Name)
}

// notifyChanged is the channel as `notify set` stored it.
type notifyChanged struct{ control.NotifyChannelInfo }

func (n notifyChanged) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneNotifyChanged, n.Name))
	return m.loadPage(true)
}

func decodeNotifyChanged(r sudoRun) (any, bool) {
	res, ok := decodeNotifyAdd(r)
	if !ok {
		return nil, false
	}
	return notifyChanged{res.(control.NotifyChannelInfo)}, true
}

// openNotifyEdit opens the edit form of the channel under the cursor.
func (m *Model) openNotifyEdit() tea.Cmd {
	c, ok := m.selectedChannel()
	if !ok {
		m.info(m.text.Lookup(textChooseOne))
		return nil
	}
	return m.openForm(m.notifyEditForm(c))
}

// notifyAction acts on the keys of the notifications page.
func (m *Model) notifyAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch id {
	case actAdd:
		return m.openForm(m.notifyBasicsForm()), true
	case actEdit:
		if m.needInstance() {
			return nil, true
		}
		return m.openNotifyEdit(), true
	case actRemove:
		return m.askNotifyRemove(), true
	case actTest:
		return m.askNotifyTest(), true
	case actFollowHost:
		return m.askFollowSwitch(), true
	}
	return nil, false
}
