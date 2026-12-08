package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// changeLines are the changes yes makes.
func (m *Model) changeLines(flow *addFlow, width int) []string {
	t := m.text
	text := func(s string) []string { return m.wrapped(detailIndent, kittui.StyleText, s, width) }
	lines := []string{"", m.line(detailMargin, kittui.StyleActive, t.Lookup(textHeadChanges), width)}
	switch flow.res.Case {
	case control.SourceCaseClone:
		if flow.missing {
			lines = append(lines, text(t.Lookup(textChangeCreate))...)
		}
		lines = append(lines, text(t.Lookup(textChangeClone))...)
	case control.SourceCaseEmpty:
		lines = append(lines, m.emptyChangeLines(flow, text)...)
	case control.SourceCaseAdopt:
		lines = append(lines, text(t.Lookup(textChangeAdopt))...)
	case control.SourceCaseFiles:
		lines = append(lines, text(t.Lookup(textChangeFiles))...)
		switch ig := flow.res.Ignore; {
		case ig == nil:
			lines = append(lines, text(t.Lookup(textChangeIgnoreNone))...)
		case ig.Action == control.SourceIgnoreExtend:
			lines = append(lines, text(t.Lookup(textChangeIgnoreExtend, len(ig.Lines)))...)
		default:
			lines = append(lines, text(t.Lookup(textChangeIgnoreCreate, len(ig.Lines)))...)
		}
	default:
		lines = append(lines, text(t.Lookup(textChangeLocal))...)
	}
	if flow.noPermissions() {
		lines = append(lines, text(t.Lookup(textChangeNoPerms))...)
	}
	// The plan is the host side's own words; they stay as it wrote them.
	for _, l := range flow.plan.Summary {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, l, width)...)
	}
	if flow.selinux != "" {
		lines = append(lines, text(t.Lookup(textChangeSELinux, flow.selinux))...)
	}
	return append(lines, text(t.Lookup(textChangeDropIn))...)
}

// noteLabelWarning shows, as a warning, that adding the folder of flow bound it without its SELinux label.
func (m *Model) noteLabelWarning(flow *addFlow) {
	if flow != nil && flow.labelWarning != nil {
		m.warn(m.text.Lookup(textWarnSELinuxLabel, flow.labelWarning.Path, flow.labelWarning.Err.Error()))
	}
}
