package cli

import (
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Showing the fields of a proposal and the text of its submitter.

func proposalFields(format output.Format, p control.ProposalInfo) []output.Field {
	fields := []output.Field{
		{Name: "id", Value: text(format, p.ID)}, {Name: "kind", Value: text(format, p.Kind)},
		{Name: "state", Value: text(format, p.State)}, {Name: "fingerprint", Value: text(format, p.Fingerprint)},
		{Name: "submitter", Value: text(format, submitterOf(p))}, {Name: "submitter_uid", Value: p.SubmitterUID},
		{Name: "submitted", Value: proposalTime(p.Submitted)}, {Name: "expires", Value: proposalTime(p.Expires)},
	}
	if p.Origin != "" {
		fields = append(fields, output.Field{Name: "origin", Value: text(format, p.Origin)}, output.Field{Name: "suspicion", Value: p.Suspicion})
	}
	if p.Station != "" {
		fields = append(fields, output.Field{Name: "station", Value: text(format, p.Station)})
	}
	if p.Reason != "" {
		fields = append(fields, output.Field{Name: "reason", Value: text(format, p.Reason)})
	}
	if p.Message != "" {
		fields = append(fields, output.Field{Name: "message", Value: text(format, p.Message)})
	}
	return fields
}

// submitterOf names who submitted p: the control station when it came from one, whose account name says nothing about
// which, qhost itself when it made the proposal, else the user.
func submitterOf(p control.ProposalInfo) string {
	if p.Origin == control.ProposalOriginQhost {
		return control.ProposalQhostName
	}
	if p.Station != "" {
		return "control station " + p.Station
	}
	return p.SubmitterName
}

func proposalTime(t time.Time) string { return clitext.Time(t) }

// text keeps a value of the submitter intact in structured output and makes it safe for a terminal otherwise.
func text(format output.Format, s string) string { return clitext.Text(format, s) }

func plainText(s string) string { return clitext.Plain(s) }

func isBidi(r rune) bool { return clitext.IsBidi(r) }

func reasonCell(format output.Format, reason string) string {
	return clitext.ReasonCell(format, reason)
}
