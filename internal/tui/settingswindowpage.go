package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// windowLines are the lines of the window page: the instance, then every service with the window that applies to
// it and where it comes from, and the note where the host window is changed. Until the read is answered they say
// why there is nothing yet.
func (m *Model) windowLines(width, height int) []string {
	if p := m.set.window; !p.loaded || p.err != nil {
		return m.partLines(p, width)
	}
	lines := m.instanceLines(width)
	for _, w := range m.set.windows {
		title := m.text.Lookup(textPageWindow)
		if w.engine != "" {
			title = w.engine
		}
		lines = append(lines, m.framed(title, m.originText(w.res.Origin), width, 0, func(width int) []string {
			if w.err != nil {
				return m.wrapped(detailIndent, kittui.StyleFail, m.errorText(w.err), width)
			}
			body := append(m.windowValues(w.res, width), m.windowState(w.res, width))
			return append(body, m.windowFacts(w.res, width)...)
		})...)
	}
	return append(lines, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(textWindowHostHint), width)...)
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
// warning.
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
