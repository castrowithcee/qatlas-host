package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// The Overview names the system services in the failed state and the processes the kernel ended for lack of
// memory, whatever else is set up. A service stays named while it is failed. A kill stays named for oomWindow:
// nothing says when an admin has dealt with it, and a day is long enough to see it after a night, short enough that
// it does not hang around once the cause is gone.
const (
	oomWindow = 24 * time.Hour
	// overviewAlertUnits is how many failed services the line names; a kill line names the latest one.
	overviewAlertUnits = 2
	failedKey          = "hint:services"
	oomKey             = "hint:oom"
	backupKey          = "hint:backup"
)

// HostAlerts reads the processes the kernel ended for lack of memory from the host service, which keeps the last
// day of them and does not ask the root helper for this read.
type HostAlerts interface {
	Alerts(ctx context.Context) (control.HostAlertsResult, error)
}

// Alerts implements HostAlerts.
func (h *HostChannel) Alerts(ctx context.Context) (res control.HostAlertsResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostAlertsCommand, nil, &res)
	return res, err
}

// alertsRead is one read. A part that could not be read is left out, so the Overview keeps what it knew of it.
type alertsRead struct {
	failed              []hostservices.Service
	oom                 []roothelper.OOMEvent
	failedRead, oomRead bool
	// resources are the situations of the watch for scarce resources; resRead is false where they were not read.
	resources []resourcealert.Alert
	resRead   bool
	// backup is the notice of the regular backup, empty when all is well; it is known where the kills are.
	backup string
	// profile is how the host differs from its assigned profiles; profileRead is false where it was not read.
	profile     control.ProfileCompareResult
	profileRead bool
}

// alertState is what the interface knows of both; reading is true while a read is under way.
type alertState struct {
	alertsRead
	reading bool
	// src reads them; nil reads nothing, as in tests.
	src func(context.Context) alertsRead
	// compare compares the profiles with the host for the Profiles page; nil shows no comparison.
	compare ProfileCompare
	// compareRoot, set where the interface runs as root, compares directly in its place and reads every building block.
	compareRoot ProfileCompare
}

type alertsMsg struct{ alertsRead }

// readAlertsFrom is the source of the Overview: the failed services without root, the kills from the host service.
func readAlertsFrom(alerts HostAlerts) func(context.Context) alertsRead {
	return func(ctx context.Context) alertsRead {
		var a alertsRead
		if failed, err := (hostservices.Reader{}).Failed(ctx); err == nil {
			a.failed, a.failedRead = failed, true
		}
		if alerts != nil {
			if res, err := alerts.Alerts(ctx); err == nil {
				a.oom, a.oomRead, a.backup = res.OOM, true, res.BackupNotice
			}
		}
		if r, ok := alerts.(ResourceAlerts); ok {
			if res, err := r.ResourceAlerts(ctx); err == nil {
				a.resources, a.resRead = res.Active, true
			}
		}
		if p, ok := alerts.(ProfileCompare); ok {
			if res, err := p.ProfileCompare(ctx, false); err == nil {
				a.profile, a.profileRead = res, true
			}
		}
		return a
	}
}

// readAlerts reads both off the event loop; it stays idle where no source is set or a read is under way.
func (m *Model) readAlerts() tea.Cmd {
	src, ctx := m.alerts.src, m.ctx
	if src == nil || m.alerts.reading {
		return nil
	}
	m.alerts.reading = true
	return func() tea.Msg { return alertsMsg{src(ctx)} }
}

func (msg alertsMsg) applyTo(m *Model) {
	m.alerts.reading = false
	if msg.failedRead {
		m.alerts.failed, m.alerts.failedRead = msg.failed, true
	}
	if msg.oomRead {
		m.alerts.oom, m.alerts.oomRead, m.alerts.backup = msg.oom, true, msg.backup
	}
	if msg.resRead {
		m.alerts.resources, m.alerts.resRead = msg.resources, true
	}
	if msg.profileRead {
		m.alerts.profile, m.alerts.profileRead = msg.profile, true
	}
}

