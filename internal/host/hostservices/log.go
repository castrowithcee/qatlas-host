package hostservices

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// Lines of the log of a service: the default and the most one read returns.
const (
	DefaultLogLines = 20
	MaxLogLines     = 200
)

// ErrNoJournalAccess says the caller may not read the journal: it needs root or the group adm or
// systemd-journal. Read it with sudo, as LogArgs gives it.
var ErrNoJournalAccess = errors.New("the journal of the host may not be read by this user")

// Log returns the last lines of the log of a service, oldest first. n is clamped to 1..MaxLogLines.
func (r Reader) Log(ctx context.Context, unit string, n int) ([]string, error) {
	if err := ValidUnit(unit); err != nil {
		return nil, err
	}
	out, stderr, err := r.run(ctx, "journalctl", "--no-pager", "--output=short-iso",
		"--lines="+strconv.Itoa(clampLines(n)), "--unit="+unit)
	if noAccess(stderr) {
		return nil, ErrNoJournalAccess
	}
	if err != nil {
		return nil, err
	}
	lines := []string{}
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		// "-- No entries --" and similar markers are not log lines.
		if l != "" && !strings.HasPrefix(l, "-- ") {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

func clampLines(n int) int {
	switch {
	case n < 1:
		return DefaultLogLines
	case n > MaxLogLines:
		return MaxLogLines
	}
	return n
}

// journalctl prints a hint, and exits with 0, when the caller sees no system journal.
func noAccess(stderr []byte) bool {
	s := strings.ToLower(string(stderr))
	return strings.Contains(s, "insufficient permissions") || strings.Contains(s, "not seeing messages from")
}

// LogArgs are the arguments after "qhost" that read the log of a service as root, as "sudo qhost" or, as root,
// "qhost" runs them; the answer is the JSON of the command 'host service'.
func LogArgs(unit string, n int) []string {
	return []string{"host", "service", "--output", "json", "--lines", strconv.Itoa(clampLines(n)), "--", unit}
}
