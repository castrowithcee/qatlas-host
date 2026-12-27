package notifier

import (
	"fmt"
	"strings"
)

// HeldLimit is a limit for stacks that new stacks go over, with the value it is set to.
type HeldLimit struct {
	Name string `json:"name"`
	Max  int    `json:"max"`
}

// HeldNotice describes the new stacks of one source that a limit holds back, for EventStacksHeld.
type HeldNotice struct {
	Source string      `json:"source"`
	Count  int         `json:"count"`
	Limits []HeldLimit `json:"limits"`
}

// stacksHeldMessage writes the notification of new stacks held back. It comes once for each incident and leads to
// the decision in Qatlas Host, with the command line as a second way.
func stacksHeldMessage(ev Event) (string, []string) {
	h := ev.Held
	if h == nil {
		h = &HeldNotice{}
	}
	stacks, start := fmt.Sprintf("%d new stacks", h.Count), "None of them starts"
	if h.Count == 1 {
		stacks, start = "1 new stack", "It does not start"
	}
	subject := stacks + " held back"
	over := make([]string, len(h.Limits))
	for i, l := range h.Limits {
		what := "stacks in total"
		if l.Name == "max-new" {
			what = "new stacks at once"
		}
		over[i] = fmt.Sprintf("the limit of %d %s (%s)", l.Max, what, l.Name)
	}
	source := h.Source
	if ev.Instance != "" {
		source += " (rootless engine of " + ev.Instance + ")"
	}
	return subject, []string{
		stacks + " of " + source + " would go over " + strings.Join(over, " and ") + ". " + start + " until a person decides; known stacks run as before.",
		"To decide, open Qatlas Host and its stacks: let the held back stacks start once, raise the limit or leave it as it is.",
		"On the command line: qhost stack held",
	}
}
