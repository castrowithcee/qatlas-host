package tui

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// securityOpen opens the Security area on the invented reports local, as a person without root, and presses keys.
func securityOpen(tab, local string, keys ...string) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		m.root = (&fakeRoot{reports: func([]string) string { return local }}).hook()
		switch tab {
		case "assess":
			m.sec.as.src = func(context.Context, Backend) assess.Report { return decodeAssess(t, local) }
			send(m, "go:security")
		default:
			m.sec.fw.src = func(context.Context, Backend) firewall.Report { return decodeReport(t, local) }
			send(m, "tab:security/firewall")
		}
		send(m, keys...)
	}
}

// securityDialogCases are the forms and questions of the assessment and the firewall.
func securityDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.asaccept", window: true, open: securityOpen("assess", asRootJSON, "y")},
		{id: "title:title.asreason", window: true, open: securityOpen("assess", asLocalJSON, "down", "down", "down", "F")},
		{id: "title:title.fwopen", window: true, open: securityOpen("firewall", fwReasonJSON, "n")},
		{id: "title:title.fwclose", window: true, open: securityOpen("firewall", fwReasonJSON, "d")},
		{id: "title:title.fwreason", window: true, open: securityOpen("firewall", fwForeignJSON, "e")},
	}
}
