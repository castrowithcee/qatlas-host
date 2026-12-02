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

func newCheckCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "check [stack]...",
		Short: "Show per stack which functions work with its files, and why not",
		Long: "check reports per stack of the bound stacks repository's working copy whether deploy, update (with\n" +
			"its mode automatic, manual or none), rollback with data, backup and the redaction of secrets work\n" +
			"with the stack's files, why not, and what a person would change; then the findings about the files,\n" +
			"each with severity, cause and fix. Without an argument every stack is checked; several stacks must lie in one engine. With --output json\n" +
			"the answer is the whole report. Secret values are never shown or logged, only key names are read. It\n" +
			"reads the working copy as it is: it does not fetch and never changes a file. The exit code is 1 when\n" +
			"at least one finding is an error: a stack that cannot be deployed or a secret that would reach the\n" +
			"remote; 0 otherwise. Per stack one row shows the stored sizes (see 'qhost stack size') and warns when the\n" +
			"space for the next backup is low; that is a warning and changes no exit code. See 'qhost help stack-capabilities' for the functions and their conditions. It runs without sudo for an administrator in the group qhost.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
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
			if err := encodeCheck(c.OutOrStdout(), program.Format(), res, sizes); err != nil {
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
	addEngineFlag(cmd, &engine, optionalStackEngineUsage, stackEngineNote+" "+wholeEngineNote)
	return cmd
}

// encodeCheck writes the report: in JSON and TOON the result as it is, as text one row per function and per
// finding of each stack.
func encodeCheck(w io.Writer, format output.Format, res control.StacksCheckResult, sizes []control.StackSize) error {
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
			rows = append(rows, output.Row{"stack": st.Stack, "item": f.Function, "result": result, "reason": f.Reason, "action": f.Action})
		}
		for _, f := range st.Findings {
			rows = append(rows, output.Row{"stack": st.Stack, "item": f.Rule, "result": f.Severity, "reason": f.Cause, "action": f.Fix})
		}
		rows = append(rows, sizeCheckRows(sizes, st.Stack)...)
	}
	return output.Encode(w, format, output.Collection{Columns: []string{"stack", "item", "result", "reason", "action"}, Rows: rows})
}
