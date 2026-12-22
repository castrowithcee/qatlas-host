package tui

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// areaBackups holds the backups of the host. Its first function is the targets the backups go to: their list, which
// holds no secret and which the administrators of the group qhost read, and the changes of a target, which run as
// root through sudo. The area is shown on every host, since the first target is set up here. It stands between
// Security and Network.
const areaBackups kittui.AreaID = "backups"

// The actions on the marked target beyond the standard actions new and delete.
const (
	actBackupCheck   kittui.ActionID = "bkcheck"
	actBackupShowKey kittui.ActionID = "bkshowkey"
)

// backupKeys are the actions of the targets. Checking a target is its test, so it takes the t the kit suggests for one.
func backupKeys() []kittui.Action {
	return []kittui.Action{act(actBackupCheck, kittui.LevelLetter, textKeyBkCheck, "t"),
		act(actBackupShowKey, kittui.LevelLetter, textKeyBkShowKey, "s"), act(actBackupSnapshots, kittui.LevelLetter, textKeyBkSnapshots, "b")}
}

// backupState is the list of the targets as read last, and the list widget of the language it was built for.
type backupState struct {
	// src reads the list; nil reads nothing, as in tests.
	src  func() (backuptarget.State, error)
	st   backuptarget.State
	gen  int
	read bool
	err  error
	list *kittui.List
	lang i18n.Lang
	// page is the sub-tab shown; reg is the regular backup.
	page backupPage
	reg  regularBackup
	// kept is the file of the kept backup keys, for the column of each target.
	kept keptKeysState
	// compare is the snapshot last compared with this server.
	compare *compareView
	// guide leads through the restore of a whole host.
	guide guideState
}

// backupTargetsMsg carries a read of the list.
type backupTargetsMsg struct {
	gen int
	st  backuptarget.State
	err error
}

// readBackupTargetsSystem reads the list of this host; a missing file is an empty list.
func readBackupTargetsSystem() (backuptarget.State, error) {
	return backuptarget.Read(backuptarget.FilePath)
}

// readBackupTargets reads the list off the event loop.
func (m *Model) readBackupTargets() tea.Cmd {
	b := &m.bk
	if b.src == nil {
		return nil
	}
	b.gen++
	gen, src := b.gen, b.src
	read := func() tea.Msg {
		st, err := src()
		return backupTargetsMsg{gen: gen, st: st, err: err}
	}
	return tea.Batch(read, m.readKeptKeys(), m.readStations())
}

// applyTo takes a read of the list; a failed read keeps the list read before.
func (msg backupTargetsMsg) applyTo(m *Model) {
	b := &m.bk
	if msg.gen != b.gen {
		return
	}
	b.read, b.err = true, msg.err
	if msg.err == nil {
		b.st = msg.st
	}
	m.fillBackupTargets()
	if g := &b.guide; g.read && g.open == guided.StepSnapshot && g.step.snaps == nil {
		m.fillGuideStep()
	}
}

// backupList is the list of the screen, built again when the language changed; nil where the kit refused it.
func (m *Model) backupList() *kittui.List {
	b := &m.bk
	if b.list != nil && b.lang == m.lang {
		return b.list
	}
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{{Title: textColName}, {Title: textColBkKind},
		{Title: textColBkTool}, {Title: textColBkRepo, Flex: true}, {Title: textColBkLogin}, {Title: textColBkKept, Optional: true}}, Keys: listKeys(), Search: kittui.SearchNone,
		Empty: textBkEmpty}, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	b.list, b.lang = l, m.lang
	m.fillBackupTargets()
	return l
}

var backupKindTexts = map[backuptarget.Kind]kittui.TextID{
	backuptarget.KindLocal: textBkKindLocal, backuptarget.KindSFTP: textBkKindSFTP,
	backuptarget.KindS3: textBkKindS3, backuptarget.KindREST: textBkKindREST,
}

