package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// importSetupLines are the routes and ports of the old host with what the import does with each. The words of a code are
// those of this interface; a code this version does not know shows the words of the preview.
func (m *Model) importSetupLines(p stackimport.Preview, width int) []string {
	if len(p.Routes)+len(p.Ports) == 0 {
		return nil
	}
	t := m.text
	lines := []string{"", m.line(detailMargin, kittui.StyleActive, t.Lookup(textHeadImportSetup, len(p.Routes)+len(p.Ports)), width)}
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textSetupNote), width)...)
	for _, r := range p.Routes {
		lines = append(lines, m.outcomeLines(r.Outcome, t.Lookup(textSetupRoute, r.Domain, r.Service, m.setupState(r.State)), width)...)
		if id, known := importDNSTexts[r.DNS]; known {
			args := []any{}
			if len(r.Addresses) > 0 && id == textSetupDNSElsewhere {
				args = append(args, strings.Join(r.Addresses, ", "))
			}
			lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(id, args...), width)...)
		}
	}
	for _, x := range p.Ports {
		head := t.Lookup(textSetupPort, x.Port, x.Service, m.setupState(x.State))
		if x.Reason != "" {
			head = t.Lookup(textSetupPortReason, x.Port, x.Service, x.Reason, m.setupState(x.State))
		}
		lines = append(lines, m.outcomeLines(x.Outcome, head, width)...)
	}
	return lines
}

func (m *Model) setupState(state string) string {
	if id, known := importStateTexts[state]; known {
		return m.text.Lookup(id)
	}
	return state
}

// outcomeLines are head and, unless it is simply set up, why, what this host says to it and the way by hand.
func (m *Model) outcomeLines(o stackimport.Outcome, head string, width int) []string {
	t, style := m.text, kittui.StyleText
	if o.State == stackimport.StateConflict || o.State == stackimport.StateNotPossible {
		style = kittui.StyleWarn
	}
	lines := m.wrapped(detailIndent, style, head, width)
	why, fix := o.Why, o.Fix
	if w, known := importOutcomeTexts[o.Code]; known {
		why, fix = t.Lookup(importOutcomeID(o.Code, "why")), ""
		if w[1] != "" {
			fix = t.Lookup(importOutcomeID(o.Code, "fix"))
		}
	}
	add := func(style kittui.TextStyle, text string) {
		lines = append(lines, m.wrapped(detailIndent+2, style, text, width)...)
	}
	if why != "" {
		add(kittui.StyleHint, why)
	}
	if o.Detail != "" {
		add(kittui.StyleHint, t.Lookup(textImportDetail, o.Detail))
	}
	if fix != "" {
		add(kittui.StyleText, t.Lookup(textMcFix, fix))
	}
	if o.Command != "" && o.State != stackimport.StateSetUp && o.State != stackimport.StateUnchecked {
		add(kittui.StyleText, t.Lookup(textSetupCommand, o.Command))
	}
	return lines
}
