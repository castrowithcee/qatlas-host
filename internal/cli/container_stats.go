package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const defaultStatsSince = "7d"

func newContainerStats(program *cobracli.Program, state *notRunning) *cobra.Command {
	var since, engine string
	cmd := &cobra.Command{
		Use:   "stats <stack> [--since <duration>]",
		Short: "Show the highest and typical CPU, memory and processes of the containers of a stack over a period",
		Long: "stats shows, for each container of a stack, memory, CPU and processes over the last --since (default " + defaultStatsSince + ",\n" +
			"from 1h to 1825d, as 36h or 7d): the peak (the highest reading), p95 (95 of 100 readings were not higher,\n" +
			"so it shows what is typical when a rare spike is left out), the limit and the use, which is the peak in\n" +
			"percent of the limit. Limit and use are '-' without a limit. Memory is without the page cache, CPU is in\n" +
			"percent of one core (100 is one core, 250 is two and a half). A last column counts what the limits did:\n" +
			"memory limit reached and processes killed, processes refused by the limit and the share of CPU periods in\n" +
			"which the CPU limit made the container wait. The last rows are the whole stack: the containers are added\n" +
			"at each point in time, so it is not the sum of the single peaks. A container that no longer exists stays\n" +
			"listed with its history.\n\n" +
			"The deploy service reads the containers every minute and keeps the minutes for 48 hours and one value per\n" +
			"hour after that (see 'qhost container metrics-settings'). A period that reaches into the hours shows the\n" +
			"stack as an upper bound, and the command says from when the data really exists. Without data it says why.\n" +
			"With --output json the values are raw: bytes, percent, counts. It changes nothing and needs no sudo for\n" +
			"an administrator in the group qhost. See 'qhost help containers'.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("stats takes one argument, the name of a stack", "Run 'qhost container stats <stack>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			d, err := control.ParseRetention(since)
			if err != nil {
				return usageFailure("--since: "+err.Error(), "Give a duration such as 36h or 7d.")
			}
			if secs := int64(d / time.Second); secs < control.ContainerStatsMinSeconds || secs > control.ContainerStatsMaxSeconds {
				return usageFailure("--since must be from 1h to 1825d", "Give a duration such as 36h or 7d.")
			}
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			var res control.ContainerStatsResult
			req := control.ContainerStatsArgs{Stack: args[0], Seconds: int64(d / time.Second)}
			if err := remoteCall(c, state, remoteCallLimit, control.ContainerStatsCommand, req, &res); err != nil {
				return err
			}
			return encodeContainerStats(c, program.Format(), res)
		},
	}
	cmd.Flags().StringVar(&since, "since", defaultStatsSince, "period back from now, 1h to 1825d")
	addEngineFlag(cmd, &engine, stackEngineUsage, "Every deploy service keeps the history of the containers of its own stacks. "+stackEngineNote)
	return cmd
}

func encodeContainerStats(c *cobra.Command, format output.Format, res control.ContainerStatsResult) error {
	w := c.ErrOrStderr()
	if len(res.Containers) == 0 {
		_, _ = fmt.Fprintf(w, "no readings of stack %s in this period. The deploy service reads the running containers every minute, "+
			"on cgroup v2 only, and a stack that has not run for the whole retention has none left.\n", res.Stack)
	}
	if structuredFormat(format) {
		fields := []output.Field{{Name: "stack", Value: res.Stack}, {Name: "from", Value: res.From.UTC().Format(time.RFC3339)},
			{Name: "to", Value: res.To.UTC().Format(time.RFC3339)}}
		if res.Oldest != nil {
			fields = append(fields, output.Field{Name: "oldest", Value: res.Oldest.UTC().Format(time.RFC3339)})
		}
		if res.UpperBound {
			fields = append(fields, output.Field{Name: "upper_bound", Value: true})
		}
		fields = append(fields, output.Field{Name: "containers", Value: structured(format, res.Containers)})
		if res.Total != nil {
			fields = append(fields, output.Field{Name: "total", Value: structured(format, res.Total)})
		}
		return output.Encode(c.OutOrStdout(), format, output.Object{Fields: fields})
	}
	if res.Oldest != nil {
		_, _ = fmt.Fprintf(w, "period %s to %s, oldest value %s\n", res.From.UTC().Format(time.DateTime), res.To.UTC().Format(time.DateTime),
			res.Oldest.UTC().Format(time.DateTime))
		if res.UpperBound {
			_, _ = fmt.Fprintln(w, "note: the period reaches into the hourly values; the rows of the stack are an upper bound")
		}
	}
	var rows []output.Row
	for _, s := range res.Containers {
		rows = append(rows, statsRows(s.Name, s.Memory, s.CPU, s.Pids, statsNotes(s))...)
	}
	if t := res.Total; t != nil {
		rows = append(rows, statsRows("(stack)", t.Memory, t.CPU, t.Pids, [3]string{})...)
	}
	return output.Encode(c.OutOrStdout(), format, output.Collection{Columns: []string{"container", "resource", "peak", "p95", "limit", "use", "limit events"}, Rows: rows})
}

// statsNotes are the counters of a container as the notes of its memory, CPU and process row.
func statsNotes(s control.ContainerStats) (n [3]string) {
	if s.OOM > 0 || s.OOMKills > 0 {
		n[0] = fmt.Sprintf("limit reached %d, killed %d", s.OOM, s.OOMKills)
	}
	if s.ThrottledPercent != nil {
		n[1] = fmt.Sprintf("waited in %.1f%% of periods", *s.ThrottledPercent)
	}
	if s.PidsRefused > 0 {
		n[2] = fmt.Sprintf("refused %d", s.PidsRefused)
	}
	return n
}

func statsRows(name string, memory, cpu, pids control.ResourceStats, notes [3]string) []output.Row {
	rows := []output.Row{
		statsRow("memory", memory, func(v float64) string { return bytesText(uint64(v)) }, notes[0]),
		statsRow("cpu", cpu, func(v float64) string { return fmt.Sprintf("%.1f%%", v) }, notes[1]),
		statsRow("processes", pids, func(v float64) string { return fmt.Sprintf("%.0f", v) }, notes[2]),
	}
	rows[0]["container"] = name
	return rows
}

func statsRow(resource string, r control.ResourceStats, format func(float64) string, note string) output.Row {
	row := output.Row{"container": "", "resource": resource, "peak": format(r.Peak), "p95": format(r.P95), "limit": "-", "use": "-", "limit events": note}
	if r.Limit != nil {
		row["limit"] = format(*r.Limit)
	}
	if r.Utilization != nil {
		row["use"] = fmt.Sprintf("%.0f%%", *r.Utilization)
	}
	return row
}
