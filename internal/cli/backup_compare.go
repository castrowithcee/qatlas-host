package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// compareRecord reads a snapshot and compareHere describes this server; tests replace both.
var (
	compareRecord = hostchange.ReadSnapshotRecord
	compareHere   = func(ctx context.Context) hostdescription.Description {
		return describeHost(backuprun.NewSettings()).CollectCurrent(ctx)
	}
)

const backupCompareLong = "compare shows how a snapshot of a backup target fits this server, before a restore or a move, and changes\n" +
	"nothing. It reads the description of the old host in the snapshot (see 'qhost backup describe') and compares what the\n" +
	"host actually needed, the peak of memory and CPU over the last 30 days and the size of its data, with what this\n" +
	"server has, not the size of the old server: a smaller server is often enough. It also compares the architecture,\n" +
	"CPU features, GPUs, distribution and version, Docker engines, account and group numbers and ports.\n\n" +
	"Each finding is one sentence with its level and what you can do. possible-conflict means something may not work on this\n" +
	"server, info is worth knowing. No finding stops a restore. What fits is listed as short lines, and the plan names for\n" +
	"each part of the host what a restore does (take, merge, recreate or skip), why, and whether it is chosen. A part that\n" +
	"cannot work on this server, such as the packages of another distribution, is not chosen and says why.\n\n" +
	"The description comes from a backup and counts as foreign input: it is checked strictly, bounded in size and shown\n" +
	"masked. A snapshot without one, made by an earlier release, or with one that is damaged, too large or newer, is\n" +
	"compared with what the snapshot itself shows, and a sentence says what is missing. It reads the repository with the key\n" +
	"of the target, so it needs root; an agent cannot run it."

func newBackupCompareCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "compare <target> <snapshot>",
		Short: "Compare a snapshot with this server and show the plan of a restore, changing nothing (needs root)",
		Long:  backupCompareLong,
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup compare"); err != nil {
				return err
			}
			rec, err := compareRecord(c.Context(), args[0], args[1])
			var arg *hostchange.ArgumentError
			tooLarge := errors.Is(err, hostchange.ErrSourceTooLarge)
			switch {
			case errors.As(err, &arg):
				return usageFailure(arg.Error(), "Find the target with 'qhost backup target list' and the snapshot with 'qhost backup snapshots'.")
			case err != nil && !tooLarge:
				return &cli.Failure{Code: output.CodeRuntime, Message: "the snapshot could not be read: " + err.Error(), Cause: err,
					NextStep: "Check the target with 'sudo qhost backup target check', then run the command again."}
			}
			in := backupcompare.NewInput(backupcompare.Record(rec), compareHere(c.Context()))
			if tooLarge {
				// A file beyond the limit of a read is no description; what else the snapshot shows is not read then.
				in = backupcompare.Input{Here: in.Here, Problem: backupcompare.ErrTooLarge}
			}
			report := backupcompare.Compare(in)
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: compareColumns, Rows: compareRows(report)})
		},
	}
}

// id is the rule of a finding or the ID of a plan part and values, a JSON list, fill the text of a rule, so a screen can
// word them in another language.
var compareColumns = []string{"kind", "topic", "status", "selected", "text", "advice", "id", "values"}

func compareValues(v []string) string {
	if len(v) == 0 {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func compareYesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// compareRows flattens the report into one table: a summary row, the findings, what fits and the plan.
func compareRows(r backupcompare.Report) []output.Row {
	summary, id := fmt.Sprintf("possible conflicts: %d, notes: %d, origin: %s", r.Conflicts(), len(r.Findings)-r.Conflicts(), r.Origin), ""
	if !r.Described {
		summary, id = r.Missing, "missing"
	}
	rows := []output.Row{{"kind": "summary", "topic": "", "status": string(r.Origin), "selected": "", "text": summary, "advice": "", "id": id}}
	for _, f := range r.Findings {
		rows = append(rows, output.Row{"kind": "finding", "topic": f.Topic, "status": string(f.Level), "selected": "", "text": f.Text, "advice": f.Advice, "id": f.Rule, "values": compareValues(f.Values)})
	}
	for _, f := range r.Fits {
		rows = append(rows, output.Row{"kind": "fit", "topic": "", "status": "fits", "selected": "", "text": f, "advice": ""})
	}
	for _, p := range r.Plan {
		status := string(p.Action)
		if !p.Selectable {
			status += " (fixed)"
		}
		rows = append(rows, output.Row{"kind": "plan", "topic": p.Name, "status": status, "selected": compareYesNo(p.Selected), "text": p.Reason, "advice": "", "id": p.ID})
	}
	return rows
}
