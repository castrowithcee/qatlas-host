package cli

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// describeHost is the host that 'backup describe' reads and describePath the file it writes; tests replace both.
var (
	describeHost = func(s backuprun.Settings) hostdescription.Host {
		return hostdescription.SystemHost(version, deployPresent, s)
	}
	describePath = backuprun.DescriptionPath
)

const backupDescribeLong = "describe writes a description of this host as JSON to " + backuprun.DescriptionPath + ", which the\n" +
	"regular backup saves with every snapshot. The service of the regular backup runs it before every backup, outside its\n" +
	"sandbox but with no more than the rights to read files and firewall rules; it is no command for a person, and\n" +
	"without a running backup it changes nothing and ends with an error.\n\n" +
	"The file has a format number. system names the distribution, kernel, virtualization, SELinux and time zone; hardware\n" +
	"the CPU, memory, swap, GPUs and file systems; needs the size of the saved paths and volumes and the typical and\n" +
	"highest load of the host and of each stack over the last 30 days, the CPU in cores; software the Docker engines, the\n" +
	"recipes, package sources outside the distribution by scheme and host, the packages a person chose and the names of\n" +
	"own units and cron files; access the accounts and groups with their numbers and the SSH ports; network the\n" +
	"addresses, the firewall with its rules and the open ports; qhost its version, purpose areas, deploy services, control\n" +
	"stations and controlled hosts.\n\n" +
	"It never holds a password, hash, key, token, value of an environment, content of a unit or crontab, comment of a\n" +
	"firewall rule, or the user, path or query of a package source. Each value has a time limit. A value that cannot be\n" +
	"read in time or without more rights, such as the version of a rootless engine, is named in unavailable with a\n" +
	"reason (timeout, denied, not-found or failed); the command still ends well, and a failure never stops the backup."

func newBackupDescribeCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "describe",
		Short: "Write the description of this host into the running backup; a step of its service (needs root)",
		Long:  backupDescribeLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("backup describe"); err != nil {
				return err
			}
			s, _, err := backuprun.ReadSettings(backupSettingsFile())
			if err != nil {
				// The standard scope is measured then; the backup itself names the fault of the settings.
				s = backuprun.NewSettings()
			}
			h := describeHost(s)
			if _, err := os.Stat(h.Scratch); errors.Is(err, fs.ErrNotExist) {
				return &cli.Failure{Code: output.CodeRuntime, Message: "no regular backup is running, so there is nothing to describe the host for",
					NextStep: "Start one with 'sudo qhost backup run --confirm'; its service runs this step."}
			}
			d := h.Collect(c.Context())
			if err := d.Write(describePath); err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the description of the host could not be written", Cause: err,
					NextStep: "Check the free space of " + backuprun.CacheDir + "."}
			}
			names := make([]string, 0, len(d.Unavailable))
			for _, u := range d.Unavailable {
				// A path of the host may hold bytes that no text format shows.
				names = append(names, strings.ToValidUTF8(u.Name, "\uFFFD"))
			}
			var unavailable any = names
			if len(names) > 0 && !structuredFormat(program.Format()) {
				unavailable = strings.Join(names, ", ")
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "file", Value: describePath}, {Name: "unavailable", Value: unavailable}}})
		},
	}
}
