package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func newBackupTargetKeepKeysCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "keep-keys",
		Short: "Let the control stations keep the keys of the targets that are set up already (needs root)",
		Long: "keep-keys runs the action backup.keep-keys as root: it encrypts the key of every target for every control station\n" +
			"that keeps the backup keys of this host ('qhost control list'), so that only that station reads it. The station\n" +
			"fetches it by itself and shows it with 'sudo qhost control backup-keys' when this host is lost. A target that is\n" +
			"set up while such a station is coupled is covered already; run this once after coupling a station to a host\n" +
			"with targets. A copy for a station that no longer keeps the keys is removed. A station keeps them only when its\n" +
			"invitation allowed it: for one coupled without that, remove it and invite it again. No key is shown, and the\n" +
			"journal and the action log hold none. An agent cannot run it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "handing the keys of the backups to control stations is for a person, not for an agent",
					NextStep: "Ask the person who runs the host to run 'sudo qhost backup target keep-keys'."}
			}
			return runBackupAction(c, program, secrets, gate, hostChange{args: []string{hostchange.ActionBackupKeepKeys},
				question: "Let the control stations keep the keys of the backup targets?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
