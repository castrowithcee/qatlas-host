package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

func newHostResourceAlertsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "resource-alerts",
		Short: "Show the scarce resources of the host that are active now",
		Long: "Lists the situations the watch of the host service reports as active: disk space or inodes of a file system, memory with\n" +
			"swap, or the CPU load above its threshold for its hold time, and a disk forecast to fill up within the horizon. Each shows\n" +
			"its kind, the mount, the level (warning or critical), since when it stands, its last value and the threshold of its level.\n" +
			"The value is percent, a multiple of the cores for the load, and days until full for a forecast. It changes nothing; run it\n" +
			"without sudo as an administrator of the group qhost. See 'qhost host resource-alert-settings' for the thresholds.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostResourceAlertsResult
			if err := hostCall(c, state, control.HostResourceAlertsCommand, nil, &res); err != nil {
				return err
			}
			if !res.Running {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "running", Value: false},
					{Name: "next_step", Value: "The settings file of the resource alerts cannot be used: run 'qhost host resource-alert-settings show' for the cause."}}})
			}
			out := output.Collection{Columns: []string{"kind", "mount", "level", "since", "value", "threshold"}}
			for _, a := range res.Active {
				out.Rows = append(out.Rows, output.Row{"kind": string(a.Kind), "mount": a.Mount, "level": string(a.Level),
					"since": a.Since.UTC().Format(time.RFC3339), "value": a.Value, "threshold": a.Threshold})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), out)
		},
	}
}

func newHostResourceAlertSettingsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "resource-alert-settings",
		Short: "Set the thresholds, hold times and disk forecast of the resource alerts, or show them",
		Long: "The host service measures the host every 10 seconds and watches disk space and inodes per file system, memory with swap\n" +
			"and the CPU load. Each has a warning and a critical threshold and a hold time: the value must stay at or above the\n" +
			"threshold for the whole hold time before the level applies, and below it for as long before it ends, so a short peak\n" +
			"does not alarm. Defaults: disk and inodes 85% warning and 95% critical for 5m; memory with swap 90% and 95% for 10m;\n" +
			"load 1.5 and 2 times the number of cores for 15m. Percent thresholds go up to 100, load thresholds up to 100 times the\n" +
			"cores, the warning is below the critical one, and a hold time is 0 to 24h (a Go duration such as 10m or 1h30m).\n\n" +
			"A critical level is sent at once to every channel of the host (resource-critical). A warning goes through the\n" +
			"collection of the channels (resource-warning), so it may wait a few minutes. When the situation ends, resource-resolved\n" +
			"removes the earlier messages of the subject from a collection that has not been sent yet and tells the channels.\n" +
			"A restart of the service does not send an active situation again.\n\n" +
			"The disk forecast reads the hourly history (see 'qhost host usage-history-settings') of each file system, estimates the days\n" +
			"until it is full from the trend of the last two weeks, where short peaks do not count, and warns when that is fewer\n" +
			"days than the horizon (default 7, 1 to 90). It needs at least two days of history and does nothing while the history is\n" +
			"off. The running service follows a change at once. The settings are kept in a file in the state folder of the service;\n" +
			"when it cannot be used, the watch does not run and these commands name the file. set needs sudo; show needs no sudo\n" +
			"for an administrator in the group qhost.",
	}
	group.AddCommand(newResourceAlertSetCommand(program, state), &cobra.Command{
		Use:   "show",
		Short: "Show the thresholds, hold times and the forecast",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.HostResourceAlertSettings
			if err := hostCall(c, state, control.HostResourceAlertsSettingsCommand, nil, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), resourceAlertSettingsObject(res))
		},
	})
	return group
}

