// Package movebatch works through several project moves one after the other: it looks at each project again
// right before its turn, skips one that is blocked now, goes on after a move that was taken back completely and
// stops after one whose way back did not finish. It knows nothing of how a move is made.
package movebatch

import (
	"context"
	"strconv"
	"strings"
)

// The outcome of one project.
const (
	Moved              = "moved"
	RolledBack         = "rolled-back"
	Skipped            = "skipped"
	NotAttempted       = "not-attempted"
	RollbackIncomplete = "rollback-incomplete"
)

// Result is what happened to one project. Reason says why it was skipped, why it was taken back, or, for a
// project that stays moved, what to look at; Remaining is what is left to do by hand after an incomplete way back.
type Result struct {
	Path      string   `json:"path"`
	Outcome   string   `json:"outcome"`
	Reason    string   `json:"reason,omitempty"`
	Remaining []string `json:"remaining,omitempty"`
}

// Recheck looks at a project again right before its turn. A non-empty reason skips the project; an error does too.
type Recheck func(ctx context.Context, path string) (reason string, err error)

// Move moves one project, takes back what it did when a step fails, and says how it ended.
type Move func(ctx context.Context, path string) Result

// Run works through paths in their order and returns one Result per path, in the same order. When ctx ends or a
// way back is incomplete, the rest is not attempted.
func Run(ctx context.Context, paths []string, recheck Recheck, move Move) []Result {
	out := make([]Result, 0, len(paths))
	stopped := false
	for _, p := range paths {
		if stopped || ctx.Err() != nil {
			out = append(out, Result{Path: p, Outcome: NotAttempted})
			stopped = true
			continue
		}
		if reason, err := recheck(ctx, p); err != nil || reason != "" {
			if err != nil {
				reason = err.Error()
			}
			out = append(out, Result{Path: p, Outcome: Skipped, Reason: reason})
			continue
		}
		res := move(ctx, p)
		res.Path = p
		out = append(out, res)
		stopped = res.Outcome == RollbackIncomplete
	}
	return out
}

// Count says how many results have the outcome.
func Count(list []Result, outcome string) int {
	n := 0
	for _, r := range list {
		if r.Outcome == outcome {
			n++
		}
	}
	return n
}

// Summary is one line over the results, such as "2 moved, 1 rolled-back".
func Summary(list []Result) string {
	var parts []string
	for _, o := range []string{Moved, RolledBack, RollbackIncomplete, Skipped, NotAttempted} {
		if n := Count(list, o); n > 0 {
			parts = append(parts, strconv.Itoa(n)+" "+o)
		}
	}
	return strings.Join(parts, ", ")
}
