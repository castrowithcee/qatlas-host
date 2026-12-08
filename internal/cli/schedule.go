package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/tools"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

const scheduleLong = "The schedule of the host has one anchor time for every planned task, in the order backup, deployment, updates of\n" +
	"the host, one gap apart (2h by default). The anchor is the place of the backup, the deployment follows one gap\n" +
	"later and the updates of the host two gaps later. The deployment place is the maintenance window of the host\n" +
	"(see 'qhost help maintenance-window'); the places without a task, and the updates of the host until they are set up, show 'not set up yet'. The weekdays apply to\n" +
	"the whole schedule. The schedule is the file " + schedule.FilePath + ", written only by the client under sudo."

// scheduleStatus is what 'schedule show' says about a place.
func scheduleStatus(p schedule.Place) string {
	switch {
	case p.Set && p.Name == schedule.PlaceHostUpdates:
		return "set up"
	case p.Set:
		return "deploy services follow it"
	}
	return "not set up yet"
}

// scheduleColumns are the columns of 'schedule show' and 'schedule set'.
var scheduleColumns = []string{"place", "start", "days", "duration", "zone", "gap", "status"}

func scheduleRows(s schedule.Schedule) []output.Row {
	var rows []output.Row
	for _, p := range schedulePlaces(s) {
		row := output.Row{"place": p.Name, "start": window.FormatStart(p.Start), "days": strings.Join(p.Days.Names(), ","),
			"zone": s.Zone, "gap": window.FormatDuration(s.Gap), "status": scheduleStatus(p)}
		if p.Duration > 0 {
			row["duration"] = window.FormatDuration(p.Duration)
		}
		rows = append(rows, row)
	}
	return rows
}

func newScheduleCommand(program *cobracli.Program) *cobra.Command {
	group := &cobra.Command{Use: "schedule", Short: "Show or change the schedule of the host: backup, deployment and updates of the host", Long: scheduleLong}
	show := &cobra.Command{
		Use:   "show",
		Short: "Show the places of the schedule",
		Long: "show prints one line per place: its start, the weekdays, the duration (only the deployment has one), the time\n" +
			"zone, the gap and what the place is used for. Without the schedule file the schedule is derived from the host\n" +
			"window, so no host changes its deployment time. Reading the file needs an administrator in the group qhost or sudo.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			col, err := scheduleShow()
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), col)
		},
	}
	group.AddCommand(show, newScheduleSet(program))
	return group
}

func newScheduleSet(program *cobracli.Program) *cobra.Command {
	var days, anchor, gap, duration, zone string
	set := &cobra.Command{
		Use:   "set [--anchor HH:MM] [--gap <d>] [--days <days>] [--duration <d>] [--zone <zone>]",
		Short: "Change the schedule of the host",
		Long: "set replaces the parts of the schedule given as flags and keeps the others, and writes the schedule and, in the same\n" +
			"step, the host window derived from the deployment place. --anchor is the start of the backup place on the\n" +
			"24-hour clock. --gap is the time between two places, whole minutes from 15m to 8h. --days takes weekday\n" +
			"names separated by commas or daily; a place after midnight falls on the next weekday. --duration is how long\n" +
			"the deployment place stays open, as the duration of the maintenance window, and --zone is local or an IANA\n" +
			"time zone name. It needs sudo and the folder " + schedulePathDir() + ", which exists once qhost is installed.\n" +
			"To move the deployment to a time of day, use 'sudo qhost window set --start HH:MM', which moves the anchor.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var ch schedule.Change
			flags := c.Flags()
			for _, f := range []struct {
				name, value string
			}{{"days", days}, {"anchor", anchor}, {"gap", gap}, {"duration", duration}, {"zone", zone}} {
				if flags.Changed(f.name) && f.value == "" {
					return usageFailure("--"+f.name+" needs a value", "Run 'qhost schedule set --help' for the accepted values.")
				}
			}
			if !flags.Changed("days") && anchor == "" && gap == "" && duration == "" && zone == "" {
				return usageFailure("schedule set needs at least one of --anchor, --gap, --days, --duration and --zone",
					"Run 'sudo qhost schedule set --anchor 01:30', for example; 'qhost schedule show' prints the schedule.")
			}
			if windowEuid() != 0 {
				return scheduleRootFailure()
			}
			if err := parseScheduleChange(&ch, flags.Changed("days"), days, anchor, gap, duration, zone); err != nil {
				return scheduleFailure(err, "")
			}
			s, err := schedule.Set(schedulePaths(), ch)
			if err != nil {
				return scheduleFailure(err, "the schedule was not changed: ")
			}
			if attempted, err := moveHostUpdates(c.Context(), s); err != nil {
				recordLocal(c, control.LocalScheduleUpdates, err)
				return scheduleFailure(err, "")
			} else if attempted {
				recordLocal(c, control.LocalScheduleUpdates, nil)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: scheduleColumns, Rows: scheduleRows(s)})
		},
	}
	set.Flags().StringVar(&anchor, "anchor", "", "start time HH:MM of the backup place; the others follow")
	set.Flags().StringVar(&gap, "gap", "", "time between two places, such as 2h or 90m, from 15m to 8h")
	set.Flags().StringVar(&days, "days", "", "weekdays of the schedule, such as mon,wed,fri, or daily")
	set.Flags().StringVar(&duration, "duration", "", "how long the deployment place stays open, such as 2h")
	set.Flags().StringVar(&zone, "zone", "", "local or an IANA time zone name such as Europe/Berlin")
	return set
}

