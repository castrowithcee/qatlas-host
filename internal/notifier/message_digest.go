package notifier

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

// maxCell bounds a cell of the table in characters: subjects and states come from events, some of them from
// the instances.
const maxCell = 120

// states is the state a collected event reports, by its type; a type missing here shows itself.
var states = map[string]string{
	EventSucceeded: "deployed", EventFailed: "run failed", EventRolledBack: "rolled back",
	EventRollbackFailed: "rollback failed", EventRecovered: "fine again", EventRecoveryFailed: "not repaired",
	EventUpdateAvailable: "update available", EventPatchAvailable: "patch available", EventNotReady: "not ready",
	EventReady: "ready", EventStoppedOutside: "stopped outside qhost", EventStacksHeld: "new stacks held back", EventCheckFailed: "registry check failed", EventRebootRequired: "restart needed", EventChangeTakenBack: "change taken back",
	EventResourceWarning: "running low", EventResourceCritical: "critically low", EventResourceResolved: "fine again",
	EventLoginNewOrigin: "login from a new address", EventLoginRoot: "root login", EventLoginFailures: "failed logins",
	EventAdminAdded: "new administrator", EventSSHKeyAdded: "new SSH key", EventPortOpened: "new open port",
	EventBreakInSuspicion: "suspicion of a break-in",
	EventAutostartAdded:   "new program that starts by itself", EventRootAccessAdded: "new way to root rights",
	EventProgramChanged: "program files differ from their packages", EventSystemFilesChanged: "system files changed",
	EventBreakInReaction: "automatic reaction to a suspicion of a break-in",
	EventSecurityAlert:   "critical security finding", EventSecurityFinding: "security finding",
	EventResourceLimitNear: "near a limit", EventRecurringFailure: "fails again and again", EventBackupFailed: "backup failed", EventBackupDone: "backup done", EventBackupCheckFailed: "backup check failed",
}

// digestMessage writes the notification of collected events as a table with one row per event, in the order
// they came: its subject, its state and the time it was reported. A last line counts the events left out
// because they settled each other. A text over the limit of the chat services ends after the rows that fit
// with "… and N more". A digest never goes to a webhook, so it has no JSON.
func digestMessage(ps []pending, settled int) kitnotify.Message {
	m, _ := digestCut(ps, settled, "")
	return m
}

// digestCut is digestMessage and the number of rows its text shows.
func digestCut(ps []pending, settled int, lead string) (kitnotify.Message, int) {
	m := kitnotify.Message{Subject: "Summary of " + eventCount(len(ps)), Text: digestText(ps, settled, len(ps), lead)}
	if textUnits(m) <= kitnotify.MaxText-textMargin {
		return m, len(ps)
	}
	// The longest cut text that fits: its length grows with the number of rows shown.
	shown := sort.Search(len(ps)-1, func(n int) bool {
		m.Text = digestText(ps, settled, n+1, lead)
		return textUnits(m) > kitnotify.MaxText-textMargin
	})
	m.Text = digestText(ps, settled, shown, lead)
	return m, shown
}

// digestText is the table of the first n events and the line on the settled ones, below the line lead if it is
// not empty.
func digestText(ps []pending, settled, n int, lead string) string {
	var b strings.Builder
	if lead != "" {
		b.WriteString(lead + "\n")
	}
	b.WriteString("Subject | State | Time")
	for _, p := range ps[:n] {
		b.WriteString("\n" + cell(subjectOf(p.ev).String()) + " | " + cell(stateOf(p.ev)) + " | " + utc(p.at))
	}
	if n < len(ps) {
		b.WriteString("\n… and " + strconv.Itoa(len(ps)-n) + " more")
	}
	if note := digestNote(ps, settled, "\n\n"); note != "" {
		b.WriteString("\n\n" + note)
	}
	return b.String()
}

// settledNote is the line on the events left out because they settled each other.
func settledNote(settled int) string {
	return "Left out: " + eventCount(settled) + " that settled within the collection time, " +
		"such as a container that failed and runs again."
}

// stateOf is the state cell of an event, with its run, its cause and the work of another stack it was found during.
func stateOf(ev Event) string {
	s := states[ev.Type]
	switch {
	case ev.Type == EventContainerFailed:
		s = failurePhrase(ev.Kind) + causeNote(ev.Cause)
	case ev.Type == EventResourceLimitNear:
		s = "near its " + ev.Resource + " limit"
	case ev.Type == EventProposalSubmitted:
		return proposalState(ev)
	case ev.Type == EventStationAction:
		return stationActionState(ev)
	case s == "":
		s = ev.Type
	}
	if ev.Cause != "" && ev.Type != EventContainerFailed {
		s += " (" + ev.Cause + ")"
	}
	if ev.Run != "" {
		s += ", run " + ev.Run
	}
	if p := duringPhrase(ev); p != "" {
		s += ", " + p
	}
	return s
}

// cell makes s one cell of the table: one line, without the bar that separates the columns, cut at maxCell.
func cell(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '|':
			return '¦'
		case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp):
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maxCell {
		s = string(r[:maxCell-1]) + "…"
	}
	return s
}

func eventCount(n int) string {
	if n == 1 {
		return "1 event"
	}
	return strconv.Itoa(n) + " events"
}
