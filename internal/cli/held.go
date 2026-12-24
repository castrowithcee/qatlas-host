package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// decideHint names the commands that decide about stacks held back.
const decideHint = "look with 'qhost stack held', then let them in with 'sudo qhost stack admit' or raise the limit with 'sudo qhost stack limits set'"

// limitLabel names a limit for a person.
func limitLabel(name string) string {
	if name == control.StackLimitNew {
		return "new stacks at once"
	}
	return "stacks in total"
}

func newStackCount(n int) string {
	if n == 1 {
		return "1 new stack"
	}
	return fmt.Sprintf("%d new stacks", n)
}

// heldText tells of the stacks a source holds back: how many, since when and over which limits.
func heldText(h control.HeldInfo, limits *control.StackLimits) string {
	over := make([]string, len(h.Limits))
	for i, name := range h.Limits {
		value := name
		if limits != nil {
			n := limits.MaxStacks
			if name == control.StackLimitNew {
				n = limits.MaxNew
			}
			value = fmt.Sprintf("%s %d", name, n)
		}
		over[i] = fmt.Sprintf("the limit of %s (%s)", limitLabel(name), value)
	}
	return fmt.Sprintf("%s held back since %s by %s", newStackCount(h.Count), h.Since.UTC().Format(time.RFC3339), strings.Join(over, " and "))
}

// overNote names the limits that adding further stacks to the deploy service of the command goes over, empty when
// none. A service that cannot tell, such as an older one, gives no note: the action is allowed either way.
func overNote(ctx context.Context, adding int) string {
	if adding <= 0 {
		return ""
	}
	var res control.StackLimitsResult
	if err := callFor(ctx, peerLimit, targetOf(ctx).endpoint(), control.StackLimitsShowCommand,
		control.StackLimitsShowArgs{Adding: adding}, &res); err != nil || len(res.Over) == 0 {
		return ""
	}
	over := make([]string, len(res.Over))
	for i, o := range res.Over {
		over[i] = fmt.Sprintf("the limit of %s (%d, at most %d)", limitLabel(o.Limit), o.Count, o.Max)
	}
	return "This goes over " + strings.Join(over, " and ") + "; confirming allows it."
}

// questionWithOver puts the note about the limits before the question of an action that adds stacks. With --yes or
// without a terminal the question is never shown, so the note also goes to standard error.
func questionWithOver(c *cobra.Command, question string, adding int) string {
	note := overNote(c.Context(), adding)
	if note == "" {
		return question
	}
	if yes, _ := c.Flags().GetBool("yes"); yes || !stdinIsTerminal() {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), note)
	}
	return note + " " + question
}

// noteHeld says on standard error which sources hold new stacks back, which no list of stacks shows. A deploy
// service that cannot be asked is left to the command itself.
func noteHeld(c *cobra.Command) {
	targets, err := folders.engineTargets()
	if err != nil {
		return
	}
	if len(targets) == 0 {
		targets = []engineTarget{{}}
	}
	for _, r := range askEach[control.StatusResult](c.Context(), peerLimit, targets, control.StatusCommand, nil) {
		for _, src := range r.value.Engine.Sources {
			if src.Held != nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "note: source %s (%s, engine %s): %s; they are not listed here: %s\n",
					src.ID, plainText(src.Path), r.target.id(), heldText(*src.Held, r.value.Engine.Limits), decideHint)
			}
		}
	}
}

// isHeld tells whether the deploy service of the command holds the stack back; false when it cannot tell.
func isHeld(ctx context.Context, stack string) bool {
	var res control.HeldStacksResult
	if err := callFor(ctx, peerLimit, targetOf(ctx).endpoint(), control.HeldStacksCommand, nil, &res); err != nil {
		return false
	}
	return slices.ContainsFunc(res.Sources, func(src control.HeldSource) bool {
		return slices.ContainsFunc(src.Stacks, func(s control.HeldStack) bool { return s.Name == stack })
	})
}
