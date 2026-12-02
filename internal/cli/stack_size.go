package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newSizeCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	var measure bool
	cmd := &cobra.Command{
		Use:   "size [stack] [--measure]",
		Short: "Show the sizes of the data, volumes and images of a stack and the space for its backup",
		Long: "size shows the last measurement of one stack or, without an argument, of every stack: the size of data/,\n" +
			"of each named volume and of each image, the sum of the images (layers that images share count once\n" +
			"per image), the size of the last backup, the size the next backup is expected to have and where that\n" +
			"comes from, the space free where backups are kept, and when it was measured. 'at least' marks a part\n" +
			"whose measurement ended early. A line warns when the free space is below the expected backup; nothing\n" +
			"is blocked. With --measure the stack is measured now, which can take a while; the stack is then\n" +
			"required. The service also measures at the first deploy, before a backup and every six hours. With\n" +
			"--output json the sizes are raw numbers in bytes. It runs without sudo for an administrator in the\n" +
			"group qhost. See 'qhost help backups'.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 || (measure && len(args) != 1) {
				return usageFailure("size takes at most one argument, the name of a stack, and --measure needs it",
					"Run 'qhost stack size [stack]' or 'qhost stack size <stack> --measure'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			req := control.StackSizeArgs{}
			if len(args) == 1 {
				req.Stack = args[0]
				if err := routeStacks(c, state, engine, req.Stack); err != nil {
					return err
				}
			} else if err := routeInstance(c, engine); err != nil {
				return err
			}
			command, limit := control.StackSizeGetCommand, remoteCallLimit
			if measure {
				command, limit = control.StackSizeMeasureCommand, control.StackSizeTimeout
			}
			var res control.StackSizeResult
			if err := remoteCall(c, state, limit, command, req, &res); err != nil {
				return err
			}
			return encodeSizes(c, program.Format(), req.Stack, res)
		},
	}
	cmd.Flags().BoolVar(&measure, "measure", false, "measure the stack now instead of showing the stored measurement")
	addEngineFlag(cmd, &engine, optionalStackEngineUsage, stackEngineNote+" "+wholeEngineNote)
	return cmd
}

// encodeSizes writes the sizes: raw in JSON and TOON, as text one row per part. A warning line per stack with
// little space and a hint for a stack that was never measured go to the error stream.
func encodeSizes(c *cobra.Command, format output.Format, stack string, res control.StackSizeResult) error {
	w := c.ErrOrStderr()
	for _, s := range res.Sizes {
		if text := sizeLow(s); text != "" {
			_, _ = fmt.Fprintln(w, "warning: "+text)
		}
	}
	if len(res.Sizes) == 0 && stack != "" {
		_, _ = fmt.Fprintf(w, "no measurement of stack %s is stored yet. Run 'qhost stack size %s --measure'.\n", stack, stack)
	}
	if structuredFormat(format) {
		return output.Encode(c.OutOrStdout(), format, output.Object{Fields: sizeFields(format, res.Sizes)})
	}
	var rows []output.Row
	for _, s := range res.Sizes {
		rows = append(rows, sizeRows(s)...)
	}
	return output.Encode(c.OutOrStdout(), format, output.Collection{Columns: []string{"stack", "item", "size", "note"}, Rows: rows})
}
