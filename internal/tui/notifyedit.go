package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The digest settings of a channel as the forms offer them: the defaults of a new channel and the longest wait.
// They mirror the service, which checks them again.
const (
	defaultDigestWait = 60
	maxDigestWait     = 600
)

var defaultImmediateEvents = []string{control.NotifyEventRollbackFailed, control.NotifyEventRecoveryFailed}

const (
	textColWait           kittui.TextID = "col.wait"
	textFieldDigestWait   kittui.TextID = "field.digestwait"
	textHintDigestWait    kittui.TextID = "hint.digestwait"
	textHintDigestWebhook kittui.TextID = "hint.digestwebhook"
	textFieldImmediate    kittui.TextID = "field.immediate"
	textHintImmediateAdd  kittui.TextID = "hint.immediateadd"
	textHintImmediateEdit kittui.TextID = "hint.immediateedit"
	textHintEventsEdit    kittui.TextID = "hint.eventsedit"
	textProblemWait       kittui.TextID = "problem.wait"
	textTitleNotifyEdit   kittui.TextID = "title.notifyedit"
	textAskNotifyEdit     kittui.TextID = "ask.notifyedit"
	textWhatNotifyEdit    kittui.TextID = "what.notifyedit"
	textDoneNotifyChanged kittui.TextID = "done.notifychanged"
	textSecondsFormat     kittui.TextID = "fmt.seconds"
)

func notifyEditEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColWait:           "wait",
		textFieldDigestWait:   "Wait (seconds)",
		textHintDigestWait:    "seconds without a new event before the channel sends what it collected, 0 to 600, 0 sends at once",
		textHintDigestWebhook: "a webhook sends every event at once",
		textFieldImmediate:    "Immediate events",
		textHintImmediateAdd:  "events that never wait. space ticks; none ticked means rollback-failed and recovery-failed",
		textHintImmediateEdit: "events that never wait. space ticks; none ticked leaves the stored list as it is",
		textHintEventsEdit:    "space ticks; none ticked leaves the stored list as it is",
		textProblemWait:       "The wait is a whole number of seconds from 0 to 600.",
		textTitleNotifyEdit:   "Change the notification channel %s",
		textAskNotifyEdit:     "Change the settings of the channel %s?",
		textWhatNotifyEdit:    "The service checks the channel again and keeps its secret parts as they are.",
		textDoneNotifyChanged: "The channel %s is changed.",
		textSecondsFormat:     "%d s",
	}
}

func notifyEditGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColWait:           "Wartezeit",
		textFieldDigestWait:   "Wartezeit (Sekunden)",
		textHintDigestWait:    "Sekunden ohne neues Ereignis, bevor der Kanal das Gesammelte sendet, 0 bis 600, 0 sendet sofort",
		textHintDigestWebhook: "ein Webhook sendet jedes Ereignis sofort",
		textFieldImmediate:    "Sofortige Ereignisse",
		textHintImmediateAdd:  "Ereignisse, die nie warten. Leertaste hakt an; nichts angehakt heißt rollback-failed und recovery-failed",
		textHintImmediateEdit: "Ereignisse, die nie warten. Leertaste hakt an; nichts angehakt lässt die gespeicherte Liste, wie sie ist",
		textHintEventsEdit:    "Leertaste hakt an; nichts angehakt lässt die gespeicherte Liste, wie sie ist",
		textProblemWait:       "Die Wartezeit ist eine ganze Zahl von Sekunden von 0 bis 600.",
		textTitleNotifyEdit:   "Benachrichtigungskanal %s ändern",
		textAskNotifyEdit:     "Die Einstellungen des Kanals %s ändern?",
		textWhatNotifyEdit:    "Der Dienst prüft den Kanal erneut und lässt seine geheimen Teile, wie sie sind.",
		textDoneNotifyChanged: "Der Kanal %s ist geändert.",
		textSecondsFormat:     "%d s",
	}
}

