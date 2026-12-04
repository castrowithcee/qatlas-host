package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// callerCell is what the client claimed about itself in an action log entry: whether a terminal was
// there and whether it ran as an agent. A claim for display; an entry without any shows a dash. The account
// behind sudo is the user of the row or stays in the audit output, so it never widens this column.
func (m *Model) callerCell(c control.Caller) string {
	t := m.text
	var parts []string
	switch {
	case c.Terminal == nil:
	case *c.Terminal:
		parts = append(parts, t.Lookup(textCallerTerminal))
	default:
		parts = append(parts, t.Lookup(textCallerNoTerminal))
	}
	if c.Agent {
		parts = append(parts, t.Lookup(textCallerAgent))
	}
	if len(parts) == 0 {
		return t.Lookup(textNoValue)
	}
	return strings.Join(parts, ", ")
}
