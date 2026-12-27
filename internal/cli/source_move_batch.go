package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/movebatch"
)

// moveBatchEntry is one project of the output of a move of several folders: the outcome with the details a
// single move reports.
type moveBatchEntry struct {
	movebatch.Result
	Target     string              `json:"target,omitempty"`
	Project    string              `json:"project,omitempty"`
	Location   string              `json:"location,omitempty"`
	FailedStep string              `json:"failed_step,omitempty"`
	Run        string              `json:"run,omitempty"`
	RunResult  string              `json:"run_result,omitempty"`
	Steps      []moveStep          `json:"steps,omitempty"`
	Rollback   []moveStep          `json:"rollback,omitempty"`
	Sizes      []control.StackSize `json:"sizes,omitempty"`
}

// moveBatch is a move of several folders into one source, one after the other.
type moveBatch struct {
	c       *cobra.Command
	state   *notRunning
	into    string
	fresh   control.SourceMoveResult // the preview taken right before the turn of the project
	entries map[string]*moveBatchEntry
	notRdy  []string // moved projects whose run ended not ready
}

// runSourceMoveBatch is runSourceMove for several folders: one source for all, one question, and no change to
// any folder before the question is answered. The preview of each project is taken again right before its turn.
func runSourceMoveBatch(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, state *notRunning, paths []string, into string, include []string) error {
	if err := checkBatchPaths(paths, include); err != nil {
		return err
	}
	into, err := routeSource(c, state, "", into)
	if err != nil {
		return err
	}
	var previews []control.SourceMoveResult
	for _, p := range paths {
		res, err := previewMove(c, state, p, into, nil)
		if err != nil {
			return err
		}
		previews = append(previews, res)
	}
	format := program.Format()
	yes, _ := c.Flags().GetBool("yes")
	if !yes && !stdinIsTerminal() {
		return output.Encode(c.OutOrStdout(), format, moveBatchPreview(format, previews))
	}
	if err := folders.requireRoot(); err != nil {
		return err
	}
	var blocked []string
	for _, res := range previews {
		if err := showMovePreview(c.ErrOrStderr(), format, yes, res); err != nil {
			return err
		}
		if len(res.Blocks) > 0 {
			blocked = append(blocked, res.Path+" ("+strings.Join(issueCodesOf(res.Blocks), ", ")+")")
		}
	}
	if len(blocked) > 0 {
		return usageFailure("the move is blocked for "+strings.Join(blocked, "; ")+"; nothing was changed",
			"Fix each block as 'qhost source move <folder> --into "+into+"' names it, or leave the folder out, then run the command again.")
	}
	return gate.Run(cobracli.Request{Question: questionWithOver(c, moveBatchQuestion(previews), len(previews))}, func() error {
		b := &moveBatch{c: c, state: state, into: into, entries: map[string]*moveBatchEntry{}}
		results := movebatch.Run(c.Context(), paths, b.recheck, b.move)
		return b.report(format, results)
	})
}

// checkBatchPaths refuses what cannot go with several folders: --include, relative paths and two folders that
// would end in the same target folder.
func checkBatchPaths(paths, include []string) error {
	if len(include) > 0 {
		return usageFailure("--include names a path below one folder, so it cannot be used with several folders",
			"Move the folder with --include on its own.")
	}
	targets := map[string]string{}
	for _, p := range paths {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return usageFailure("every folder must be an absolute and clean path", "Pass the absolute path of each folder.")
		}
		if other, dup := targets[filepath.Base(p)]; dup {
			return usageFailure(fmt.Sprintf("the folders %s and %s would move to the same target folder", other, p),
				"Move one of them on its own, or rename its folder first.")
		}
		targets[filepath.Base(p)] = p
	}
	return nil
}

