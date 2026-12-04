package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func newRepoRekeyCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var from, to, engine string
	rekey := &cobra.Command{
		Use:   "rekey <ssh-url> --from <old-fingerprint> --to <new-fingerprint>",
		Short: "Replace the pinned host key of a git server with the key it presents now",
		Long: "rekey is for a git server whose SSH host key changed, which 'repo probe' reports with the pinned and the\n" +
			"presented fingerprint. Verify the new fingerprint with the git platform first. The command checks both\n" +
			"fingerprints again against the known_hosts file of the instance and the server, replaces every entry of\n" +
			"that host and keeps the old file next to it as known_hosts.bak-<number>. --from and --to are both\n" +
			"required and --yes does not replace them. The address must be the one of a bound repository. To undo it,\n" +
			"run rekey again with the two fingerprints swapped. Run it with sudo. See 'qhost help repository'.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("repo rekey takes exactly one argument, the SSH URL of the repository",
					"Run 'qhost repo rekey <ssh-url> --from <old-fingerprint> --to <new-fingerprint>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			return runRepoRekey(c, program, state, args[0], from, to)
		},
	}
	rekey.Flags().StringVar(&from, "from", "", "SHA256 fingerprint pinned now (required)")
	rekey.Flags().StringVar(&to, "to", "", "SHA256 fingerprint the server presents now (required)")
	addEngineFlag(rekey, &engine, instanceEngineUsage, probeEngineNote)
	return rekey
}

func runRepoRekey(c *cobra.Command, program *cobracli.Program, state *notRunning, url, from, to string) error {
	if err := folders.requireRoot(); err != nil {
		return err
	}
	if err := gitrepo.ValidateURL(url); err != nil {
		return usageFailure(err.Error(), "Pass the SSH URL of the repository.")
	}
	if !strings.HasPrefix(from, "SHA256:") || !strings.HasPrefix(to, "SHA256:") {
		return usageFailure("--from and --to are both required and must look like SHA256:..., as 'qhost repo probe' prints them",
			"Run 'qhost repo probe <ssh-url>' and pass the pinned and the presented fingerprint.")
	}
	if from == to {
		return usageFailure("--from and --to are the same fingerprint", "Pass the old fingerprint to --from and the new one to --to.")
	}
	var res control.RepoRekeyResult
	if err := repoCall(c, state, control.RepoRekeyCommand, control.RepoRekeyArgs{URL: url, From: from, To: to}, &res); err != nil {
		return err
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "host", Value: res.Host},
		{Name: "port", Value: res.Port},
		{Name: "from", Value: res.From},
		{Name: "to", Value: res.To},
		{Name: "backup", Value: res.Backup},
	}})
}
