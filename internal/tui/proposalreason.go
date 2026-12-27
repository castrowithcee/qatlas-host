package tui

import (
	"fmt"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// reasonCellChars is how much of a reason the list shows.
const reasonCellChars = 40

// reasonLines are the lines that open the view of a proposal: the reason of the submitter, as text of the
// submitter, and a blank line. A proposal without a reason has none.
func (m *Model) reasonLines(reason string, width int) []string {
	if reason == "" {
		return nil
	}
	return append(m.wrapped(detailMargin, kittui.StyleActive, m.text.Lookup(textPropWhy, proposalShort(reason)), width), "")
}

// askedWithReason puts the reason of the submitter before the question of an approval.
func (m *Model) askedWithReason(reason, question string) string {
	if reason == "" {
		return question
	}
	return m.text.Lookup(textPropAskWhy, kittui.Escape(proposalShort(reason)), question)
}

// reasonCell is the reason cut for a column of the list.
func (m *Model) reasonCell(reason string) string {
	r := []rune(reason)
	switch {
	case len(r) == 0:
		return m.text.Lookup(textNoValue)
	case len(r) > reasonCellChars:
		return string(r[:reasonCellChars]) + "…"
	}
	return reason
}

// proposalSubmitter names who submitted p: the control station when one did, else the account. A station is
// no account of the person, so its row shows neither the account nor its user ID.
func (m *Model) proposalSubmitter(p control.ProposalInfo, withUID bool) string {
	switch {
	case p.Origin == control.ProposalOriginQhost:
		return m.text.Lookup(textPropFromQhost)
	case p.Station != "":
		return m.text.Lookup(textPropFromStation, kittui.Escape(proposalShort(p.Station)))
	case withUID:
		return fmt.Sprintf("%s (%d)", proposalShort(p.SubmitterName), p.SubmitterUID)
	}
	return proposalShort(p.SubmitterName)
}

// proposalHeader is the top of the view of a proposal: the reason of the submitter, then who submitted it, when,
// when it expires and its state, then the note, failure or reason of a rejection.
func (m *Model) proposalHeader(p control.ProposalInfo, engine string, width int) []string {
	t := m.text
	lines := m.reasonLines(p.Reason, width)
	state, tone := m.proposalStateWord(p.State)
	fields := []field{
		{t.Lookup(textPropFieldSubmitter), m.proposalSubmitter(p, true), kittui.StyleText},
		{t.Lookup(textPropFieldSubmitted), m.proposalTime(p.Submitted), kittui.StyleText},
		{t.Lookup(textPropFieldExpires), m.proposalTime(p.Expires), kittui.StyleText},
		{t.Lookup(textPropFieldState), state, tone},
	}
	if p.Origin == control.ProposalOriginQhost && p.Suspicion != 0 {
		fields = append(fields, field{t.Lookup(textPropFieldOccasion), t.Lookup(textPropOccasion), kittui.StyleWarn})
	}
	if engine != "" {
		fields = append(fields, field{t.Lookup(textPropFieldEngine), engine, kittui.StyleText})
	}
	lines = append(lines, m.fieldLines(fields, width)...)
	if p.Message != "" {
		style, label := kittui.StyleText, textPropMessage
		switch p.State {
		case control.ProposalFailed:
			style, label = kittui.StyleFail, textPropFailure
		case control.ProposalRejected:
			label = textPropReason
		}
		lines = append(lines, m.wrapped(detailIndent, style, t.Lookup(label, proposalShort(p.Message)), width)...)
	}
	return lines
}

// openReason is the reason of the proposal id when it is the one open in the view, else empty.
func (m *Model) openReason(id string) string {
	if m.pv.open && m.pv.id == id {
		return m.pv.info.Reason
	}
	return ""
}
