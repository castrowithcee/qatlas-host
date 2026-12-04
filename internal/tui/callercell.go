package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// callerCell is what the client claimed about itself in an action log entry: the account behind sudo, whether
// a terminal was there and whether it ran as an agent. A claim for display; an entry without any shows a dash.
// The account is left out when it is the user of the row already, so that the other columns keep their width.
func (m *Model) callerCell(c control.Caller, user *uint32) string {
	t := m.text
	var parts []string
	if c.SudoUID != 0 && (user == nil || *user != c.SudoUID) {
		parts = append(parts, t.Lookup(textCallerSudo, m.uidName(int(c.SudoUID))))
	}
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