// eventChoices are all events a channel can receive, in the order of the notifier.
func eventChoices() []kittui.Choice {
	var out []kittui.Choice
	for _, e := range notifyEvents {
		out = append(out, choice(e.id, e.text))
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

// digestFields are the wait and, for a type that collects events, the immediate events. A webhook always waits 0, so
// its wait is shown fixed and it has no immediate events.
func digestFields(typ string, wait int, immediate []string, hint kittui.TextID) []kittui.FormField {
	if typ == control.NotifyWebhook {
		return []kittui.FormField{{ID: "digest_wait", Kind: kittui.FieldReadOnly, Label: textFieldDigestWait, Hint: textHintDigestWebhook,
			Value: kittui.FormValue{Text: "0"}}}
	}
	return []kittui.FormField{textField("digest_wait", textFieldDigestWait, textHintDigestWait, strconv.Itoa(wait)),
		{ID: "immediate", Kind: kittui.FieldMultiple, Label: textFieldImmediate, Hint: hint, Choices: eventChoices(),
			Value: kittui.FormValue{Selected: choiceIDs(immediate)}}}
}

// addDigestFields are the digest fields of a new channel with the defaults of its type; the default immediate events
// are the ones among the received events.
func addDigestFields(basics control.NotifyAddArgs) []kittui.FormField {
	var immediate []string
	for _, e := range defaultImmediateEvents {
		if len(basics.Events) == 0 || slices.Contains(basics.Events, e) {
			immediate = append(immediate, e)
		}
	}
	return digestFields(basics.Type, defaultDigestWait, immediate, textHintImmediateAdd)
}

// digestValues reads the digest fields of a form: wait is nil when the field is empty or fixed, immediate is empty
// when nothing is ticked. ok is false for a wait that is no whole number from 0 to 600.
func digestValues(v map[kittui.FieldID]kittui.FormValue, typ string) (wait *int, immediate []string, ok bool) {
	if typ == control.NotifyWebhook {
		return nil, nil, true
	}
	immediate = idStrings(v["immediate"].Selected)
	text := strings.TrimSpace(v["digest_wait"].Text)
	if text == "" {
		return nil, immediate, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n > maxDigestWait {
		return nil, immediate, false
	}
	return &n, immediate, true
}

// addDigestInto puts the digest settings of the detail form into args and returns the problem of a bad wait.
func (m *Model) addDigestInto(args *control.NotifyAddArgs, v map[kittui.FieldID]kittui.FormValue) []kittui.FormProblem {
	wait, immediate, ok := digestValues(v, args.Type)
	args.DigestWait, args.ImmediateEvents = wait, immediate
	if !ok {
		return []kittui.FormProblem{m.bad("digest_wait", textProblemWait)}
	}
	return nil
}

// notifyEditForm changes a stored channel: its events, digest settings and the settings of its type that are no secret.
func (m *Model) notifyEditForm(c control.NotifyChannelInfo) *settingsForm {
	events := c.Events
	if len(events) == 0 {
		events = allNotifyEvents()
	}
	fields := []kittui.FormField{{ID: "events", Kind: kittui.FieldMultiple, Label: textFieldEvents, Hint: textHintEventsEdit,
		Choices: eventChoices(), Value: kittui.FormValue{Selected: choiceIDs(events)}}}
	fields = append(fields, digestFields(c.Type, c.DigestWait, c.ImmediateEvents, textHintImmediateEdit)...)
	switch c.Type {
	case control.NotifyTelegram:
		fields = append(fields, textField("chat_id", textFieldChatID, textHintChatID, c.ChatID),
			textField("base_url", textFieldBaseURL, textHintBaseURL, c.BaseURL))
	case control.NotifySMTP:
		fields = append(fields, smtpEditFields(c)...)
	}
	f := m.newSettingsForm(formNotifyEdit, textTitleNotifyEdit, fields)
	if f != nil {
		f.edit, f.titleArg = &c, c.Name
	}
	return f
}

func allNotifyEvents() []string {
	var out []string
	for _, e := range notifyEvents {
		out = append(out, e.id)
	}
	return out
}

func smtpEditFields(c control.NotifyChannelInfo) []kittui.FormField {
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
	return append(fields, textField("from", textFieldFrom, textHintFrom, c.From), textField("to", textFieldTo, textHintTo, strings.Join(c.To, ",")))
}

// notifySetArgs reads the edit form into the arguments of notify.set; what is empty stays unchanged. Events are sent
// only when ticked differently from what the channel receives now.
func (m *Model) notifySetArgs(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) (control.NotifySetArgs, []kittui.FormProblem) {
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
	var ok bool
	a.DigestWait, a.ImmediateEvents, ok = digestValues(v, c.Type)
	if !ok {
		ps = append(ps, m.bad("digest_wait", textProblemWait))
	}
	stored := c.Events
	if len(stored) == 0 {
		stored = allNotifyEvents()
	}
	if ticked := idStrings(v["events"].Selected); len(ticked) > 0 && !slices.Equal(ticked, stored) {
		a.Events = ticked
	}
	return a, ps
}

func (m *Model) submitNotifyEdit(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	args, ps := m.notifySetArgs(f, v)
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
		args:   m.settingsArgs(notifySetCommand(args)),
		decode: decodeNotifyChanged})
	return nil
}

// notifySetCommand is `notify set` for the settings of the arguments; there is no secret part in it.
func notifySetCommand(a control.NotifySetArgs) []string {
	argv := []string{"notify", "set"}
	list := func(flag string, v []string) {
		if len(v) > 0 {
			argv = append(argv, flag, strings.Join(v, ","))
		}
	}
	list("--events", a.Events)
	list("--immediate-events", a.ImmediateEvents)
	list("--to", a.To)
	if a.DigestWait != nil {
		argv = append(argv, "--digest-wait", strconv.Itoa(*a.DigestWait))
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
		m.warn(m.text.Lookup(textChooseOne))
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
