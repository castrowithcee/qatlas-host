package tui

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The changes of the stack detail: a stack's secrets and the restore of one of its backups. Each opens a form
// or a choice, then a confirmation, and only the confirmation reaches the service.

const formSecret formKind = formNotifyDetail + 1

// maxSecretKey is the longest name of a secret the service accepts.
const maxSecretKey = 128

var secretKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

func validSecretKey(key string) bool { return len(key) <= maxSecretKey && secretKeyRe.MatchString(key) }

type pickKind int

const (
	pickSecret pickKind = iota
	pickBackup
	pickHook
	pickGrant
	pickPromote
	pickNetJoin
	pickNetAdopt
	pickNetLeave
)

// picker is the list a person chooses one secret or one backup from.
type picker struct {
	kind  pickKind
	stack string
	title kittui.TextID
	list  *kittui.List
	// backups holds what a backup row stands for, by its ID.
	backups map[kittui.ItemID]control.BackupInfo
}

// detailStack is the stack the detail shows.
func (m *Model) detailStack() (string, bool) {
	r, ok := m.rows[m.chosen]
	return r.name, ok
}

// detailBusy reports whether another change is under way; the interface then takes none.
func (m *Model) detailBusy() bool {
	if m.busy() || m.settingsBusy() {
		m.info(m.text.Lookup(textActionBusy))
		return true
	}
	return false
}

// detailAction acts on a key of the detail that changes something; handled is false for any other key.
func (m *Model) detailAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if m.pick != nil {
		return nil, false
	}
	if cmd, handled := m.detailTabKey(id); handled {
		return cmd, true
	}
	switch id {
	case actAdd:
		return m.openSecretForm(), true
	case actRemove:
		return m.openSecretPick(), true
	case actRestore:
		return m.openBackupPick(), true
	case actHookAdd:
		return m.askHookAdd(), true
	case actHookRemove:
		return m.openHookPick(), true
	case actNetJoin, actNetLeave, actNetAdopt:
		return m.networkAction(id)
	case actGrantAdd, actGrantRemove:
		return m.grantAction(id), true
	case actRollback, actPromote:
		return m.versionAction(id), true
	case actMajor:
		return m.beginMajor(), true
	case actCancelRun:
		return m.cancelRunKey()
	case actStackRemove:
		return m.removeStackKey()
	}
	if open := m.detailOpener(id); open != nil {
		return open(), true
	}
	return nil, false
}

// detailOpener is what a key of the detail opens: a form, the files of the stack or the check of a move; nil for any other key.
func (m *Model) detailOpener(id kittui.ActionID) func() tea.Cmd {
	switch id {
	case actDataDirs:
		return m.openDataDirForm
	case actOpenPort:
		return m.openStackPortForm
	case actStackExport:
		return m.openStackExport
	case actRemoveSettings:
		return m.openRemoveSettings
	case actFiles:
		return m.openDetailFiles
	case actMoveCheck:
		return m.openMoveCheck
	case actStatsPeriod:
		return m.openNextStatsPeriod
	case actEnter, actNotesCollapse, actNotesExpand:
		return m.noteOpener(id)
	}
	return nil
}

func (m *Model) openSecretForm() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	f := m.newSettingsForm(formSecret, textTitleSecret, []kittui.FormField{
		textField("key", textFieldSecretKey, textHintSecretKey, ""),
		maskedField("value", textFieldSecretValue, textHintSecretValue),
	})
	if f != nil {
		f.stack = stack
	}
	return m.openForm(f)
}

func (m *Model) submitSecret(f *settingsForm, key, value string) tea.Cmd {
	var ps []kittui.FormProblem
	if !validSecretKey(key) {
		ps = append(ps, m.bad("key", textProblemSecretKey))
	}
	if !validCredentialValue(value) {
		ps = append(ps, m.bad("value", textProblemSecret))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	stack := f.stack
	// The value goes on standard input of the command; the question shows the command without it.
	ctx := m.engineCtx(m.stackEngineOf(stack))
	m.askSetting(settingChange{title: textTitleSecret, question: m.text.Lookup(textAskSecretSet, key, stack),
		consequence: m.text.Lookup(textWhatSecretSet), op: opSecretSet, name: key,
		direct: func(b Backend) (any, error) { return b.SecretSet(ctx, stack, key, value) },
		args:   m.engineArgs(m.stackEngineOf(stack), []string{"stack", "secret", "set", "--output", "json", "--", stack, key}),
		input:  secretInput(value),
		decode: decodeSudo[control.SecretResult](func(r control.SecretResult) bool { return r.Stack != "" })})
	return nil
}

func (m *Model) newPicker(kind pickKind, stack string, title kittui.TextID, columns []kittui.Column, empty kittui.TextID,
	items []kittui.ListItem) *picker {
	list, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: columns, Keys: listKeys(), Search: kittui.SearchByKey, Empty: empty},
		m.pageKeys(), m.text)
	if err == nil {
		err = list.SetItems(items)
	}
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	list.SetFocused(true)
	return &picker{kind: kind, stack: stack, title: title, list: list}
}

