package cli

import (
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// countermeasureRows are the rows below a suspicion, with its ID: one for each change that qhost made by itself, one for each proposal that qhost made for it, in the
// order they are best applied, and one for each countermeasure it did not propose, with the reason.
func countermeasureRows(x control.HostSuspicion) []output.Row {
	var rows []output.Row
	row := func(kind, detail string) {
		rows = append(rows, output.Row{"id": x.ID, "time": x.Time.UTC().Format(time.RFC3339), "kind": kind, "user": x.User,
			"address": x.Address, "detail": detail, "count": 0, "known": false})
	}
	for _, r := range x.Reactions {
		detail := "done by itself: " + strings.Join(append([]string{r.Action}, r.Args...), " ")
		if !r.Until.IsZero() {
			detail += ", until " + r.Until.UTC().Format(time.RFC3339) + "; sudo qhost host undo " + r.JournalID + " lifts the block"
		}
		row("reaction", detail)
	}
	for _, p := range x.Proposals {
		detail := "proposal " + p.ID + ", " + p.State + ": " + strings.Join(append([]string{p.Action}, p.Args...), " ")
		if p.Message != "" {
			detail += " (" + p.Message + ")"
		}
		row("countermeasure", detail)
	}
	for _, g := range x.Gaps {
		row("countermeasure-missing", g.Action+": "+gapText(g.Reason))
	}
	return rows
}

// gapText says why a countermeasure is not proposed and, where there is one, the way to it.
func gapText(reason string) string {
	switch reason {
	case control.GapNoSession:
		return "no session of this login is open, or it could not be told which one it is"
	case control.GapNoBlockingTool:
		return "no tool is installed that can block the address; install the recipe fail2ban with 'sudo qhost software install fail2ban'"
	case control.GapBlockingToolOff:
		return "the installed blocking tool does not run; see 'qhost software bans'"
	case control.GapLastAdmin:
		return "nobody could log in as an administrator afterwards; first give another administrator an SSH key with 'sudo qhost host apply user.add-key <name>'"
	case control.GapLimit:
		return "as many proposals of Qatlas Host are open as may be; it follows when one of them is decided"
	case control.GapMoreKeys:
		return "more SSH keys are new than are proposed for removal; the rows ssh-key-added name them all"
	}
	return "the host does not take this change for this account, session or address"
}
