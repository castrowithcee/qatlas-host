package tui

import (
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of a stop or removal of containers outside qhost.
const (
	textStateStoppedOutside   kittui.TextID = "state.stoppedoutside"
	textFindingsStoppedOut    kittui.TextID = "findings.stoppedoutside"
	textDetailStoppedOutside  kittui.TextID = "detail.stoppedoutside"
	textStoppedOutsideSince   kittui.TextID = "stoppedoutside.since"
	textStoppedOutsidePartly  kittui.TextID = "stoppedoutside.partly"
	textStoppedOutsideRemoved kittui.TextID = "stoppedoutside.removed"
	textStoppedOutsideHint    kittui.TextID = "stoppedoutside.hint"
	textStoppedOutsideRest    kittui.TextID = "stoppedoutside.rest"
)

func stoppedOutsideEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textStateStoppedOutside:   "stopped outside %s",
		textFindingsStoppedOut:    "%d stopped outside Qatlas Host",
		textDetailStoppedOutside:  "Stopped outside Qatlas Host",
		textStoppedOutsideSince:   "stopped outside Qatlas Host since %s",
		textStoppedOutsidePartly:  "partly stopped outside Qatlas Host since %s",
		textStoppedOutsideRemoved: "%s (removed)",
		textStoppedOutsideHint:    "The stack stays off: commits, the maintenance window and updates leave it out. {stackstart} in Deployment > Stacks starts it and lifts the mark.",
		textStoppedOutsideRest:    "The rest of the stack is monitored as before. {stackstart} in Deployment > Stacks starts what was stopped and lifts the mark.",
	}
}

func stoppedOutsideGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textStateStoppedOutside:   "extern gestoppt %s",
		textFindingsStoppedOut:    "%d außerhalb von Qatlas Host gestoppt",
		textDetailStoppedOutside:  "Außerhalb von Qatlas Host gestoppt",
		textStoppedOutsideSince:   "außerhalb von Qatlas Host gestoppt seit %s",
		textStoppedOutsidePartly:  "teilweise außerhalb von Qatlas Host gestoppt seit %s",
		textStoppedOutsideRemoved: "%s (gelöscht)",
		textStoppedOutsideHint:    "Der Stack bleibt aus: Commits, das Wartungsfenster und Updates lassen ihn aus. {stackstart} in Deployment > Stacks startet ihn und hebt die Markierung auf.",
		textStoppedOutsideRest:    "Der Rest des Stacks wird weiter überwacht. {stackstart} in Deployment > Stacks startet das Gestoppte und hebt die Markierung auf.",
	}
}

// outsideSince says since when the stack, or a part of it, is stopped outside qhost.
func outsideSince(t kittui.Translator, o *control.OutsideStopInfo, loc *time.Location) string {
	id := textStoppedOutsidePartly
	if o.Whole {
		id = textStoppedOutsideSince
	}
	return t.Lookup(id, o.Since.In(loc).Format(lastRunLayout))
}

// stoppedOutsideSection is the mark of containers stopped or removed outside qhost: since when, which, and how to
// bring them back.
func (m *Model) stoppedOutsideSection(r stackRow, width int) []string {
	o := r.outside
	if o == nil {
		return nil
	}
	t := m.text
	hint := textStoppedOutsideRest
	if o.Whole {
		hint = textStoppedOutsideHint
	}
	return m.framed(t.Lookup(textDetailStoppedOutside), "", width, 0, func(width int) []string {
		lines := m.wrapped(detailIndent, kittui.StyleWarn, outsideSince(t, o, m.loc), width)
		for _, c := range o.Containers {
			name := c.Name
			if name == "" {
				name = c.Service
			}
			name = kittui.Escape(name)
			if c.Removed {
				name = t.Lookup(textStoppedOutsideRemoved, name)
			}
			lines = append(lines, m.line(detailIndent, kittui.StyleText, name, width))
		}
		return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(hint), width)...)
	})
}

// outsideHints are the lines of the overview about stacks with containers stopped outside qhost. They are a notice
// and count in no finding.
func (m *Model) outsideHints(rows []stackRow) []ovLine {
	var out []ovLine
	multi := m.multiEngine()
	for _, r := range rows {
		if r.outside == nil {
			continue
		}
		out = append(out, ovLine{key: "outside:" + r.engine + "/" + r.name, label: stackLabel(multi, r.engine, r.name),
			word: m.styles.Glyph(kittui.GlyphWarning) + " " + outsideSince(m.text, r.outside, m.loc),
			tone: kittui.StyleWarn, stack: stackRef{r.engine, r.name}, area: areaStacks})
	}
	return out
}