func init() {
	tools.Register("host.schedule.show", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		col, err := scheduleShow()
		if err != nil {
			return nil, err
		}
		return encodeResult(col, nil)
	})
}

// scheduleShow reads the schedule that applies and lists its places.
func scheduleShow() (output.Collection, error) {
	s, _, err := schedule.Read(schedulePaths())
	if err != nil {
		return output.Collection{}, scheduleFailure(err, "the schedule cannot be read: ")
	}
	return output.Collection{Columns: scheduleColumns, Rows: scheduleRows(s)}, nil
}

func schedulePathDir() string { return strings.TrimSuffix(schedule.FilePath, "/schedule.json") }

func parseScheduleChange(ch *schedule.Change, hasDays bool, days, anchor, gap, duration, zone string) error {
	if hasDays {
		d, err := window.ParseDays(strings.Split(strings.ReplaceAll(days, " ", ""), ","))
		if err != nil {
			return err
		}
		ch.Days = &d
	}
	if anchor != "" {
		m, err := window.ParseStart(anchor)
		if err != nil {
			return err
		}
		ch.Anchor = &m
	}
	if gap != "" {
		g, err := schedule.ParseGap(gap)
		if err != nil {
			return err
		}
		ch.Gap = &g
	}
	if duration != "" {
		d, err := window.ParseDuration(duration)
		if err != nil {
			return err
		}
		ch.Duration = &d
	}
	if zone != "" {
		z, err := window.ParseZone(zone)
		if err != nil {
			return err
		}
		ch.Zone = &z
	}
	return nil
}

func scheduleRootFailure() error {
	return &cli.Failure{Code: output.CodePermission, Message: "changing the schedule needs root; run with sudo",
		NextStep: "Run the same command with sudo."}
}

// scheduleFailure turns an error of the schedule into the failure the command reports.
func scheduleFailure(err error, prefix string) error {
	var invalid *window.InvalidError
	switch {
	case errors.As(err, &invalid):
		return usageFailure(invalid.Text, "Run 'qhost schedule set --help' for the accepted values.")
	case errors.Is(err, fs.ErrPermission):
		return &cli.Failure{Code: output.CodePermission, Message: prefix + err.Error(),
			NextStep: "Run the command as an administrator in the group qhost, or with sudo.", Cause: err}
	case errors.Is(err, schedule.ErrNoFolder):
		return &cli.Failure{Code: output.CodeRuntime, Message: prefix + err.Error(),
			NextStep: "Set up the host service first; it creates the folder.", Cause: err}
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: prefix + err.Error(),
		NextStep: hostWindowNextStep(err, "run the command again"), Cause: err}
}
