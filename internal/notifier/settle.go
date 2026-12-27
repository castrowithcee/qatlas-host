package notifier

import (
	"slices"
	"strings"
)

// Subject is what an event is about: Area names its kind, such as a stack or a container, and Name tells it
// apart within the area. An area of the host that reports its own things sets it; an event of a stack without
// one is about its stack, or its container for a container event.
type Subject struct {
	Area string
	Name string
}

func (s Subject) String() string { return s.Area + " " + s.Name }

// subjectOf is the subject of ev: its own, or the one its stack, container and engine name.
func subjectOf(ev Event) Subject {
	if ev.Subject != (Subject{}) {
		return ev.Subject
	}
	switch ev.Type {
	case EventStacksHeld:
		if ev.Held != nil {
			return Subject{Area: "source", Name: ev.Held.Source}
		}
	case EventRebootRequired:
		return Subject{Area: "host", Name: "restart"}
	case EventChangeTakenBack:
		return Subject{Area: "host", Name: "change " + ev.JournalID}
	case EventStationAction:
		// No event settles it, so every action stays in the digest.
		return Subject{Area: "service", Name: ev.Unit}
	case EventProposalSubmitted:
		// No event settles it, so every proposal stays in the digest.
		return proposalSubject(ev)
	case EventSecurityAlert, EventSecurityFinding:
		if ev.Issue != nil {
			return Subject{Area: "security", Name: ev.Issue.Subject}
		}
		return Subject{Area: "security", Name: "finding"}
	case EventContainerFailed, EventRecovered, EventRecoveryFailed, EventResourceLimitNear, EventRecurringFailure:
		return Subject{Area: strings.ToLower(noun(ev.Kind)), Name: strings.TrimPrefix(ev.Container+" of stack "+originStack(ev), " ")}
	}
	return Subject{Area: "stack", Name: originStack(ev)}
}

// settles is the table of resolution: an event of a key type settles the earlier events of the listed types
// for the same subject, since the state they reported is over.
var settles = map[string][]string{
	EventReady:     {EventNotReady},
	EventRecovered: {EventContainerFailed},
	// A resolved resource ends the warning and the critical message of its subject.
	EventResourceResolved: {EventResourceWarning, EventResourceCritical},
}

// settled marks the events of a collection that drop out: an event that settles at least one earlier event
// drops out with all of them, so only what still stands at the end is reported. An event of a run reports a
// result rather than a state change and never drops out.
func settled(evs []Event) []bool {
	out := make([]bool, len(evs))
	subjects := make([]Subject, len(evs))
	for i, ev := range evs {
		subjects[i] = subjectOf(ev)
		types := settles[ev.Type]
		if len(types) == 0 {
			continue
		}
		for j, e := range evs[:i] {
			if !out[j] && e.Run == "" && slices.Contains(types, e.Type) && subjects[j] == subjects[i] {
				out[i], out[j] = true, true
			}
		}
	}
	return out
}