// backupLoginText says how the target is reached, without anything secret.
func backupLoginText(t backuptarget.Target) kittui.TextID {
	switch {
	case t.Kind == backuptarget.KindSFTP && t.Auth == backuptarget.AuthKey:
		return textBkLoginKey
	case t.Kind == backuptarget.KindS3:
		return textBkLoginAccessKey
	case t.NeedsAccess():
		return textBkLoginPassword
	}
	return textBkLoginNone
}

// fillBackupTargets sets the rows of the list from what was read last, sorted by name.
func (m *Model) fillBackupTargets() {
	l, t := m.backupList(), m.text
	if l == nil {
		return
	}
	names := slices.Sorted(maps.Keys(m.bk.st.Targets))
	items := make([]kittui.ListItem, len(names))
	for i, name := range names {
		target := m.bk.st.Targets[name]
		items[i] = kittui.ListItem{ID: kittui.ItemID(name), Cells: []string{kittui.Escape(name), t.Lookup(backupKindTexts[target.Kind]),
			string(target.Program()), kittui.Escape(target.Repository()), t.Lookup(backupLoginText(target)), m.keptKeysCell(name)}}
	}
	if err := l.SetItems(items); err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
	}
}

// selectedBackupTarget is the target under the cursor.
func (m *Model) selectedBackupTarget() (string, backuptarget.Target, bool) {
	l := m.backupList()
	if l == nil || !m.bk.read {
		return "", backuptarget.Target{}, false
	}
	id, ok := l.Selected()
	t, found := m.bk.st.Targets[string(id)]
	return string(id), t, ok && found
}

// backupTargetsView draws the area: what the targets are, the state of the read and the list.
func (m *Model) backupTargetsView(width, height int) string {
	b, t := &m.bk, m.text
	head := m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textBkExplain), width)
	switch {
	case b.err != nil:
		head = append(head, m.wrapped(detailMargin, kittui.StyleFail, t.Lookup(textBkUnread, kittui.Escape(b.err.Error())), width)...)
	case !b.read:
		head = append(head, m.line(detailMargin, kittui.StyleHint, t.Lookup(textBkReading), width))
	}
	head = append(head, "")
	head = append(head, m.keptKeysHint(width)...)
	head = head[:min(len(head), max(height-minListRows, 0))]
	l := m.backupList()
	if l == nil {
		return strings.Join(head, "\n")
	}
	l.SetFocused(m.focus() == kittui.ZoneRows)
	return strings.Join(append(head, m.listView(l, width, max(height-len(head), 1), len(head))), "\n")
}

// backupTargetsKey moves through the list; up from its first row and esc lead to the tab line.
func (m *Model) backupTargetsKey(id kittui.ActionID) (tea.Cmd, bool) {
	if l := m.backupList(); l != nil {
		if _, handled := l.Act(id); handled {
			return nil, true
		}
	}
	if id == actUp || id == actBack {
		m.setZone(m.above())
		return nil, true
	}
	return m.tabKey(id)
}

func (m *Model) backupTargetsFooter(common, nav []kittui.Hint) []kittui.Hint {
	own := []kittui.Hint{{Action: actAdd, Label: textKeyBkAdd, Priority: 3}}
	own = append(own, m.keptKeysHints()...)
	if _, _, ok := m.selectedBackupTarget(); ok {
		own = append(own, kittui.Hint{Action: actBackupCheck, Label: textKeyBkCheck, Priority: 3},
			kittui.Hint{Action: actBackupSnapshots, Label: textKeyBkSnapshots, Priority: 2},
			kittui.Hint{Action: actBackupShowKey, Label: textKeyBkShowKey, Priority: 2},
			kittui.Hint{Action: actRemove, Label: textKeyRemove, Priority: 2})
	}
	return append(append(own, common...), nav...)
}

func (m *Model) backupTargetsButtons() []kittui.Hint {
	out := []kittui.Hint{pageButton(actAdd, textKeyBkAdd)}
	if m.keptKeysOpen() {
		out = append(out, pageButton(actBackupKeepKeys, textKeyBkKeepKeys))
	}
	if _, _, ok := m.selectedBackupTarget(); ok {
		out = append(out, pageButton(actBackupCheck, textKeyBkCheck), pageButton(actBackupSnapshots, textKeyBkSnapshots), pageButton(actBackupShowKey, textKeyBkShowKey),
			dangerButton(actRemove, textKeyRemove))
	}
	return out
}

