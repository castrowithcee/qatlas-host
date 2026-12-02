package cli

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// checkSuggestFlags are the values of the flags of 'stack check --suggest'.
type checkSuggestFlags struct{ suggest, probe bool }

func addCheckSuggestFlags(cmd *cobra.Command, f *checkSuggestFlags) {
	cmd.Flags().BoolVar(&f.suggest, "suggest", false, "suggest an HTTP check for one stack: service, port, path and texts")
	cmd.Flags().BoolVar(&f.probe, "probe", false, "with --suggest: also request each suggestion once at the container and show the status and whether the texts were found")
}

// probeUsage refuses --probe without --suggest and --suggest without exactly one stack.
func probeUsage(f checkSuggestFlags, args []string) error {
	switch {
	case f.probe && !f.suggest:
		return usageFailure("--probe needs --suggest", "Run 'qhost stack check --suggest <stack> --probe'.")
	case f.suggest && len(args) != 1:
		return usageFailure("--suggest needs exactly one stack", "Run 'qhost stack check --suggest <stack>'.")
	}
	return nil
}

var checkSuggestColumns = []string{"stack", "service", "port", "port_source", "path", "status", "contains", "excludes", "weak",
	"probe_status", "probe_matches", "contains_found", "excludes_found", "failure", "note"}

func runCheckSuggest(c *cobra.Command, program *cobracli.Program, state *notRunning, stack string, f checkSuggestFlags) error {
	var res control.CheckSuggestResult
	a := control.CheckSuggestArgs{Stack: stack, Probe: f.probe}
	if err := remoteCall(c, state, control.CheckSuggestTimeout+client.CallTimeout, control.CheckSuggestCommand, a, &res); err != nil {
		return err
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: checkSuggestColumns, Rows: checkSuggestRows(res)})
}

// checkSuggestRows makes one row per suggestion, or one row with the note when there is none. The texts come
// from stack files and the service has made them printable; nothing of an answer of the application is in them.
func checkSuggestRows(res control.CheckSuggestResult) []output.Row {
	if len(res.Suggestions) == 0 {
		note := res.Reason
		if res.Existing {
			note = "the stack already has an HTTP check"
		}
		return []output.Row{{"stack": res.Stack, "note": note}}
	}
	rows := make([]output.Row, 0, len(res.Suggestions))
	for _, s := range res.Suggestions {
		row := output.Row{"stack": res.Stack, "service": s.Service, "port": strconv.Itoa(s.Port), "port_source": s.PortSource, "path": s.Path,
			"status": strconv.Itoa(s.Status), "contains": s.Contains, "excludes": s.Excludes, "weak": strconv.FormatBool(s.Weak)}
		switch {
		case res.Choose:
			row["note"] = "choose one service"
		case s.Weak:
			row["note"] = "weak: no checked entry for this image, only shows that something answers"
		}
		if p := s.Probe; p != nil {
			row["probe_status"], row["probe_matches"], row["failure"] = strconv.Itoa(p.Status), strconv.FormatBool(p.Matches), p.Failure
			if p.ContainsFound != nil {
				row["contains_found"] = strconv.FormatBool(*p.ContainsFound)
			}
			if p.ExcludesFound != nil {
				row["excludes_found"] = strconv.FormatBool(*p.ExcludesFound)
			}
		}
		rows = append(rows, row)
	}
	return rows
}
