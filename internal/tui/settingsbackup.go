package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The Backups page shows the switch of the host for the automatic backups before a run and switches it off or on.
// The switch is the file only root writes, so a change runs like the other settings: directly as root, else as
// the command `stack backup host off` or `on` through sudo. A file that cannot be used is shown as a problem and
// never overwritten.

// HostBackupBackend is the part of the Backend for the backup switch of the host. HostBackup reads the file; it
// reaches no deploy service and needs no root, and a file that cannot be used is the Problem of its answer.
// HostBackupSet writes the file (on false switches the automatic backups off) and refuses a file that cannot be used.
type HostBackupBackend interface {
	HostBackup(ctx context.Context) (HostBackupInfo, error)
	HostBackupSet(ctx context.Context, on bool) (HostBackupInfo, error)
}

// HostBackupInfo is the switch of the host. Off says the automatic backups are switched off for all its stacks;
// Problem says why the file cannot be used, in which case Off is false and nothing may be written.
type HostBackupInfo struct {
	Off     bool
	File    string
	Problem string
}

// hostBackupDone is the answer of a change of the switch.
type hostBackupDone struct{ HostBackupInfo }

func (d hostBackupDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	text := textDoneHostBackupsOn
	if d.Off {
		text = textDoneHostBackupsOff
	}
	done(m.text.Lookup(text))
	m.set.backups = part{}
	return m.loadPage(true)
}

func (m *Model) hostBackupLines(width int) []string {
	s, t := m.set, m.text
	if !s.backups.loaded || s.backups.err != nil {
		return m.partLines(s.backups, width)
	}
	info := s.backupInfo
	state, body, style := t.Lookup(textHostBackupsOn), t.Lookup(textHostBackupsOnBody), kittui.StyleText
	switch {
	case info.Problem != "":
		state, body, style = t.Lookup(textHostBackupsUnusable), t.Lookup(textHostBackupsProblem, kittui.Escape(info.Problem)), kittui.StyleFail
	case info.Off:
		state, body, style = t.Lookup(textHostBackupsOff), t.Lookup(textHostBackupsOffBody), kittui.StyleWarn
	}
	return m.framed(t.Lookup(textPageBackups), state, width, 0, func(width int) []string { return m.wrapped(detailIndent, style, body, width) })
}

// hostBackupHints are the keys of the page: the switch once the file is read and can be used.
func (m *Model) hostBackupHints() []kittui.Hint {
	s := m.set
	if !s.backups.loaded || s.backups.err != nil || s.backupInfo.Problem != "" {
		return nil
	}
	label := textKeyHostBackupsOff
	if s.backupInfo.Off {
		label = textKeyHostBackupsOn
	}
	return []kittui.Hint{{Action: actEdit, Label: label, Priority: 3}}
}

// hostBackupAction switches the backups of the host: e asks to flip the switch.
func (m *Model) hostBackupAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	s := m.set
	if id != actEdit || !s.backups.loaded || s.backups.err != nil || s.backupInfo.Problem != "" {
		return nil, false
	}
	m.askHostBackups(!s.backupInfo.Off)
	return nil, true
}

// pageHandler is the key handler of a page that takes its own keys, nil for the other pages.
func (m *Model) pageHandler() func(kittui.ActionID) (tea.Cmd, bool) {
	switch m.set.page {
	case pageHooks:
		return m.hookAction
	case pageBackups:
		return m.hostBackupAction
	case pageAreas:
		return m.areaAction
	case pageProfiles:
		return m.profileAction
	case pageNotify, pageHostNotify:
		return m.notifyAction
	case pageStorage:
		return m.storageAction
	case pageLimits:
		return m.limitsAction
	}
	return nil
}

// askHostBackups asks to switch the automatic backups of the host off (off true) or on.
func (m *Model) askHostBackups(off bool) {
	t := m.text
	question, consequence, command := textAskHostBackupsOff, textWhatHostBackupsOff, "off"
	if !off {
		question, consequence, command = textAskHostBackupsOn, textWhatHostBackupsOn, "on"
	}
	m.askSetting(settingChange{title: textTitleHostBackups, question: t.Lookup(question), consequence: t.Lookup(consequence),
		danger: off, op: opHostBackups,
		direct: func(b Backend) (any, error) {
			info, err := b.HostBackupSet(m.ctx, !off)
			return hostBackupDone{info}, err
		},
		args: []string{"stack", "backup", "host", command, "--output", "json"}, decode: decodeHostBackups})
}

// decodeHostBackups reads what `stack backup host off` and `on` print.
func decodeHostBackups(r sudoRun) (any, bool) {
	var v struct {
		State string `json:"host_backups"`
		File  string `json:"file"`
	}
	if !r.decode(&v) || v.State != "on" && v.State != "off" {
		return nil, false
	}
	return hostBackupDone{HostBackupInfo{Off: v.State == "off", File: v.File}}, true
}
