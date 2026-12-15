package cli

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/output"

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
// which, else the user.
func submitterOf(p control.ProposalInfo) string {
	if p.Station != "" {
		return "control station " + p.Station
	}
	return p.SubmitterName
}

func proposalTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// text keeps a value of the submitter intact in structured output, where encoding escapes it, and makes it
// safe for a terminal otherwise.
func text(format output.Format, s string) string {
	if structuredFormat(format) {
		return s
	}
	return plainText(s)
}

// plainText replaces every control character, line and paragraph separator, bidirectional control and invalid
// byte of untrusted text by U+FFFD, so it cannot move the cursor or reorder what a terminal shows.
func plainText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n <= 1, unicode.IsControl(r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r), isBidi(r):
			b.WriteRune(utf8.RuneError)
		default:
			b.WriteRune(r)
		}
		i += n
	}
	return b.String()
}

func isBidi(r rune) bool {
	return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f || r == 0x061c
}

// reasonCell is the reason in a column of the list: cut to reasonColumnChars in text, whole in structured output.
func reasonCell(format output.Format, reason string) string {
	if structuredFormat(format) {
		return reason
	}
	r := []rune(plainText(reason))
	if len(r) > reasonColumnChars {
		return string(r[:reasonColumnChars]) + "..."
	}
	return string(r)
}

const reasonColumnChars = 40
