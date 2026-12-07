package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// diffFirst says the proposal shows what it changes first and holds its full content folded below: an open
// proposal of a kind whose effect is a difference of values.
func (v *proposalView) diffFirst() bool {
	return v.kind != nil && v.info.State == control.ProposalOpen &&
		(v.kind.kind == control.ProposalKindStackSettings || v.kind.kind == control.ProposalKindWindow)
}

// kindEffectLines is what would keep the proposal from being applied now, first so it shows without scrolling,
// followed by what applying it would change.
func (m *Model) kindEffectLines(eff *kindEffect, width int) []string {
	if eff.kind == control.ProposalKindRollback {
		return m.rollbackEffectLines(eff, width)
	}
	if eff.src != nil {
		return m.sourceEffectLines(eff, width)
	}
	var lines []string
	t := m.text
	if h := eff.hold; h != nil {
		if len(h.Runs) > 0 {
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropHoldRuns, strings.Join(h.Runs, ", ")), width)...)
		}
		if h.Local != "" {
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropHoldLocal, h.Local), width)...)
		}
	}
	return append(lines, m.kindChangeLines(eff, width)...)
}

// kindChangeLines is each changed value before and after, in full. The values are marked with - and + as well as
// drawn in colour, so the difference reads without colour.
func (m *Model) kindChangeLines(eff *kindEffect, width int) []string {
	t := m.text
	none := t.Lookup(textNoValue)
	value := func(s string) string {
		if s == "" {
			return none
		}
		return s
	}
	if lines, ok := m.ownEffectLines(eff, width); ok {
		return lines
	}
	var lines []string
	switch {
	case len(eff.changes) == 0 && eff.kind == control.ProposalKindWindow:
		same := textPropWindowSame
		if eff.host {
			same = textPropWindowSameHost
		}
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(same), width)
	case len(eff.changes) == 0:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropSettingsSame), width)
	case eff.kind == control.ProposalKindWindow:
		head := textPropWindowChanges
		if eff.host {
			head = textPropWindowChangesHost
		}
		lines = m.wrapped(detailIndent, kittui.StyleText, t.Lookup(head), width)
	case !eff.had:
		lines = m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropSettingsNew), width)
	default:
		lines = m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropSettingsChanges), width)
	}
	command := false
	for _, ch := range eff.changes {
		style, after, mark := kittui.StyleText, kittui.StyleOK, "   "
		if isBackupCommand(ch.Path) {
			style, after, mark, command = kittui.StyleWarn, kittui.StyleWarn, "!! ", true
		}
		lines = append(lines, m.wrapped(detailIndent, style, mark+ch.Path, width)...)
		lines = append(lines, m.wrapped(detailIndent+3, kittui.StyleHint, "- "+t.Lookup(textPropBefore, value(ch.Before)), width)...)
		lines = append(lines, m.wrapped(detailIndent+3, after, "+ "+t.Lookup(textPropAfter, value(ch.After)), width)...)
	}
	if command {
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropBackupCommand), width)...)
	}
	return lines
}

// kindProposalLines are the lines of the content and, for an open proposal, of the effect. lines end with the
// heading of the content, which a diffFirst proposal replaces: it shows the effect first and the content folded
// below it.
func (m *Model) kindProposalLines(lines []string, width int) []string {
	t, v := m.text, &m.pv
	if v.kind == nil {
		return lines
	}
	if !v.diffFirst() {
		lines = append(lines, m.kindContentLines(v.kind, width)...)
		if v.info.State != control.ProposalOpen {
			return lines
		}
		return m.effectSection(append(lines, ""), width)
	}
	lines = m.effectSection(lines[:len(lines)-1], width)
	glyph := kittui.GlyphCollapsed
	if v.full {
		glyph = kittui.GlyphExpanded
	}
	v.foldAt = len(lines) + 1
	lines = append(lines, "", m.line(detailMargin, kittui.StyleActive,
		m.styles.Glyph(glyph)+" "+t.Lookup(textPropHeadFold, len(v.kind.proposed)), width))
	if v.full {
		lines = append(lines, m.kindContentLines(v.kind, width)...)
	}
	return lines
}

// effectSection is the heading of the effect and below it what applying would change, or why that is not known.
func (m *Model) effectSection(lines []string, width int) []string {
	t, v := m.text, &m.pv
	lines = append(lines, m.line(detailMargin, kittui.StyleActive, t.Lookup(textPropHeadEffect), width))
	switch {
	case v.kind.noStack:
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropNoStack, v.kind.stack), width)...)
	case v.kind.moved && v.kind.kind == control.ProposalKindRollback:
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropRollbackMoved), width)...)
	case v.kind.moved:
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropHoldMoved, v.kind.stack), width)...)
	case v.kind.src != nil && v.kind.src.moved:
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropSrcMoved), width)...)
	case v.kind.taken:
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropChannelTaken, v.kind.channel.Name), width)...)
	case v.kind.changed != "":
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(v.kind.changed), width)...)
	case v.effectErr != nil:
		return append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropEffectFailed, m.serviceText(v.effectErr)), width)...)
	case !v.kind.worked:
		return lines
	}
	return append(lines, m.kindEffectLines(v.kind, width)...)
}

// ownEffectLines renders the effect of a kind that does not show a list of changed settings; false for the others.
func (m *Model) ownEffectLines(eff *kindEffect, width int) ([]string, bool) {
	if isRemoveKind(eff.kind) {
		return m.serviceCmdEffectLines(eff, width), true
	}
	switch eff.kind {
	case control.ProposalKindGrant:
		return m.grantEffectLines(eff, width), true
	case control.ProposalKindStackHold:
		return m.holdEffectLines(eff, width), true
	case control.ProposalKindStackAction:
		return m.actionEffectLines(eff, width), true
	case control.ProposalKindStackPromote:
		return m.promoteEffectLines(eff, width), true
	case control.ProposalKindStackDatadir:
		return m.datadirEffectLines(eff, width), true
	case control.ProposalKindSourceMove:
		return m.moveEffectLines(eff, width), true
	case control.ProposalKindStackBackup, control.ProposalKindNotifyTest, control.ProposalKindHostNotifyTest, control.ProposalKindWindowReset,
		control.ProposalKindStorageClean, control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh:
		return m.serviceCmdEffectLines(eff, width), true
	case control.ProposalKindUpdateVersion:
		return m.updateEffectLines(eff, width), true
	case control.ProposalKindNotifyChannel, control.ProposalKindHostNotifyChannel:
		return m.wrapped(detailIndent, kittui.StyleText, m.text.Lookup(textPropChannelNew), width), true
	}
	return nil, false
}