func (m *Model) openSecretPick() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	d := &m.detail
	if !d.sec.loaded || len(d.secrets.Keys) == 0 {
		m.info(m.text.Lookup(textSecretsNoneToDelete))
		return nil
	}
	items := make([]kittui.ListItem, len(d.secrets.Keys))
	for i, k := range d.secrets.Keys {
		items[i] = kittui.ListItem{ID: kittui.ItemID(k), Cells: []string{k}}
	}
	m.pick = m.newPicker(pickSecret, stack, textTitleSecretDelete, []kittui.Column{{Title: textColName}}, textSecretsNone, items)
	return nil
}

// restorable are the backups a restore is offered for: all but the newest, which the command line never
// chooses for the operator either, and none without valid metadata.
func restorable(list []control.BackupInfo) []control.BackupInfo {
	var out []control.BackupInfo
	for i, b := range list {
		if i > 0 && !b.Incomplete {
			out = append(out, b)
		}
	}
	return out
}

func (m *Model) openBackupPick() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	d := &m.detail
	choices := restorable(d.backups.Backups)
	if !d.bk.loaded || len(choices) == 0 {
		m.info(m.text.Lookup(textBackupsNoneToRestore))
		return nil
	}
	items := make([]kittui.ListItem, len(choices))
	byID := map[kittui.ItemID]control.BackupInfo{}
	for i, b := range choices {
		id := kittui.ItemID(b.ID)
		byID[id] = b
		items[i] = kittui.ListItem{ID: id, Cells: []string{b.ID, b.Created.In(m.loc).Format(lastRunLayout), humanSize(b.Size)}}
	}
	p := m.newPicker(pickBackup, stack, textTitleRestore, []kittui.Column{{Title: textColBackup}, {Title: textColCreated, Flex: true},
		{Title: textColSize}}, textBackupsNone, items)
	if p != nil {
		p.backups = byID
	}
	m.pick = p
	return nil
}

// picked takes the row a person chose and asks for the confirmation of the change it stands for.
func (m *Model) picked(id kittui.ItemID) tea.Cmd {
	p := m.pick
	if p == nil || id == "" {
		return nil
	}
	m.pick = nil
	stack, key := p.stack, string(id)
	ctx := m.engineCtx(m.stackEngineOf(stack))
	switch p.kind {
	case pickSecret:
		m.askSetting(settingChange{title: textTitleSecretDelete, question: m.text.Lookup(textAskSecretDelete, key, stack),
			consequence: m.text.Lookup(textWhatSecretDelete), danger: true, op: opSecretDelete, name: key,
			direct: func(b Backend) (any, error) { return b.SecretDelete(ctx, stack, key) },
			args:   m.engineArgs(m.stackEngineOf(stack), []string{"stack", "secret", "delete", "--yes", "--output", "json", "--", stack, key}),
			decode: decodeSudo[control.SecretResult](func(r control.SecretResult) bool { return r.Stack != "" })})
	case pickHook:
		m.askHookRemove(stack, key)
	case pickGrant:
		m.askGrantRemove(stack, key)
	case pickPromote:
		return m.previewPromote(stack, key)
	case pickNetJoin:
		m.pickedNetworkJoin(stack, key)
	case pickNetAdopt:
		m.askNetworkAdopt(stack, key)
	case pickNetLeave:
		m.askNetworkLeaveOf(stack, strings.TrimPrefix(key, leaveAll))
	case pickBackup:
		b := p.backups[id]
		details := []string{b.Created.In(m.loc).Format(lastRunLayout), humanSize(b.Size)}
		m.askSetting(settingChange{title: textTitleRestore, question: m.text.Lookup(textAskRestore, key, stack),
			consequence: m.stackObserve(m.text.Lookup(textWhatRestore), control.ObserveActionBackupRestore, stack), details: details, danger: true, op: opRestore, name: key,
			direct: func(b Backend) (any, error) { return b.BackupRestore(ctx, stack, key) },
			args:   m.engineArgs(m.stackEngineOf(stack), []string{"stack", "backup", "restore", "--yes", "--output", "json", "--", stack, key}),
			decode: decodeRestore})
	}
	return nil
}

// pickView draws the choice under its heading.
func (m *Model) pickView(width, height int) string {
	p := m.pick
	head := m.heading(p.title, width) + "\n\n"
	view := m.listView(p.list, width, max(height-2, 1), 2)
	return head + view
}