// alertHints are the lines of the failed services and of the kills of the last oomWindow.
func (m *Model) alertHints() []ovLine {
	t := m.text
	var out []ovLine
	if n := len(m.alerts.failed); n > 0 {
		shown := m.alerts.failed[:min(n, overviewAlertUnits)]
		names := make([]string, len(shown))
		for i, s := range shown {
			names[i] = s.Unit
			if !s.Since.IsZero() {
				names[i] = t.Lookup(textOvAlertSince, s.Unit, m.alertTime(s.Since))
			}
		}
		word := strings.Join(names, ", ")
		if more := n - len(shown); more > 0 {
			word = t.Lookup(textOvRebootMore, word, more)
		}
		out = append(out, ovLine{key: failedKey, label: t.Lookup(textOvFailedLabel), word: kittui.Escape(word),
			tone: kittui.StyleFail, area: areaSystem})
	}
	recent := slices.DeleteFunc(slices.Clone(m.alerts.oom), func(e roothelper.OOMEvent) bool { return m.now().Sub(e.Time) > oomWindow })
	if len(recent) > 0 {
		last := recent[len(recent)-1]
		what := last.Program
		if last.Service != "" {
			what += " (" + last.Service + ")"
		}
		word := t.Lookup(textOvOOMWord, what, m.alertTime(last.Time))
		if more := len(recent) - 1; more > 0 {
			word = t.Lookup(textOvRebootMore, word, more)
		}
		out = append(out, ovLine{key: oomKey, label: t.Lookup(textOvOOMLabel), word: m.styles.Glyph(kittui.GlyphWarning) + " " + kittui.Escape(word),
			tone: kittui.StyleWarn, area: areaSystem})
	}
	if word, ok := backupNoticeWords[m.alerts.backup]; ok {
		tone := kittui.StyleWarn
		if m.alerts.backup == control.BackupNoticeFailed {
			tone = kittui.StyleFail
		}
		out = append(out, ovLine{key: backupKey, label: t.Lookup(textOvBackupLabel), word: m.styles.Glyph(kittui.GlyphWarning) + " " + t.Lookup(word),
			tone: tone, area: areaBackups})
	}
	return append(out, m.resourceHint()...)
}

func (m *Model) alertTime(t time.Time) string { return t.In(m.loc).Format("2006-01-02 15:04") }

const (
	textOvFailedLabel kittui.TextID = "overview.failedlabel"
	textOvOOMLabel    kittui.TextID = "overview.oomlabel"
	textOvOOMWord     kittui.TextID = "overview.oomword"
	textOvAlertSince  kittui.TextID = "overview.alertsince"

	textOvBackupLabel   kittui.TextID = "overview.backuplabel"
	textOvBackupMissing kittui.TextID = "overview.backupmissing"
	textOvBackupFailed  kittui.TextID = "overview.backupfailed"
	textOvBackupStale   kittui.TextID = "overview.backupstale"
)

// backupNoticeWords are the words of the Overview line for each notice of the regular backup.
var backupNoticeWords = map[string]kittui.TextID{
	control.BackupNoticeMissing: textOvBackupMissing, control.BackupNoticeFailed: textOvBackupFailed, control.BackupNoticeStale: textOvBackupStale,
}

func hostAlertsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textOvFailedLabel: "Failed services",
		textOvOOMLabel:    "Out of memory",
		textOvOOMWord:     "%s ended at %s (memory full)",
		textOvAlertSince:  "%s (since %s)",

		textOvBackupLabel:   "Backup",
		textOvBackupMissing: "no result of a backup run yet",
		textOvBackupFailed:  "the last backup failed",
		textOvBackupStale:   "the last backup is too old",
	}
}

func hostAlertsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textOvFailedLabel: "Fehlgeschlagene Dienste",
		textOvOOMLabel:    "Speicher voll",
		textOvOOMWord:     "%s beendet um %s (Speicher voll)",
		textOvAlertSince:  "%s (seit %s)",

		textOvBackupLabel:   "Backup",
		textOvBackupMissing: "noch kein Ergebnis eines Backup-Laufs",
		textOvBackupFailed:  "das letzte Backup ist fehlgeschlagen",
		textOvBackupStale:   "das letzte Backup ist zu alt",
	}
}
