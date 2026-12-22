package firstsetup

import (
	"fmt"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// String shows the action without its standard input, which can hold a password.
func (a Action) String() string {
	return fmt.Sprintf("%s %v (step %s, %d bytes of input)", a.ID, a.Args, a.Step, len(a.Secret))
}

// GoString keeps %#v from printing the standard input.
func (a Action) GoString() string { return a.String() }

// result is the result of an entry: the one decided on its own, else read from its steps.
func (b *fileBuilder) result(name string) EntryResult {
	if r, ok := b.results[name]; ok {
		return r
	}
	steps := b.declared[name]
	done := len(steps) > 0
	for _, st := range steps {
		if b.runs(st) {
			return EntryResult{Name: name, Status: EntryRuns}
		}
		done = done && b.s.Done(st)
	}
	if done {
		return EntryResult{Name: name, Status: EntryDone}
	}
	return EntryResult{Name: name, Status: EntrySkipped, Reason: "it asks for nothing the setup does here"}
}

// runs says a step has an action or is under way: a move of the port or a firewall that wait for their login.
func (b *fileBuilder) runs(st Step) bool {
	if slices.ContainsFunc(b.acts, func(a Action) bool { return a.Step == st }) {
		return true
	}
	return st == StepPort && (b.s.Port == PortTrial || b.s.Port == PortBoth) || st == StepFirewall && b.s.FirewallTrial != ""
}

// cut lists the actions up to the first one after which the caller has to wait for a login or a confirmation.
// What follows is planned again from the next reading of the host.
func (b *fileBuilder) cut() {
	if b.plan.NeedPassword {
		return
	}
	acts := b.acts
	switch {
	case b.s.Port == PortTrial:
		acts, b.plan.Wait = takeWhile(acts, func(a Action) bool { return slices.Contains(Required, a.Step) }), WaitPortLogin
	case b.s.FirewallTrial != "":
		acts, b.plan.Wait = takeWhile(acts, func(a Action) bool { return a.Step == StepPort || slices.Contains(Required, a.Step) }), WaitFirewall
	default:
		acts, b.plan.Wait = cutAfterRestart(acts)
	}
	b.plan.Actions = acts
	if b.plan.Wait != WaitNone {
		b.plan.Areas = nil
	}
}

// cutAfterRestart ends the list at ssh.port and at firewall.enable: each ends in a wait for a login or a confirmation.
func cutAfterRestart(acts []Action) ([]Action, Wait) {
	for i, a := range acts {
		switch a.ID {
		case hostchange.ActionSSHPort:
			return acts[:i+1], WaitPortLogin
		case hostchange.ActionFirewallEnable:
			return acts[:i+1], WaitFirewall
		}
	}
	return acts, WaitNone
}

func takeWhile(acts []Action, keep func(Action) bool) []Action {
	i := slices.IndexFunc(acts, func(a Action) bool { return !keep(a) })
	if i < 0 {
		return acts
	}
	return acts[:i]
}

// openSteps adds each step that is still open on the host and that the file does not settle.
func (b *fileBuilder) openSteps() {
	for _, st := range slices.Concat(Required, Optional) {
		// The restore from a backup is an offer, nothing a setup lacks.
		if b.s.Done(st) || b.covered[st] || st == StepRestore {
			continue
		}
		reason := b.reasons[st]
		switch r, bad := b.results[stepEntries[st]]; {
		case reason != "":
		case bad && r.Status == EntryNoFit:
			reason = "the entry does not fit"
		default:
			reason = "nothing asks for this step"
		}
		b.plan.Open = append(b.plan.Open, OpenPoint{Step: st, Reason: reason, Way: stepWays[st]})
	}
}

// openEntries adds an entry that does not fit and has no open step to show it, such as an unknown entry.
func (b *fileBuilder) openEntries() {
	for _, name := range slices.Sorted(maps.Keys(b.results)) {
		r := b.results[name]
		shown := slices.ContainsFunc(b.plan.Open, func(o OpenPoint) bool { return o.Step != "" && stepEntries[o.Step] == name })
		if r.Status == EntryNoFit && !shown {
			b.openEntry(name, r.Reason, "")
		}
	}
}
