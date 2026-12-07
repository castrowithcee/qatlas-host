package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

func newHostServicesCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "services",
		Short: "List the services of the host, failed ones first",
		Long: "Lists every service of the host and changes nothing. Each row has the state (running, stopped or failed) and\n" +
			"whether the service starts at boot. Failed services come first, then running, then stopped, each by name.\n" +
			"own marks the services of qhost, which are listed but never controlled here. Reading needs no root.\n" +
			"Starting, stopping, restarting, enabling and disabling a service run through 'qhost host apply' (service.start\n" +
			"and the other service actions of 'qhost help host-admin').",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			result, err := servicesResult(c.Context())
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
}

func servicesResult(ctx context.Context) (output.Collection, error) {
	list, err := hostEnv.services.List(ctx)
	if err != nil {
		return output.Collection{}, hostError("host services", err)
	}
	result := output.Collection{Columns: []string{"unit", "state", "boot", "at_boot", "own", "description"}}
	for _, s := range list {
		result.Rows = append(result.Rows, output.Row{"unit": s.Unit, "state": string(s.State), "boot": s.Boot,
			"at_boot": s.AtBoot, "own": s.Own, "description": s.Description})
	}
	return result, nil
}

func newHostServiceCommand(program *cobracli.Program) *cobra.Command {
	lines := hostservices.DefaultLogLines
	cmd := &cobra.Command{
		Use:   "service <unit>",
		Short: "Show one service with its last log lines",
		Long: "Shows one service by its full unit name, such as nginx.service, and changes nothing: the description, the\n" +
			"state and since when the service is in it, whether it starts at boot, and the last log lines (--lines, 1 to\n" +
			"200). The journal needs root or the group adm or systemd-journal. Without it log_available is false and no\n" +
			"lines are shown; run the same command with sudo to read them.",
		Args: exactlyOne("unit"),
		RunE: func(c *cobra.Command, args []string) error {
			result, err := serviceResult(c.Context(), program.Format(), args[0], lines)
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
	cmd.Flags().IntVar(&lines, "lines", hostservices.DefaultLogLines,
		fmt.Sprintf("number of log lines, 1 to %d", hostservices.MaxLogLines))
	return cmd
}

// serviceResult shows one service. A caller without access to the journal gets log_available false and no
// lines, not an error: running the same command with sudo reads them.
func serviceResult(ctx context.Context, f output.Format, unit string, lines int) (output.Object, error) {
	s, err := hostEnv.services.Show(ctx, unit)
	if err != nil {
		return output.Object{}, hostError("host service", err)
	}
	log, err := hostEnv.services.Log(ctx, unit, lines)
	available := err == nil
	if err != nil && err != hostservices.ErrNoJournalAccess {
		return output.Object{}, hostError("host service log", err)
	}
	since := ""
	if !s.Since.IsZero() {
		since = s.Since.Format(time.RFC3339)
	}
	return output.Object{Fields: []output.Field{
		{Name: "unit", Value: s.Unit},
		{Name: "description", Value: s.Description},
		{Name: "state", Value: string(s.State)},
		{Name: "active", Value: s.Active},
		{Name: "sub", Value: s.Sub},
		{Name: "boot", Value: s.Boot},
		{Name: "at_boot", Value: s.AtBoot},
		{Name: "own", Value: s.Own},
		{Name: "since", Value: since},
		{Name: "log_available", Value: available},
		{Name: "log", Value: listValueSep(f, log, "\n")},
	}}, nil
}

// The local read functions of the services register beside their commands, as those of tools_calls.go do.
func init() {
	tools.Register("host.services.list", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := servicesResult(ctx)
		return encodeResult(r, err)
	})
	tools.Register("host.service.show", func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
		var a struct {
			Unit  string
			Lines int
		}
		if err := parseArgs(args, &a); err != nil {
			return nil, err
		}
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := serviceResult(ctx, output.FormatJSON, a.Unit, a.Lines)
		return encodeResult(r, err)
	})
}
