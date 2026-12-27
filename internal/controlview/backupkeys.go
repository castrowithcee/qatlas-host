package controlview

import (
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The view of a coupled host in Control shows which backup keys of the host this station keeps, and shows them in
// plain text through `sudo qhost control backup-keys`, as Backups shows the key of a target again.

// ActCtlShowKeys asks to show the backup keys kept of the open host.
const ActCtlShowKeys kittui.ActionID = "ctlshowkeys"

// controlKeysHints is the key of the view that shows the kept keys; any open host that let this station in has it,
// reachable or not.
func (m *View) controlKeysHints() []kittui.Hint {
	if h, ok := m.openHostEntry(); !ok || waiting(h) {
		return nil
	}
	return []kittui.Hint{{Action: ActCtlShowKeys, Label: textKeyCtlShowKeys, Priority: 2}}
}

// controlBackupKeyLines is the panel of the kept keys of host h: what its answer says, never a key.
func (m *View) controlBackupKeyLines(h control.HostEntry, w int) []string {
	t := m.Text()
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
			f.value, f.tone = t.Lookup(textCtlKeysKept, target.KeptAt.In(m.Loc()).Format("2006-01-02 15:04:05")), kittui.StyleText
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
func (m *View) controlKeysAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	h, ok := m.openHostEntry()
	if id != ActCtlShowKeys || !ok || waiting(h) {
		return nil, false
	}
	t := m.Text()
	m.AskCommand(Question{Title: textTitleCtlShowKeys, Text: t.Lookup(textAskCtlShowKeys, kittui.Escape(h.Name)), Consequence: t.Lookup(textWhatCtlShowKeys)},
		Command{Args: []string{"control", "backup-keys", "--output", "json", "--host=" + h.Name}, Done: m.showHostKeys(h.Name)})
	return nil, true
}

// showHostKeys shows the keys of the answer in a message that is the only holder: the output is overwritten at once and
// closing the message ends the keys, as for the key of a target.
func (m *View) showHostKeys(host string) func([]byte, error) tea.Cmd {
	return func(out []byte, err error) tea.Cmd {
		defer clear(out)
		t := m.Text()
		var rows []struct {
			Target      string `json:"target"`
			Key         string `json:"key"`
			KeptAt      string `json:"kept_at"`
			Coupled     bool   `json:"coupled"`
			Fingerprint string `json:"host_key_fingerprint"`
		}
		if !decode(out, &rows) {
			m.Notice(t.Lookup(textCtlKeysFailed), []kittui.DialogLine{{Text: m.Problem(out, err), Style: kittui.StyleWarn}})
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
				kittui.DialogLine{Prefix: "  ", Text: t.Lookup(textCtlKeysShownLine, keptTime(row.KeptAt, m.Loc()), kittui.Escape(row.Fingerprint)), Style: kittui.StyleHint})
		}
		if len(rows) == 0 {
			lines = append(lines, kittui.DialogLine{Text: t.Lookup(textCtlKeysShownNone), Style: kittui.StyleHint})
		}
		lines = append(lines, kittui.DialogLine{}, kittui.DialogLine{Text: t.Lookup(textCtlKeysShownNote), Style: kittui.StyleHint})
		m.Show(textTitleCtlKeysShown, t.Lookup(textCtlKeysShownFor, kittui.Escape(host)), lines)
		return nil
	}
}

func keptTime(s string, loc *time.Location) string {
	if at, err := time.Parse(time.RFC3339, s); err == nil {
		return at.In(loc).Format("2006-01-02 15:04:05")
	}
	return kittui.Escape(s)
}