// moveBatchQuestion is what the operator confirms: every project with its target, whether it is down meanwhile
// and the files that stay out of the commit.
func moveBatchQuestion(list []control.SourceMoveResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Move %d projects one after the other, commit and push each to the source, and deploy it there? "+
		"A failed project is taken back and the next one follows; the way back that does not finish stops the rest.\n", len(list))
	for _, res := range list {
		down := "no container is running"
		if len(res.Running) > 0 || slices.ContainsFunc(res.Warnings, func(w control.SourceMoveIssue) bool { return w.Code == control.MoveDowntime }) {
			down = "down while it moves"
		}
		fmt.Fprintf(&b, "  %s -> %s (%s)", res.Path, res.Target, down)
		if len(res.Excluded) > 0 {
			var left []string
			for _, e := range res.Excluded {
				left = append(left, e.Path)
			}
			b.WriteString("; left out: " + strings.Join(left, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// moveBatchPreview is the preview of every folder, for the run without a terminal and without --yes.
func moveBatchPreview(format output.Format, list []control.SourceMoveResult) output.Object {
	if structuredFormat(format) {
		type item struct {
			Path     string                      `json:"path"`
			Target   string                      `json:"target,omitempty"`
			Movable  bool                        `json:"movable"`
			Blocks   []control.SourceMoveIssue   `json:"blocks"`
			Warnings []control.SourceMoveIssue   `json:"warnings"`
			Files    []string                    `json:"planned_files"`
			Excluded []control.SourceExcluded    `json:"excluded"`
			Running  []control.SourceMoveRunning `json:"running"`
		}
		var items []item
		for _, r := range list {
			items = append(items, item{r.Path, r.Target, len(r.Blocks) == 0, nonNil(r.Blocks), nonNil(r.Warnings),
				nonNil(r.PlannedFiles), nonNil(r.Excluded), nonNil(r.Running)})
		}
		return output.Object{Fields: []output.Field{{Name: "into", Value: list[0].Into}, {Name: "projects", Value: structured(format, items)}}}
	}
	var f []output.Field
	for _, r := range list {
		f = append(f, moveTextFields(r)...)
	}
	return output.Object{Fields: f}
}

// recheck takes the preview again: a block that came up since the question was asked skips the project.
func (b *moveBatch) recheck(_ context.Context, path string) (string, error) {
	res, err := previewMove(b.c, b.state, path, b.into, nil)
	if err != nil {
		return "", err
	}
	if len(res.Blocks) > 0 {
		var reasons []string
		for _, bl := range res.Blocks {
			reasons = append(reasons, bl.Code+": "+bl.Reason)
		}
		return "blocked now: " + strings.Join(reasons, "; "), nil
	}
	b.fresh = res
	return "", nil
}

// move moves the project of the last recheck and notes how it ended.
func (b *moveBatch) move(_ context.Context, path string) movebatch.Result {
	e := &moveBatchEntry{}
	b.entries[path] = e
	m, err := attemptMove(b.c, b.state, b.fresh)
	if err != nil {
		return movebatch.Result{Outcome: movebatch.Skipped, Reason: failureText(err)}
	}
	e.Target, e.Project, e.FailedStep = m.target, m.project, m.failedStep
	e.Run, e.RunResult, e.Steps, e.Rollback = m.run.ID, m.run.Result, m.steps, m.back
	e.Location = m.target
	switch {
	case m.cause == nil:
		e.Sizes = measureStacks(m.ctx, b.c.ErrOrStderr(), m.project)
		if m.notReadyEnd() != nil {
			b.notRdy = append(b.notRdy, path)
			return movebatch.Result{Outcome: movebatch.Moved, Reason: "the run " + m.run.ID + " ended not ready"}
		}
		return movebatch.Result{Outcome: movebatch.Moved}
	case len(m.remaining) == 0:
		e.Location = m.path
		return movebatch.Result{Outcome: movebatch.RolledBack, Reason: fmt.Sprintf("failed at the %s step: %v", m.failedStep, m.cause)}
	}
	if !m.renamed {
		e.Location = m.path
	}
	return movebatch.Result{Outcome: movebatch.RollbackIncomplete, Remaining: m.remaining,
		Reason: fmt.Sprintf("failed at the %s step: %v; the folder is in %s", m.failedStep, m.cause, e.Location)}
}

// report prints one entry per folder and fails unless every project moved. A halt names what is left to do.
func (b *moveBatch) report(format output.Format, results []movebatch.Result) error {
	var entries []moveBatchEntry
	for _, r := range results {
		e := moveBatchEntry{}
		if p := b.entries[r.Path]; p != nil {
			e = *p
		}
		e.Result = r
		entries = append(entries, e)
	}
	obj := output.Object{Fields: []output.Field{{Name: "into", Value: b.into}, {Name: "summary", Value: movebatch.Summary(results)}}}
	if structuredFormat(format) {
		obj.Fields = append(obj.Fields, output.Field{Name: "projects", Value: structured(format, entries)})
	} else {
		for _, e := range entries {
			text := e.Path
			switch e.Outcome {
			case movebatch.Moved:
				text += " -> " + e.Target
			case movebatch.NotAttempted:
			default:
				text += ": " + e.Reason
			}
			obj.Fields = append(obj.Fields, output.Field{Name: e.Outcome, Value: text})
			for _, r := range e.Remaining {
				obj.Fields = append(obj.Fields, output.Field{Name: "remaining", Value: r})
			}
		}
	}
	if err := output.Encode(b.c.OutOrStdout(), format, obj); err != nil {
		return err
	}
	return b.failure(results)
}

func (b *moveBatch) failure(results []movebatch.Result) error {
	summary := movebatch.Summary(results)
	for _, r := range results {
		if r.Outcome == movebatch.RollbackIncomplete {
			return &cli.Failure{Code: output.CodeRuntime,
				Message:  fmt.Sprintf("the move of %s failed and its way back did not finish, so the rest was not attempted (%s)", r.Path, summary),
				NextStep: "Finish the way back by hand: " + strings.Join(r.Remaining, "; ") + "."}
		}
	}
	if movebatch.Count(results, movebatch.Moved) < len(results) {
		return &cli.Failure{Code: output.CodeRuntime, Message: "not every project moved (" + summary + ")",
			NextStep: "Fix the cause named for each project that did not move, then run the command for those folders again."}
	}
	if len(b.notRdy) > 0 {
		return notReadyFailure(b.state, "the projects moved, but the run of "+strings.Join(b.notRdy, ", ")+" ended not ready",
			"Watch the runs with 'qhost stack runs <stack>'.")
	}
	return nil
}
