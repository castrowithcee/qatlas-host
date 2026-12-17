package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The view of a coupled host in Control shows which backup keys of the host this station keeps, and shows them in
// plain text through `sudo qhost control backup-keys`, as Backups shows the key of a target again.

// actCtlShowKeys asks to show the backup keys kept of the open host.
const actCtlShowKeys kittui.ActionID = "ctlshowkeys"

func controlKeysKeys() []kittui.Action {
	return []kittui.Action{act(actCtlShowKeys, kittui.LevelLetter, textKeyCtlShowKeys, "s")}
}

// controlKeysHints is the key of the view that shows the kept keys; any open host has it, reachable or not.
func (m *Model) controlKeysHints() []kittui.Hint {
	if _, ok := m.openHostEntry(); !ok {
		return nil
	}
	return []kittui.Hint{{Action: actCtlShowKeys, Label: textKeyCtlShowKeys, Priority: 2}}
}

// controlBackupKeyLines is the panel of the kept keys of host h: what its answer says, never a key.
func (m *Model) controlBackupKeyLines(h control.HostEntry, w int) []string {
	t := m.text
	k := h.BackupKeys
	switch {
	case h.State != control.HostReachable:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlKeysNoAnswer), w)
	case !k.Available:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlKeysOld), w)
	case !k.Value.Kept:
		out := m.panelFields([]field{{t.Lookup(textCtlPanelBackupKeys), t.Lookup(textCtlKeysOff), kittui.StyleHint}}, w)
		return append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlKeysOffNote), w)...)
	case len(k.Value.Targets) == 0:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlKeysNoTargets), w)
	}
	open := false
	fields := make([]field, len(k.Value.Targets))
	for i, target := range k.Value.Targets {
		f := field{kittui.Escape(target.Target), t.Lookup(textCtlKeysOpen), kittui.StyleWarn}
		if target.KeptAt != nil {
			f.value, f.tone = t.Lookup(textCtlKeysKept, target.KeptAt.In(m.loc).Format("2006-01-02 15:04:05")), kittui.StyleText
		} else {
			open = true
		}
		fields[i] = f
	}
	out := m.panelFields(fields, w)
	if open {
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlKeysOpenNote), w)...)
	}
	return out
}

// controlKeysAction runs the key of the view that shows the kept keys; handled is false for another key.
func (m *Model) controlKeysAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	h, ok := m.openHostEntry()
	if id != actCtlShowKeys || !ok {
		return nil, false
	}
	t := m.text
	m.askSudo(sudoAsk{title: textTitleCtlShowKeys, question: t.Lookup(textAskCtlShowKeys, kittui.Escape(h.Name)), consequence: t.Lookup(textWhatCtlShowKeys),
		args: []string{"control", "backup-keys", "--output", "json", "--host=" + h.Name}, done: m.showHostKeys(h.Name)})
	return nil, true
}

// showHostKeys shows the keys of the answer in a message that is the only holder: the output is overwritten at once and
// closing the message ends the keys, as for the key of a target.
func (m *Model) showHostKeys(host string) func(sudoRun) tea.Cmd {
	return func(r sudoRun) tea.Cmd {
		defer clear(r.out)
		t := m.text
		var rows []struct {
			Target      string `json:"target"`
			Key         string `json:"key"`
			KeptAt      string `json:"kept_at"`
			Coupled     bool   `json:"coupled"`
			Fingerprint string `json:"host_key_fingerprint"`
		}
		if !r.decode(&rows) {
			m.hostNotice(t.Lookup(textCtlKeysFailed), []kittui.DialogLine{{Text: r.problem, Style: kittui.StyleWarn}})
			return nil
		}
		var lines []kittui.DialogLine
		for _, row := range rows {
			if len(lines) > 0 {
				lines = append(lines, kittui.DialogLine{})
			}
			key := kittui.Escape(row.Key)
			if row.Key == "" {
				key = t.Lookup(textCtlKeysUnreadable)
			}
			lines = append(lines, kittui.DialogLine{Text: kittui.Escape(row.Target), Style: kittui.StyleText},
				kittui.DialogLine{Prefix: "  ", Text: key, Style: kittui.StyleText},
				kittui.DialogLine{Prefix: "  ", Text: t.Lookup(textCtlKeysShownLine, keptTime(row.KeptAt, m.loc), kittui.Escape(row.Fingerprint)), Style: kittui.StyleHint})
		}
		if len(rows) == 0 {
			lines = append(lines, kittui.DialogLine{Text: t.Lookup(textCtlKeysShownNone), Style: kittui.StyleHint})
		}
		lines = append(lines, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textCtlKeysShownNote), Style: kittui.StyleHint})
		dialog, err := newDialog(kittui.DialogSpec{Title: textTitleCtlKeysShown, Question: t.Lookup(textCtlKeysShownFor, kittui.Escape(host)), Notice: true,
			Details: lines, Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo,
			Keys: kittui.DialogKeys{Enter: actEnter}}, m.pageKeys(), t)
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return nil
		}
		m.modal = &modal{kind: modalAsk, screen: titleScreen(textTitleCtlKeysShown), dialog: dialog, full: true}
		return nil
	}
}

func keptTime(s string, loc *time.Location) string {
	if at, err := time.Parse(time.RFC3339, s); err == nil {
		return at.In(loc).Format("2006-01-02 15:04:05")
	}
	return kittui.Escape(s)
}
