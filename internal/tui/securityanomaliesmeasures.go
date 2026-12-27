package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// An open suspicion of a break-in stands with the countermeasures that qhost proposed for it, one row each in the order
// they are best applied, and names those it did not propose. The open ones are approved from here the way any proposal
// of the host is: one alone, or all of the suspicion together under one question.

// anomaliesTickPage is the page of a sequence that was started here; it has no ticks.
const anomaliesTickPage = "anomalies"

// banRecipe is the recipe that brings a tool that blocks addresses.
const banRecipe = "fail2ban"

func openCountermeasures(s control.HostSuspicion) (open []control.HostCountermeasure) {
	for _, p := range s.Proposals {
		if p.State == control.ProposalOpen {
			open = append(open, p)
		}
	}
	return open
}

func noBlockingTool(s control.HostSuspicion) bool {
	return slices.ContainsFunc(s.Gaps, func(g control.HostCountermeasureGap) bool { return g.Reason == control.GapNoBlockingTool })
}

// measureCells are the cells of a row of a proposal, below its suspicion.
func (m *Model) measureCells(p control.HostCountermeasure) []string {
	state, _ := m.proposalStateWord(p.State)
	what := m.measureText(p) + " (" + state + ")"
	if p.Message != "" {
		what += " " + p.Message
	}
	return []string{"", m.text.Lookup(textAnoProposal), "", what, ""}
}

// measureText says what the change of a proposal does, in words.
func (m *Model) measureText(p control.HostCountermeasure) string {
	arg := func(i int) string {
		if i < len(p.Args) {
			return p.Args[i]
		}
		return ""
	}
	t := m.text
	switch p.Action {
	case hostchange.ActionSessionEnd:
		return t.Lookup(textAnoDoSession, arg(0))
	case hostchange.ActionAddressBlock:
		return t.Lookup(textAnoDoBlock, arg(0), arg(1))
	case hostchange.ActionUserLock:
		return t.Lookup(textAnoDoLock, arg(0))
	case hostchange.ActionUserRemoveKey:
		return t.Lookup(textAnoDoKey, arg(1), arg(0))
	}
	return p.Action
}

// gapLines say for each countermeasure that is not proposed why.
func (m *Model) gapLines(s control.HostSuspicion, width int) (lines []string) {
	for _, g := range s.Gaps {
		action := m.anomalyKindText(textAnoGapAction, g.Action)
		why := m.anomalyKindText(textAnoGapWhy, g.Reason)
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, kittui.Escape(m.text.Lookup(textAnoGap, action, why)), width)...)
	}
	return lines
}

// measureHints are the actions of the marked row that deal with countermeasures: a suspicion runs all of its open
// proposals, a row of a proposal that one.
func (m *Model) measureHints(r anomalyRow) (out []kittui.Hint) {
	switch {
	case r.measure != nil && r.measure.State == control.ProposalOpen:
		out = append(out, kittui.Hint{Action: actApprove, Label: textKeyAnoRunOne, Priority: 3})
	case r.suspicion != nil && len(openCountermeasures(*r.suspicion)) > 0:
		out = append(out, kittui.Hint{Action: actApprove, Label: textKeyAnoRunAll, Priority: 3})
	}
	if r.suspicion != nil && noBlockingTool(*r.suspicion) {
		out = append(out, kittui.Hint{Action: actRecipeInstall, Label: textKeyAnoBanTool, Priority: 3})
	}
	return out
}

// askMeasures approves the marked proposal, or all open ones of the marked suspicion together.
func (m *Model) askMeasures() tea.Cmd {
	r, ok := m.markedAnomalyRow()
	switch {
	case !ok:
		return nil
	case r.measure != nil:
		return m.askHostApprove(control.ProposalInfo{ID: r.measure.ID, State: r.measure.State, Kind: control.ProposalKindHostChange})
	case r.suspicion == nil:
		return nil
	case m.batch != nil || m.settingsBusy():
		m.info(m.text.Lookup(textActionBusy))
		return nil
	}
	var items []*batchItem
	for _, p := range openCountermeasures(*r.suspicion) {
		items = append(items, &batchItem{inboxRow: inboxRow{ref: propRef{host: true, id: p.ID},
			info: control.ProposalInfo{ID: p.ID, State: p.State, Kind: control.ProposalKindHostChange}}})
	}
	m.decision = nil
	return m.planItems(anomaliesTickPage, items, false, "")
}

// askBanTool asks to install the recipe that can block an address.
func (m *Model) askBanTool() tea.Cmd {
	m.askHost(hostAsk{id: hostchange.ActionRecipeInstall, args: []string{banRecipe}, question: m.text.Lookup(textAskAnoBanTool),
		then: func(bool) tea.Cmd { return m.readAnomalies() }}, nil)
	return nil
}
