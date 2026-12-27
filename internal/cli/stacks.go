package cli

import (
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newStacksCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the stacks of the working copy with image versions and update mode",
		Long: "list reads the working copy of the bound stacks repository and lists each stack with the image\n" +
			"version variables of its compose files, their current values, its update mode (none without stack\n" +
			"settings), its ceiling (patch, minor or major, empty without settings) and its update trigger (window, interval or webhook), with the interval in seconds for\n" +
			"interval. A stack with a promote source (update.promote_source) shows it and, beside its own versions, the\n" +
			"versions the source runs, or that the source is missing or not proven (see 'qhost help promote'). Each\n" +
			"variable shows once, as VAR=a (web) / b (worker) when services give it different values. A\n" +
			"stack that cannot be read shows its problem and does not hide the others. The column findings counts the\n" +
			"errors and warnings of 'qhost stack check' for the stack, as the TUI counts them, without the findings of the engine; the column not_updated counts the images an update leaves alone ('qhost stack check <stack>' lists them), and the column patches the ones with a fixed tag that have a patch of the same release line available, or a newer image under their floating or incomplete tag, which qhost only reports. Run it\n" +
			"after 'qhost repo set'; it reads the working copy as it is and does not fetch. New stacks that a limit holds back are not listed; a note on standard error names them per source (see 'qhost stack held'). It runs without sudo for an administrator in the group qhost.\n\n" + wrapHelp(overviewEngineNote),
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			replies, err := askOverview[control.StacksResult](c, state, control.StacksListCommand)
			if err != nil {
				return err
			}
			var rows []output.Row
			promoted := promoteVersions(c.Context(), replies)
			for _, r := range replies {
				rows = append(rows, stackRows(r.target.id(), r.value.Stacks, promoted)...)
			}
			if rows == nil {
				rows = []output.Row{}
			}
			noteHeld(c)
			return output.Encode(c.OutOrStdout(), program.Format(),
				output.Collection{Columns: []string{"stack", "engine", "source", "state", "update", "ceiling", "trigger", "interval", "versions", "promote_source", "promote_versions", "findings", "not_updated", "patches", "error"}, Rows: rows})
		},
	}
}

// stackRows is one row per stack of the deploy service of the engine.
func stackRows(engine string, stacks []control.StackInfo, promoted map[engineStack]string) []output.Row {
	rows := make([]output.Row, 0, len(stacks))
	for _, s := range stacks {
		vals := make([]control.VarValue, len(s.Images))
		for i, img := range s.Images {
			vals[i] = control.VarValue{Var: img.Var, Service: img.Service, Value: img.Version}
		}
		versions := control.DistinctVars(vals)
		state := ""
		if s.Stopped != nil {
			state = "stopped since " + s.Stopped.Since.UTC().Format(time.RFC3339)
		} else if o := s.StoppedOutside; o != nil {
			state = outsideState(s.Name, o)
		}
		errText := s.Error
		if s.Collision != "" {
			errText = strings.Join(slices.DeleteFunc([]string{s.Error, "name-collision: " + s.Collision},
				func(p string) bool { return p == "" }), "; ")
		}
		row := output.Row{
			"stack": s.Name, "engine": engine, "source": s.Source, "state": state, "update": s.Update, "ceiling": s.Ceiling, "trigger": s.Trigger,
			"versions": strings.Join(versions, ", "), "findings": int64(s.Findings), "not_updated": int64(s.NotUpdated), "patches": int64(s.Patches), "error": errText,
		}
		if s.PromoteSource != "" {
			row["promote_source"], row["promote_versions"] = s.PromoteSource, promoted[engineStack{engine, s.Name}]
		}
		if s.Interval > 0 {
			row["interval"] = int64(s.Interval)
		}
		rows = append(rows, row)
	}
	return rows
}
