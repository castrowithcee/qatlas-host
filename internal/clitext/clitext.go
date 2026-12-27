// Package clitext holds what the commands of more than one program show alike: text of an untrusted submitter made safe
// for a terminal, times, lists and the diagnostic of a wrong command line. It builds for every system.
package clitext

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// ReasonColumnChars is the length a reason is cut to in a column of a list.
const ReasonColumnChars = 40

// Structured says the format keeps text intact, where its encoding escapes it.
func Structured(f output.Format) bool { return f == output.FormatJSON || f == output.FormatTOON }

// UsageFailure is the diagnostic of a command line that cannot be used.
func UsageFailure(message, next string) error {
	return &cli.Failure{Code: output.CodeUsage, Message: message, NextStep: next, Usage: true}
}

// Time is t in RFC 3339 and UTC, empty for the zero time.
func Time(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Text keeps a value of the submitter intact in structured output, where encoding escapes it, and makes it safe for a
// terminal otherwise.
func Text(format output.Format, s string) string {
	if Structured(format) {
		return s
	}
	return Plain(s)
}

// Plain replaces every control character, line and paragraph separator, bidirectional control and invalid byte of
// untrusted text by U+FFFD, so it cannot move the cursor or reorder what a terminal shows.
func Plain(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n <= 1, unicode.IsControl(r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r), IsBidi(r):
			b.WriteRune(utf8.RuneError)
		default:
			b.WriteRune(r)
		}
		i += n
	}
	return b.String()
}

// IsBidi says r controls the direction of text.
func IsBidi(r rune) bool {
	return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f || r == 0x061c
}

// ReasonCell is the reason in a column of a list: cut to ReasonColumnChars in text, whole in structured output.
func ReasonCell(format output.Format, reason string) string {
	if Structured(format) {
		return reason
	}
	r := []rune(Plain(reason))
	if len(r) > ReasonColumnChars {
		return string(r[:ReasonColumnChars]) + "..."
	}
	return string(r)
}

// ListValue renders a list of words: a list in JSON, one text joined with sep elsewhere, because a table or compact
// row holds no list.
func ListValue(f output.Format, list []string, sep string) any {
	if list == nil {
		list = []string{}
	}
	if f == output.FormatJSON {
		return list
	}
	return strings.Join(list, sep)
}

// QuoteLines prints untrusted lines behind a bar, so that none passes for a line of qhost.
func QuoteLines(w io.Writer, lines []string) {
	for _, line := range lines {
		_, _ = fmt.Fprintln(w, strings.TrimRight("  | "+Plain(strings.ReplaceAll(strings.TrimSuffix(line, "\r"), "\t", "    ")), " "))
	}
}
