package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newContainerMetricsSettingsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "metrics-settings",
		Short: "Set how long the history of the container resources is kept, or show the setting",
		Long: "The deploy service reads CPU, memory and processes of the running containers of its stacks every minute,\n" +
			"with the limits and the counters for lack of memory, the process limit and CPU throttling. The readings of\n" +
			"single minutes are kept for 48 hours. After that the service keeps one value per hour with the lowest,\n" +
			"mean, highest and 95th percentile value. The hourly values are kept for 90 days by default; --hours sets\n" +
			"7d to 1825d (5 years) as a number of days with the suffix d (90d) or a Go duration such as 720h. A\n" +
			"shorter retention deletes the surplus at once, and the running service follows a change without a restart.\n" +
			"The setting is kept in a file in the state folder of the service; when it cannot be read, the command names\n" +
			"the file. It applies to the deploy service that the command reaches. set needs sudo; show needs no sudo for\n" +
			"an administrator in the group qhost.",
	}
	group.AddCommand(newContainerMetricsSet(program, state), newContainerMetricsShow(program, state))
	return group
}

// metricsEngineNote is the note of --engine: every deploy service keeps the history of its own containers.
const metricsEngineNote = "Every deploy service keeps the history of the containers of its own stacks. The command reaches " + instanceRule

func containerMetricsObject(r control.ContainerMetricsSettings) output.Object {
	return output.Object{Fields: []output.Field{{Name: "raw", Value: "48h"}, {Name: "hours", Value: control.FormatRetention(r.HourSeconds)}}}
}

func newContainerMetricsShow(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show how long the readings of the minutes and of the hours are kept",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			var res control.ContainerMetricsSettings
			if err := remoteCall(c, state, remoteCallLimit, control.ContainerMetricsSettingsCommand, nil, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), containerMetricsObject(res))
		},
	}
	addEngineFlag(cmd, &engine, instanceEngineUsage, metricsEngineNote)
	return cmd
}

func newContainerMetricsSet(program *cobracli.Program, state *notRunning) *cobra.Command {
	var hours, engine string
	cmd := &cobra.Command{
		Use:   "set --hours <duration>",
		Short: "Change how long the hourly values are kept (needs root)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if !c.Flags().Changed("hours") {
				return fmt.Errorf("give --hours")
			}
			d, err := control.ParseRetention(hours)
			if err != nil {
				return fmt.Errorf("--hours: %w", err)
			}
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			var res control.ContainerMetricsSettings
			if err := remoteCall(c, state, remoteCallLimit, control.ContainerMetricsSetCommand,
				control.ContainerMetricsSetArgs{HourSeconds: int64(d / time.Second)}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), containerMetricsObject(res))
		},
	}
	cmd.Flags().StringVar(&hours, "hours", "", "how long hourly values are kept, 7d to 1825d")
	addEngineFlag(cmd, &engine, instanceEngineUsage, metricsEngineNote)
	return cmd
}
