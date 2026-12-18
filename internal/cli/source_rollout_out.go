package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
)

// The results of one group of a rollout, from best to worst; a group takes the worst result of its stacks.
const (
	rolloutSucceeded      = "succeeded"
	rolloutNoRun          = "committed, no run"
	rolloutRolledBack     = "rolled back"
	rolloutNotReady       = "not ready"
	rolloutFailed         = "failed"
	rolloutRollbackFailed = "rollback failed"
	rolloutUnknown        = "unknown"
	rolloutInterrupted    = "interrupted"
	rolloutNotStarted     = "not started"
)

// rolloutRanks orders the results for the group result; not started is no result of a stack.
var rolloutRanks = []string{rolloutSucceeded, rolloutNoRun, rolloutRolledBack, rolloutNotReady, rolloutFailed,
	rolloutRollbackFailed, rolloutUnknown, rolloutInterrupted}

// The states of a progress line.
const (
	rolloutChecking   = "checking"
	rolloutCommitting = "committing"
	rolloutRunning    = "running"
	rolloutDone       = "done"
)

// rolloutRun is what became of the run of one stack of a group at its commit. Run is empty when none was seen.
type rolloutRun struct {
	Stack  string `json:"stack"`
	Run    string `json:"run,omitempty"`
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

// rolloutGroup is the outcome of one group, in the order the command line named them.
type rolloutGroup struct {
	Index  int          `json:"index"`
	Folder string       `json:"folder"`
	ID     string       `json:"id"`
	Engine string       `json:"engine"`
	Stacks []string     `json:"stacks"`
	Files  []string     `json:"files"`
	Commit string       `json:"commit,omitempty"`
	Result string       `json:"result"`
	Reason string       `json:"reason,omitempty"`
	Runs   []rolloutRun `json:"runs"`
}

// rolloutProgress is one line of the progress on standard error. Run is the run just seen for Stack.
type rolloutProgress struct {
	Index  int    `json:"index"`
	State  string `json:"state"`
	Folder string `json:"folder,omitempty"`
	Stacks string `json:"stacks,omitempty"`
	Stack  string `json:"stack,omitempty"`
	Commit string `json:"commit,omitempty"`
	Run    string `json:"run,omitempty"`
	Result string `json:"result,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// progressWriter writes one line per change to w: JSON when asJSON is set, else a short text.
func progressWriter(w io.Writer, asJSON bool, total int) func(rolloutProgress) {
	return func(p rolloutProgress) {
		if asJSON {
			raw, _ := json.Marshal(p)
			_, _ = fmt.Fprintln(w, string(raw))
			return
		}
		line := fmt.Sprintf("[%d/%d] %s", p.Index+1, total, p.State)
		for _, part := range []string{p.Folder, p.Stacks, p.Stack, short(p.Commit), p.Run, p.Result, p.Reason} {
			if part != "" {
				line += " " + part
			}
		}
		_, _ = fmt.Fprintln(w, line)
	}
}

func short(commit string) string { return commit[:min(len(commit), maxShownCommit)] }

// worse reports whether result ranks above the current one.
func worse(result, than string) bool {
	rank := func(r string) int {
		for i, known := range rolloutRanks {
			if r == known {
				return i
			}
		}
		return len(rolloutRanks)
	}
	return rank(result) > rank(than)
}

// rolloutResult is the output of the command: every group, also those that did not run.
func rolloutResult(format output.Format, groups []rolloutGroup) output.Object {
	if structuredFormat(format) {
		return output.Object{Fields: []output.Field{{Name: "groups", Value: structured(format, groups)}}}
	}
	var out []output.Field
	add := func(name string, value any) { out = append(out, output.Field{Name: name, Value: value}) }
	for i, g := range groups {
		p := fmt.Sprintf("group.%d.", i+1)
		add(p+"folder", g.Folder)
		add(p+"engine", g.Engine)
		add(p+"stacks", strings.Join(g.Stacks, ", "))
		if g.Commit != "" {
			add(p+"commit", g.Commit)
		}
		add(p+"result", g.Result)
		if g.Reason != "" {
			add(p+"reason", g.Reason)
		}
		for _, r := range g.Runs {
			q := p + "run." + r.Stack + "."
			add(q+"result", r.Result)
			if r.Run != "" {
				add(q+"id", r.Run)
			}
			if r.Reason != "" {
				add(q+"reason", r.Reason)
			}
		}
	}
	return output.Object{Fields: out}
}