// resourceKinds are the rules of the settings by flag prefix.
var resourceKinds = []struct {
	name string
	rule func(*resourcealert.Settings) *resourcealert.Rule
	args func(*control.HostResourceAlertsSetArgs) **control.HostResourceRuleChange
}{
	{"disk", func(s *resourcealert.Settings) *resourcealert.Rule { return &s.Disk }, func(a *control.HostResourceAlertsSetArgs) **control.HostResourceRuleChange { return &a.Disk }},
	{"inodes", func(s *resourcealert.Settings) *resourcealert.Rule { return &s.Inodes }, func(a *control.HostResourceAlertsSetArgs) **control.HostResourceRuleChange { return &a.Inodes }},
	{"memory", func(s *resourcealert.Settings) *resourcealert.Rule { return &s.Memory }, func(a *control.HostResourceAlertsSetArgs) **control.HostResourceRuleChange { return &a.Memory }},
	{"load", func(s *resourcealert.Settings) *resourcealert.Rule { return &s.Load }, func(a *control.HostResourceAlertsSetArgs) **control.HostResourceRuleChange { return &a.Load }},
}

func resourceAlertSettingsObject(s control.HostResourceAlertSettings) output.Object {
	var f []output.Field
	for _, k := range resourceKinds {
		r := k.rule(&s)
		f = append(f, output.Field{Name: k.name + "_warning", Value: r.Warning}, output.Field{Name: k.name + "_critical", Value: r.Critical},
			output.Field{Name: k.name + "_duration", Value: r.Duration().String()})
	}
	return output.Object{Fields: append(f, output.Field{Name: "forecast", Value: s.Forecast.Enabled},
		output.Field{Name: "forecast_days", Value: s.Forecast.HorizonDays})}
}

func newResourceAlertSetCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	rules := map[string]*ruleFlags{}
	var forecast bool
	var days int
	cmd := &cobra.Command{
		Use:   "set [--disk-warning <percent>] [--disk-critical <percent>] [--disk-duration <duration>] [--memory-...] [--forecast=true|false] [--forecast-days <days>]",
		Short: "Change thresholds, hold times or the forecast; flags you leave out keep their value (needs root)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var a control.HostResourceAlertsSetArgs
			for _, k := range resourceKinds {
				ch, err := ruleChangeOf(c, k.name, rules[k.name])
				if err != nil {
					return err
				}
				if ch != nil {
					*k.args(&a) = ch
				}
			}
			if c.Flags().Changed("forecast") {
				a.ForecastEnabled = &forecast
			}
			if c.Flags().Changed("forecast-days") {
				a.ForecastHorizonDays = &days
			}
			if a.Empty() {
				return fmt.Errorf("give at least one flag, for example --disk-warning or --forecast-days")
			}
			var res control.HostResourceAlertSettings
			if err := hostCall(c, state, control.HostResourceAlertsSetCommand, a, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), resourceAlertSettingsObject(res))
		},
	}
	for _, k := range resourceKinds {
		r := &ruleFlags{}
		rules[k.name] = r
		cmd.Flags().Float64Var(&r.warning, k.name+"-warning", 0, "warning threshold of "+k.name)
		cmd.Flags().Float64Var(&r.critical, k.name+"-critical", 0, "critical threshold of "+k.name)
		cmd.Flags().StringVar(&r.duration, k.name+"-duration", "", "how long "+k.name+" must stay beyond a threshold, 0 to 24h")
	}
	cmd.Flags().BoolVar(&forecast, "forecast", true, "turn the disk forecast on or off")
	cmd.Flags().IntVar(&days, "forecast-days", 0, "warn when a disk is forecast to fill up within this many days, 1 to 90")
	return cmd
}

// ruleFlags are the values of the flags of one kind.
type ruleFlags struct {
	warning, critical float64
	duration          string
}

// ruleChangeOf collects the flags of one kind that were given; nil means none.
func ruleChangeOf(c *cobra.Command, kind string, r *ruleFlags) (*control.HostResourceRuleChange, error) {
	ch := &control.HostResourceRuleChange{}
	if c.Flags().Changed(kind + "-warning") {
		ch.Warning = &r.warning
	}
	if c.Flags().Changed(kind + "-critical") {
		ch.Critical = &r.critical
	}
	if c.Flags().Changed(kind + "-duration") {
		d, err := time.ParseDuration(r.duration)
		if err != nil || d < 0 {
			return nil, fmt.Errorf("--%s-duration: %q is not a duration such as 10m or 1h", kind, r.duration)
		}
		s := int(d / time.Second)
		ch.DurationSeconds = &s
	}
	if *ch == (control.HostResourceRuleChange{}) {
		return nil, nil
	}
	return ch, nil
}
