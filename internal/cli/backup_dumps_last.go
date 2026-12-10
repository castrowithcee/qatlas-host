package cli

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// BackupDumps reads the dumps of the service that has the stack, for the stack detail of the interface.
func (b *engineBackend) BackupDumps(ctx context.Context, stack string) (control.BackupDumpsLastResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.BackupDumpsLastResult, error) { return c.BackupDumps(ctx, stack) })
}

var _ tui.DumpsReader = (*engineBackend)(nil)

// showLastDumps lists how each stack of every deploy service has its data saved consistently and what the last run
// of the dumps did for it. It reads only, so it needs no root.
func showLastDumps(c *cobra.Command, program *cobracli.Program, state *notRunning) error {
	replies, err := askOverview[control.BackupDumpsLastResult](c, state, control.BackupDumpsLastCommand)
	if err != nil {
		return err
	}
	rows := []output.Row{}
	for _, r := range replies {
		finished := ""
		if !r.value.Finished.IsZero() {
			finished = r.value.Finished.UTC().Format(time.RFC3339)
		}
		for _, s := range r.value.Stacks {
			downtime := ""
			if s.DowntimeMillis > 0 {
				downtime = (time.Duration(s.DowntimeMillis) * time.Millisecond).String()
			}
			rows = append(rows, output.Row{"engine": r.target.id(), "stack": s.Stack, "way": s.Way, "databases": strings.Join(s.Kinds, ","),
				"state": s.State, "last_run": finished, "downtime": downtime, "error": s.Error})
		}
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
		Columns: []string{"engine", "stack", "way", "databases", "state", "last_run", "downtime", "error"}, Rows: rows})
}
