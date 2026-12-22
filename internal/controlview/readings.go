package controlview

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of the last backup and the open updates of a host in the Control area.
const (
	textCtlBkOff        kittui.TextID = "control.backup.off"
	textCtlBkNone       kittui.TextID = "control.backup.none"
	textCtlBkOK         kittui.TextID = "control.backup.ok"
	textCtlBkFailed     kittui.TextID = "control.backup.failed"
	textCtlBkIncomplete kittui.TextID = "control.backup.incomplete"
	textCtlBkTooOld     kittui.TextID = "control.backup.tooold"
	textCtlUpUnsup      kittui.TextID = "control.updates.unsupported"
	textCtlUpSecurity   kittui.TextID = "control.updates.security"
	textCtlUpRestart    kittui.TextID = "control.updates.restart"
	textCtlFRestart     kittui.TextID = "control.f.restart"
	textCtlFListUpdated kittui.TextID = "control.f.listupdated"
)

func controlReadingsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCtlBkOff: "off", textCtlBkNone: "none yet", textCtlBkOK: "ok", textCtlBkFailed: "failed",
		textCtlBkIncomplete: "incomplete", textCtlBkTooOld: "too old",
		textCtlUpUnsup: "unsupported", textCtlUpSecurity: "security", textCtlUpRestart: "restart",
		textCtlFRestart: "Restart needed", textCtlFListUpdated: "Package list updated",
	}
}

func controlReadingsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCtlBkOff: "aus", textCtlBkNone: "noch keins", textCtlBkOK: "ok", textCtlBkFailed: "fehlgeschlagen",
		textCtlBkIncomplete: "unvollständig", textCtlBkTooOld: "zu alt",
		textCtlUpUnsup: "nicht unterstützt", textCtlUpSecurity: "Sicherheit", textCtlUpRestart: "Neustart",
		textCtlFRestart: "Neustart nötig", textCtlFListUpdated: "Paketliste aktualisiert",
	}
}

// backupText is the last backup of a host; layout is the form of the time, a date alone in the list.
func (m *View) backupText(b control.StationBackupResult, layout string) string {
	t := m.Text()
	if !b.Enabled {
		return t.Lookup(textCtlBkOff)
	}
	if b.Last == nil {
		return t.Lookup(textCtlBkNone)
	}
	word := map[string]kittui.TextID{control.StationBackupOK: textCtlBkOK, control.StationBackupIncomplete: textCtlBkIncomplete}[b.Last.Result]
	if word == "" {
		word = textCtlBkFailed
	}
	out := b.Last.Finished.In(m.Loc()).Format(layout) + " " + t.Lookup(word)
	if b.Notice == control.BackupNoticeStale {
		out += ", " + t.Lookup(textCtlBkTooOld)
	}
	return out
}

// updatesText is the open updates of a host: the count, the security part and whether a restart is needed.
func (m *View) updatesText(u control.HostUpdatesResult) string {
	t := m.Text()
	if !u.Supported {
		return t.Lookup(textCtlUpUnsup)
	}
	out := fmt.Sprint(u.Open)
	if u.Security > 0 {
		out += fmt.Sprintf(" (%d %s)", u.Security, t.Lookup(textCtlUpSecurity))
	}
	if u.RebootRequired {
		out += ", " + t.Lookup(textCtlUpRestart)
	}
	return out
}

// readingTone warns in a cell of the backup or updates column that names a problem.
func readingTone(text kittui.Translator) func(string) kittui.TextStyle {
	return func(cell string) kittui.TextStyle {
		for _, id := range []kittui.TextID{textCtlBkFailed, textCtlBkIncomplete, textCtlBkTooOld, textCtlUpSecurity, textCtlUpRestart} {
			if strings.Contains(cell, text.Lookup(id)) {
				return kittui.StyleWarn
			}
		}
		return kittui.StyleHint
	}
}

// backupCell and updatesCell are the cells of the list: "not available" when the host does not answer.
func (m *View) backupCell(h control.HostEntry) string {
	if !h.LastBackup.Available {
		return m.Text().Lookup(textCtlNotAvail)
	}
	return m.backupText(h.LastBackup.Value, "2006-01-02")
}

func (m *View) updatesCell(h control.HostEntry) string {
	if !h.OpenUpdates.Available {
		return m.Text().Lookup(textCtlNotAvail)
	}
	return m.updatesText(h.OpenUpdates.Value)
}

// controlBackupUpdateFields are the fields of the view of a host for the last backup and the open updates.
func (m *View) controlBackupUpdateFields(h control.HostEntry) []field {
	t := m.Text()
	hint := func(label kittui.TextID) field {
		return field{t.Lookup(label), t.Lookup(textCtlNotAvail), kittui.StyleHint}
	}
	backup, updates := hint(textColCtlBackup), hint(textColCtlUpdates)
	fields := []field{}
	if h.LastBackup.Available {
		text := m.backupText(h.LastBackup.Value, "2006-01-02 15:04:05")
		backup = field{t.Lookup(textColCtlBackup), text, readingTone(t)(text)}
	}
	fields = append(fields, backup)
	if h.OpenUpdates.Available {
		u := h.OpenUpdates.Value
		text := m.updatesText(u)
		updates = field{t.Lookup(textColCtlUpdates), text, readingTone(t)(text)}
		fields = append(fields, updates)
		if u.Supported {
			restart := t.Lookup(textNo)
			if u.RebootRequired {
				restart = t.Lookup(textYes)
			}
			listed := t.Lookup(textNoValue)
			if u.ListUpdated != nil {
				listed = u.ListUpdated.In(m.Loc()).Format("2006-01-02 15:04:05")
			}
			fields = append(fields, field{t.Lookup(textCtlFRestart), restart, kittui.StyleText}, field{t.Lookup(textCtlFListUpdated), listed, kittui.StyleText})
		}
		return fields
	}
	return append(fields, updates)
}
