package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newHostUsageHistorySettingsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "usage-history-settings",
		Short: "Turn the history of the host load on or off, set how long it is kept, or show the settings",
		Long: "The host service keeps the history of the host load in three resolutions: raw values every 10 seconds, minutes\n" +
			"and hours. Each is kept for its own time, and a coarser one at least as long as the finer one before it. The\n" +
			"defaults are 24h for raw values, 7d for minutes and 365d for hours. The allowed ranges are 1h to 7d for raw\n" +
			"values, 1d to 90d for minutes and 7d to 1825d (5 years) for hours. A duration is a number of days with the\n" +
			"suffix d (7d) or a Go duration such as 36h.\n\n" +
			"Turned off, the service neither measures nor writes; what exists stays and is deleted when it is older than\n" +
			"its retention, so the data of a history that stays off disappears. Turning it on again continues with a gap.\n" +
			"A shorter retention deletes the surplus at the next hourly pruning. The running service follows a change at\n" +
			"once. The settings are kept in a file in the state folder of the service; when it cannot be read, the service\n" +
			"runs without a history and these commands name the file. set needs sudo; show needs no sudo for an\n" +
			"administrator in the group qhost.",
	}
	set := newUsageHistorySetCommand(program, state)
	show := &cobra.Command{
		Use:   "show",
		Short: "Show whether the history is on and how long each resolution is kept",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostUsageHistorySettings
			if err := hostCall(c, state, control.HostUsageHistorySettingsCommand, nil, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), usageHistorySettingsObject(res))
		},
	}
	group.AddCommand(set, show)
	return group
}

func usageHistorySettingsObject(r control.HostUsageHistorySettings) output.Object {
	return output.Object{Fields: []output.Field{{Name: "enabled", Value: r.Enabled},
		{Name: "raw", Value: formatRetention(r.RawSeconds)}, {Name: "minutes", Value: formatRetention(r.MinuteSeconds)},
		{Name: "hours", Value: formatRetention(r.HourSeconds)}}}
}

// parseRetention reads days (7d) or a Go duration (36h). The service checks the bounds.
func parseRetention(s string) (time.Duration, error) {
	if n, ok := strings.CutSuffix(s, "d"); ok {
		days, err := strconv.ParseInt(n, 10, 32)
		if err != nil || days <= 0 {
			return 0, fmt.Errorf("%q is not a positive number of days", s)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	return parsePositiveDuration(s)
}

func formatRetention(seconds int64) string {
	if seconds%86400 == 0 {
		return strconv.FormatInt(seconds/86400, 10) + "d"
	}
	return (time.Duration(seconds) * time.Second).String()
}

func newUsageHistorySetCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var enabled bool
	var raw, minutes, hours string
	cmd := &cobra.Command{
		Use:   "set [--enabled=true|false] [--raw <duration>] [--minutes <duration>] [--hours <duration>]",
		Short: "Change the settings of the history; flags you leave out keep their value (needs root)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var a control.HostUsageHistorySetArgs
			if c.Flags().Changed("enabled") {
				a.Enabled = &enabled
			}
			for _, f := range []struct {
				flag, value string
				dst         **int64
			}{{"raw", raw, &a.RawSeconds}, {"minutes", minutes, &a.MinuteSeconds}, {"hours", hours, &a.HourSeconds}} {
				if !c.Flags().Changed(f.flag) {
					continue
				}
				d, err := parseRetention(f.value)
				if err != nil {
					return fmt.Errorf("--%s: %w", f.flag, err)
				}
				s := int64(d / time.Second)
				*f.dst = &s
			}
			if a == (control.HostUsageHistorySetArgs{}) {
				return fmt.Errorf("give at least one of --enabled, --raw, --minutes and --hours")
			}
			var res control.HostUsageHistorySettings
			if err := hostCall(c, state, control.HostUsageHistorySetCommand, a, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), usageHistorySettingsObject(res))
		},
	}
	cmd.Flags().BoolVar(&enabled, "enabled", true, "turn the history on or off")
	cmd.Flags().StringVar(&raw, "raw", "", "how long raw values are kept, 1h to 7d")
	cmd.Flags().StringVar(&minutes, "minutes", "", "how long minutes are kept, 1d to 90d")
	cmd.Flags().StringVar(&hours, "hours", "", "how long hours are kept, 7d to 1825d")
	return cmd
}
