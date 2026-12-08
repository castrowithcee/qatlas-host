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
)

// HostOOM reads the processes the kernel ended for lack of memory from the host service, which asks the root helper.
type HostOOM interface {
	OOMEvents(ctx context.Context, since time.Time) (control.HostOOMEventsResult, error)
}

// OOMEvents implements HostOOM.
func (h *HostChannel) OOMEvents(ctx context.Context, since time.Time) (res control.HostOOMEventsResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostOOMEventsCommand,
		control.HostOOMEventsArgs{Since: since.UTC().Format(time.RFC3339)}, &res)
	return res, err
}

// alertsRead is one read. A part that could not be read is left out, so the Overview keeps what it knew of it.
type alertsRead struct {
	failed              []hostservices.Service
	oom                 []roothelper.OOMEvent
	failedRead, oomRead bool
}

// alertState is what the interface knows of both; reading is true while a read is under way.
type alertState struct {
	alertsRead
	reading bool
}

type alertsMsg struct{ alertsRead }

// readAlertsFrom is the source of the Overview: the failed services without root, the kills through the host service.
func readAlertsFrom(oom HostOOM, now func() time.Time) func(context.Context) alertsRead {
	return func(ctx context.Context) alertsRead {
		var a alertsRead
		if failed, err := (hostservices.Reader{}).Failed(ctx); err == nil {
			a.failed, a.failedRead = failed, true
		}
		if oom != nil {
			if res, err := oom.OOMEvents(ctx, now().Add(-oomWindow)); err == nil {
				a.oom, a.oomRead = res.Events, true
			}
		}
		return a
	}
}

// readAlerts reads both off the event loop; it stays idle where no source is set or a read is under way.
func (m *Model) readAlerts() tea.Cmd {
	src, ctx := m.alertsSrc, m.ctx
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
		m.alerts.oom, m.alerts.oomRead = msg.oom, true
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
	return out
}

func (m *Model) alertTime(t time.Time) string { return t.In(m.loc).Format("2006-01-02 15:04") }

const (
	textOvFailedLabel kittui.TextID = "overview.failedlabel"
	textOvOOMLabel    kittui.TextID = "overview.oomlabel"
	textOvOOMWord     kittui.TextID = "overview.oomword"
	textOvAlertSince  kittui.TextID = "overview.alertsince"
)

func hostAlertsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textOvFailedLabel: "Failed services",
		textOvOOMLabel:    "Out of memory",
		textOvOOMWord:     "%s ended at %s (memory full)",
		textOvAlertSince:  "%s (since %s)",
	}
}

func hostAlertsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textOvFailedLabel: "Fehlgeschlagene Dienste",
		textOvOOMLabel:    "Speicher voll",
		textOvOOMWord:     "%s beendet um %s (Speicher voll)",
		textOvAlertSince:  "%s (seit %s)",
	}
}
