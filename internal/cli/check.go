package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const checkLong = "check reports per stack of the bound stacks repository's working copy whether deploy, update (with\n" +
	"its mode automatic, manual or none), rollback with data, backup and the redaction of secrets work\n" +
	"with the stack's files, why not, and what a person would change; then the findings about the files,\n" +
	"each with severity, cause and fix. The column not_updated of the row update counts the images an update leaves alone;\n" +
	"with named stacks each of them has a row not-updated with its kind, reason and fix, and the JSON answer lists all of them without a cut-off. Without an argument every stack is checked; several stacks must lie in one engine. With --output json\n" +
	"the answer is the whole report. Secret values are never shown or logged, only key names are read. It\n" +
	"reads the working copy as it is: it does not fetch and never changes a file. The exit code is 1 when\n" +
	"at least one finding is an error: a stack that cannot be deployed or a secret that would reach the\n" +
	"remote; 0 otherwise. Per stack one row shows the stored sizes (see 'qhost stack size') and warns when the\n" +
	"space for the next backup is low; that is a warning and changes no exit code. A finding with the severity hint, such as a stack with a\n" +
	"port and no check of what the application answers, is a suggestion: it is no error or warning and is not counted. See 'qhost help stack-capabilities' for the functions and their conditions.\n\n" +
	"With --suggest and one stack the command proposes the HTTP check (check.http) for a stack without one: the service of the image with a\n" +
	"version variable or, without a single choice, each service with a port, with the port from expose or ports of the compose files, else from\n" +
	"the image as the running container reports it (a rootless engine needs a published port), and the path, status and texts from a list of\n" +
	"verified images; an image not on the list gets only the path / with status 200, marked weak, which shows that something answers and not\n" +
	"that the application is ready. Nothing is stored: the suggestion applies only once you save it as a stack setting. With --probe each\n" +
	"suggestion is also requested once at the running container of the stack, never at another address, and the status and whether the\n" +
	"texts were found are shown, never the content. Without --probe the command makes no request. It runs without sudo for an administrator in the group qhost."

func newCheckCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	var sg checkSuggestFlags
	cmd := &cobra.Command{
		Use:   "check [stack]... | --suggest <stack> [--probe]",
		Short: "Show per stack which functions work with its files, and why not",
		Long:  checkLong,
		Args:  cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if err := probeUsage(sg, args); err != nil {
				return err
			}
			stacks := args
			if len(args) > 0 {
				if err := routeStacks(c, state, engine, args...); err != nil {
					return err
				}
			} else {
				if err := routeInstance(c, engine); err != nil {
					return err
				}
				stacks = []string{""} // the whole engine in one call
			}
			if sg.suggest {
				return runCheckSuggest(c, program, state, args[0], sg)
			}
			// The service checks one stack or all, so the client asks once per named stack and joins the reports.
			var res control.StacksCheckResult
			var sizes []control.StackSize
			for _, s := range stacks {
				var one control.StacksCheckResult
				if err := credentialCall(c, state, control.StacksCheckCommand, control.StacksCheckArgs{Stack: s}, &one); err != nil {
					return err
				}
				if res.Dir == "" {
					res.Dir = one.Dir
				}
				res.Stacks = append(res.Stacks, one.Stacks...)
				res.Errors += one.Errors
				res.Warnings += one.Warnings
				res.NotChecked = append(res.NotChecked, one.NotChecked...)
				sizes = append(sizes, checkSizes(c, s)...)
			}
			if err := encodeCheck(c.OutOrStdout(), program.Format(), res, sizes, len(args) > 0); err != nil {
				return err
			}
			if res.Errors > 0 {
				return &cli.Failure{Code: output.CodeConfigInvalid,
					Message:  fmt.Sprintf("%d error(s) and %d warning(s) found in %d stack(s)", res.Errors, res.Warnings, len(res.Stacks)),
					NextStep: "Apply the fix of each error finding and run the command again."}
			}
			return nil
		},
	}
	addCheckSuggestFlags(cmd, &sg)
	addEngineFlag(cmd, &engine, optionalStackEngineUsage, stackEngineNote+" "+wholeEngineNote)
	return cmd
}

// encodeCheck writes the report: in JSON and TOON the result as it is, as text one row per function and per
// finding of each stack. The column not_updated counts the images an update leaves alone; with named stacks
// (detail) each of them also gets a row.
func encodeCheck(w io.Writer, format output.Format, res control.StacksCheckResult, sizes []control.StackSize, detail bool) error {
	if format == output.FormatJSON || format == output.FormatTOON {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "dir", Value: res.Dir},
			{Name: "stacks", Value: structured(format, res.Stacks)},
			{Name: "errors", Value: res.Errors},
			{Name: "warnings", Value: res.Warnings},
			{Name: "sizes", Value: structured(format, nonNil(sizes))},
		}})
	}
	var rows []output.Row
	for _, st := range res.Stacks {
		for _, f := range st.Functions {
			result := "no"
			if f.Works {
				result = "yes"
			}
			if f.Mode != "" {
				result += ", " + f.Mode
			}
			row := output.Row{"stack": st.Stack, "item": f.Function, "result": result, "reason": f.Reason, "action": f.Action}
			if f.Function == "update" {
				row["not_updated"] = int64(len(f.NotUpdated))
			}
			rows = append(rows, row)
			for _, n := range f.NotUpdated {
				if !detail {
					break
				}
				rows = append(rows, output.Row{"stack": st.Stack, "item": "not-updated", "result": n.Kind,
					"reason": "service " + n.Service + ", image " + n.Image + ": " + n.Reason, "action": n.Fix})
			}
		}
		for _, f := range st.Findings {
			rows = append(rows, output.Row{"stack": st.Stack, "item": f.Rule, "result": f.Severity, "reason": f.Cause, "action": f.Fix})
		}
		rows = append(rows, sizeCheckRows(sizes, st.Stack)...)
	}
	return output.Encode(w, format, output.Collection{Columns: []string{"stack", "item", "result", "reason", "action", "not_updated"}, Rows: rows})
}