// formView draws the open form of the Settings area or of the detail.
func (m *Model) formView(width, height int) string {
	f := m.set.form
	if f.editor != nil {
		return m.editorView(f.editor, width, height)
	}
	var head []string
	if !f.tabPage() {
		title := m.text.Lookup(f.title)
		if f.titleArg != "" {
			title = m.text.Lookup(f.title, f.titleArg)
		}
		head = []string{m.line(detailMargin, kittui.StyleActive, title, width), ""}
	}
	if f.kind == formKey || f.onDetailTab() {
		f.form.SetFocused(m.focus() == kittui.ZoneForm)
	}
	if f.kind == formKey {
		head = append(head, append(m.keyLines(width), "")...)
	}
	if f.kind == formSchedule {
		f.form.SetFocused(m.focus() == kittui.ZoneForm)
		head = append(head, append(m.scheduleLines(width), "")...)
	}
	if f.kind == formHookListen {
		f.form.SetFocused(m.focus() == kittui.ZoneForm)
		head = append(head, append(m.hookLines(width), "")...)
	}
	head = append(head, m.formLeadLines(f, width)...)
	if f.kind == formUpdate {
		head = append(head, m.formUpdateLines(f, width)...)
	}
	if f.kind == formBackup || f.kind == formCompose {
		head = append(head, m.formSettingsLines(f, width)...)
	}
	if f.kind == formCheck {
		head = append(head, m.formCheckLines(f, width)...)
	}
	head = append(head, m.workLines(width)...)
	room := max(height-len(head), 1)
	view, targets := f.form.View(m.styles, width, room)
	m.formPart(f.form, targets, width, room, len(head))
	if len(head) == 0 {
		return view
	}
	return strings.Join(head, "\n") + "\n" + view
}

// detailHints are the keys of the detail that change something.
func (m *Model) detailHints() []kittui.Hint {
	var hints []kittui.Hint
	if stack, ok := m.detailStack(); ok {
		if _, found := m.dataDirFinding(stack); found {
			hints = append(hints, kittui.Hint{Action: actDataDirs, Label: textKeyDataDirs, Priority: 2})
		}
	}
	if r, ok := m.rows[m.chosen]; ok {
		if len(r.blocked) > 0 {
			hints = append(hints, kittui.Hint{Action: actOpenPort, Label: textKeyOpenPort, Priority: 2})
		}
		if r.avail == availUpdate {
			hints = append(hints, kittui.Hint{Action: actUpdate, Label: textKeyUpdate, Priority: 2})
		}
		hints = append(hints, kittui.Hint{Action: actCheck, Label: textKeyCheck, Priority: 3})
	}
	if stack, ok := m.detailStack(); ok {
		if _, found := m.lastUpdateRun(stack, m.stackEngineOf(stack)); found {
			hints = append(hints, kittui.Hint{Action: actRollback, Label: textKeyRollback, Priority: 3})
		}
	}
	if stack, ok := m.detailStack(); ok {
		if _, found := m.majorTarget(m.stackEngineOf(stack), stack); found {
			hints = append(hints, kittui.Hint{Action: actMajor, Label: textKeyMajor, Priority: 2})
		}
	}
	hints = append(hints, m.cancelHints()...)
	hints = append(hints, m.statsHints()...)
	hints = append(hints, kittui.Hint{Action: actEdit, Label: textKeyUpdateRules, Priority: 3},
		kittui.Hint{Action: actBackup, Label: textKeyBackupForm, Priority: 3},
		kittui.Hint{Action: actCompose, Label: textKeyComposeForm, Priority: 3},
		kittui.Hint{Action: actCheckForm, Label: textKeyCheckForm, Priority: 4},
		kittui.Hint{Action: actRemoveSettings, Label: textKeyRemoveSettings, Priority: 4})
	hints = append(hints, containerLogsHint(), kittui.Hint{Action: actFiles, Label: textKeyFiles, Priority: 4},
		kittui.Hint{Action: actAdd, Label: textKeySecretSet, Priority: 3},
		kittui.Hint{Action: actRemove, Label: textKeySecretDelete, Priority: 3},
		kittui.Hint{Action: actRestore, Label: textKeyRestore, Priority: 3})
	// The webhook keys show only where they can act, so the action bar keeps room on a stack without a receiver.
	if d := &m.detail; d.hk.loaded && d.hooks.SetUp {
		hints = append(hints, kittui.Hint{Action: actHookAdd, Label: textKeyHookAdd, Priority: 4})
		if len(d.hooks.Hooks) > 0 {
			hints = append(hints, kittui.Hint{Action: actHookRemove, Label: textKeyHookRemove, Priority: 4})
		}
	}
	if d := &m.detail; d.gr.loaded {
		hints = append(hints, kittui.Hint{Action: actGrantAdd, Label: textKeyGrantAdd, Priority: 4})
		if len(d.grants.Grants) > 0 {
			hints = append(hints, kittui.Hint{Action: actGrantRemove, Label: textKeyGrantRemove, Priority: 4})
		}
	}
	hints = append(hints, kittui.Hint{Action: actMoveCheck, Label: textKeyMoveCheck, Priority: 4},
		kittui.Hint{Action: actStackExport, Label: textKeyStackExport, Priority: 4})
	return append(hints, m.networkHints()...)
}
