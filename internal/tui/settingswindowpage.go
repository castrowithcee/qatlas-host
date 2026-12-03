package tui

import (
	tea "charm.land/bubbletea/v2"

	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// formWindowHost is the page of the maintenance window: the form of the host window. An own window is a form of
// its own that opens over it.
const formWindowHost formKind = formFileCopy + 1

// windowHostForm is the form of the host window, filled from what the page read.
func (m *Model) windowHostForm() *settingsForm {
	return m.windowFields(formWindowHost, textTitleWindowHost, m.hostWindowBase())
}

// showWindowPage makes the window page its form again once a form that covered it is closed. Until the read is
// answered the page shows no form.
func (m *Model) showWindowPage() {
	s := m.set
	if m.area == areaSettings && s.page == pageWindow && s.form == nil && s.window.loaded && s.window.err == nil {
		s.form = m.windowHostForm()
	}
}

// refreshWindowForm takes a read of the windows: the page gets its form, outside of it, and a form without
// unsaved changes starts again from what was read.
func (m *Model) refreshWindowForm() {
	s := m.set
	if m.area != areaSettings {
		return
	}
	switch f := s.form; {
	case f == nil:
		s.form = m.windowHostForm()
		if m.zone != kittui.ZoneTabs {
			m.setZone(kittui.ZoneSubtabs)
		}
	case f.kind == formWindowHost && !f.form.Changed():
		s.form = m.windowHostForm()
	}
}

// focusWindowForm is the key of the host window: it moves the focus into the form, as down does.
func (m *Model) focusWindowForm() (cmd tea.Cmd) {
	if f := m.set.form; f != nil && f.kind == formWindowHost {
		m.setZone(kittui.ZoneForm)
	}
	return nil
}

// windowHead are the lines above the host window form: the instance, what the host window says besides its
// values, and with several services each of them with the window that applies to it.
func (m *Model) windowHead(width int) []string {
	lines := m.instanceLines(width)
	multi := len(m.set.windows) > 1
	for _, w := range m.set.windows {
		host := w.err == nil && w.res.Origin == control.WindowOriginHost
		if host && !multi {
			lines = append(lines, m.windowFacts(w.res, width)...)
			continue
		}
		title := m.text.Lookup(textPageWindow)
		if w.engine != "" {
			title = w.engine
		}
		lines = append(lines, m.framed(title, m.originText(w.res.Origin), width, 0, func(width int) []string {
			if w.err != nil {
				return m.wrapped(detailIndent, kittui.StyleFail, m.errorText(w.err), width)
			}
			// The values of a window that follows the host are those of the form.
			var body []string
			if !host {
				body = m.windowValues(w.res, width)
			}
			return append(append(body, m.windowState(w.res, width)), m.windowFacts(w.res, width)...)
		})...)
	}
	return append(lines, "")
}

// windowValues are the lines of the values of a window.
func (m *Model) windowValues(w control.WindowResult, width int) []string {
	t := m.text
	return []string{
		m.line(detailIndent, kittui.StyleText, t.Lookup(textDetailDays, m.dayList(w.Days)), width),
		m.line(detailIndent, kittui.StyleText, strings.Join([]string{t.Lookup(textDetailStart, w.Start),
			t.Lookup(textDetailDuration, w.Duration), t.Lookup(textDetailZone, w.Zone)}, ", "), width),
	}
}

// windowState is the line that says whether a window is open now.
func (m *Model) windowState(w control.WindowResult, width int) string {
	state := m.text.Lookup(textHeaderWindowShut)
	if w.Open {
		state = m.text.Lookup(textHeaderWindowOpen)
	}
	return m.line(detailIndent, kittui.StyleText, state, width)
}

// windowFacts are the lines about a window besides its values and state: the next opening, the last work and a
// warning. The header already says whether the host window is open.
func (m *Model) windowFacts(w control.WindowResult, width int) []string {
	t := m.text
	var lines []string
	if !w.NextOpening.IsZero() {
		lines = append(lines, m.line(detailIndent, kittui.StyleText, t.Lookup(textDetailNext, m.stamp(w.NextOpening)), width))
	}
	if !w.LastRun.IsZero() {
		lines = append(lines, m.line(detailIndent, kittui.StyleText, t.Lookup(textDetailLastRun, m.stamp(w.LastRun)), width))
	}
	if w.Warning != "" {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textWindowWarning, kittui.Escape(w.Warning)), width)...)
	}
	return lines
}