// backupTargetsAction runs a key of the area; handled is false for a key it has no action for.
func (m *Model) backupTargetsAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if id == actAdd {
		return m.openForm(m.backupTargetForm()), true
	}
	if id == actBackupKeepKeys {
		m.askBackupKeepKeys()
		return nil, true
	}
	if id != actBackupCheck && id != actBackupSnapshots && id != actBackupShowKey && id != actRemove {
		return nil, false
	}
	name, target, ok := m.selectedBackupTarget()
	switch {
	case !ok:
		m.warn(m.text.Lookup(textChooseOne))
	case id == actBackupCheck:
		m.askBackupCheck(name, target)
	case id == actBackupSnapshots:
		m.askTargetSnapshots(name)
	case id == actBackupShowKey:
		m.askBackupShowKey(name)
	default:
		m.askBackupRemove(name, target)
	}
	return nil, true
}

// askBackupCheck asks to check a target as root. The output of the check appears while it runs and its last lines
// in the result, since the free space is what the person looks for.
func (m *Model) askBackupCheck(name string, target backuptarget.Target) {
	t := m.text
	m.askHost(hostAsk{id: hostchange.ActionBackupCheckTarget, args: []string{name}, live: true, output: new(bytes.Buffer),
		question: t.Lookup(textAskBkCheck, name, kittui.Escape(target.Repository())), final: t.Lookup(textWhatBkCheck)}, nil)
}

// askBackupRemove asks to remove a target; the question says that the repository at the target stays.
func (m *Model) askBackupRemove(name string, target backuptarget.Target) {
	t := m.text
	m.askHost(hostAsk{id: hostchange.ActionBackupRemoveTarget, args: []string{name}, danger: true,
		question: t.Lookup(textAskBkRemove, name, kittui.Escape(target.Repository())), final: t.Lookup(textWhatBkRemove),
		then: func(bool) tea.Cmd { return m.readBackupTargets() }}, nil)
}

// askBackupShowKey asks to show the key of a target again. Only root decrypts it, so it runs as the public command
// through sudo, which prints the key in its report on standard output and never on standard error.
func (m *Model) askBackupShowKey(name string) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleBkShowKey, question: t.Lookup(textAskBkShowKey, name), consequence: t.Lookup(textWhatBkShowKey),
		args: []string{"backup", "target", "show-key", "--confirm", "--output", "json", "--", name}, done: m.showBackupKey(name)})
}

// showBackupKey shows the key of the report in a message. The output is overwritten at once; the key lives in the
// message only, which closing ends.
func (m *Model) showBackupKey(name string) func(sudoRun) tea.Cmd {
	return func(r sudoRun) tea.Cmd {
		defer clear(r.out)
		t := m.text
		var rep struct {
			Key   string `json:"key"`
			Error string `json:"error"`
		}
		if !r.decode(&rep) || rep.Key == "" {
			why := r.problem
			if rep.Error != "" {
				why = kittui.Escape(rep.Error)
			}
			m.hostNotice(t.Lookup(textBkKeyFailed, name), []kittui.DialogLine{{Text: why, Style: kittui.StyleWarn}})
			return nil
		}
		dialog, err := m.newDialog(kittui.DialogSpec{Title: textTitleBkKeyShown, Question: t.Lookup(textBkKeyShownFor, name), Notice: true,
			Details: []kittui.DialogLine{{Prefix: "  ", Text: kittui.Escape(rep.Key), Style: kittui.StyleText}, {},
				{Text: t.Lookup(textBkKeyShownNote), Style: kittui.StyleHint}},
			Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo,
			Keys: kittui.DialogKeys{Enter: actEnter}})
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return nil
		}
		m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleBkKeyShown), dialog: dialog}
		return nil
	}
}
