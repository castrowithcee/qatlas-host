package cli

import (
	"context"
	"encoding/json"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// backupEuid and backupHostFile are replaced by tests: who runs the command and where the host switch lives.
var (
	backupEuid     = os.Geteuid
	backupHostFile = func() string { return backup.HostFilePath }
)

func newBackupHostCommand(program *cobracli.Program) *cobra.Command {
	group := &cobra.Command{
		Use:   "host",
		Short: "Switch the automatic backups of the whole host off or on, or show the switch",
		Long: "Backups are on by default: before a run that changes a stack, the deploy service saves its data (see 'qhost\n" +
			"help backups'). 'sudo qhost stack backup host off' switches that off for all stacks of all deploy\n" +
			"services of the host: no automatic backup is made, and a rollback then restores no data, only the commit.\n" +
			"A backup you ask for with 'qhost stack backup create' and a restore of an existing backup still work.\n" +
			"'sudo qhost stack backup host on' switches them on again. The switch is the file " + backup.HostFilePath + ",\n" +
			"which every running deploy service reads afresh, so a change applies without a restart. off and on need\n" +
			"sudo; show needs none. 'qhost stack check' names the switch as the reason when it stops a backup.",
	}
	for _, c := range []struct{ name, short string }{
		{"off", "Switch the automatic backups of all stacks of the host off"},
		{"on", "Switch the automatic backups of all stacks of the host on again"},
	} {
		on := c.name == "on"
		group.AddCommand(&cobra.Command{
			Use:   c.name,
			Short: c.short,
			Long: c.short + ". The command writes " + backup.HostFilePath + " and needs sudo. A file that cannot be used (an unknown\n" +
				"format number or damaged content) is never overwritten: fix or move it aside first.",
			Args: cobra.NoArgs,
			RunE: func(c *cobra.Command, _ []string) error {
				if backupEuid() != 0 {
					return &cli.Failure{Code: output.CodePermission, Message: "changing the host's backup switch needs root; run with sudo",
						NextStep: "Run the same command with sudo."}
				}
				err := backup.WriteHostSwitch(backupHostFile(), on)
				recordLocal(c, control.LocalBackupHost, err)
				if err != nil {
					return &cli.Failure{Code: output.CodeRuntime, Message: "the host's backup switch was not changed: " + err.Error(),
						NextStep: "Fix or move aside " + backupHostFile() + " if it is damaged, then run the command again.", Cause: err}
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: hostBackupFields(on, "")})
			},
		})
	}
	group.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Show whether the automatic backups of the host are switched off",
		Long: "show prints whether automatic backups are on or off for the host, as the file " + backup.HostFilePath + " says. A\n" +
			"missing file means on. A file that cannot be used leaves them on and is named in the warning.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), hostBackupShow())
		},
	})
	return group
}

func init() {
	tools.Register("host.backup.show", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return encodeResult(hostBackupShow(), nil)
	})
}

// hostBackupShow reports the host switch; a file that cannot be used leaves backups on and is named as a warning.
func hostBackupShow() output.Object {
	off, _, err := backup.ReadHostSwitch(backupHostFile())
	warn := ""
	if err != nil {
		off, warn = false, err.Error()
	}
	return output.Object{Fields: hostBackupFields(!off, warn)}
}

func hostBackupFields(on bool, warning string) []output.Field {
	state := "off"
	if on {
		state = "on"
	}
	fields := []output.Field{{Name: "host_backups", Value: state}, {Name: "file", Value: backupHostFile()}}
	if warning != "" {
		fields = append(fields, output.Field{Name: "warning", Value: warning})
	}
	return fields
}
