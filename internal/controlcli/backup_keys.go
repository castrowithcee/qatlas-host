package controlcli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newBackupKeysCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	cmd := &cobra.Command{
		Use:   "backup-keys [--host <name>]",
		Short: "Show the backup keys this host keeps of the hosts it is coupled to (needs root, but not for your own control station)",
		Long: "Shows in plain text the keys of the backup targets that this host, as a control station, keeps of its coupled hosts,\n" +
			"so that the backups of a host can still be read when the host is lost. It shows hosts that are no longer coupled\n" +
			"(coupled is false) and targets that are gone there as well. If a target had several keys, the newest stands first.\n" +
			"A key opens the repository of its target; the address of the repository and the access to it are not kept here,\n" +
			"save them yourself. This host keeps a key only when the invitation of the other host allowed it, and fetches it\n" +
			"within 5 minutes while the purpose area control is on; backup_keys of 'qhost control hosts' shows which are\n" +
			"kept. --host shows one host, named as 'qhost control hosts' names it or did when the key was kept. The action log\n" +
			"records that the keys were shown, never a key. An agent cannot run it." + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := env.open(c, "backup-keys", "control backup-keys", true)
			if err != nil {
				return err
			}
			defer b.Close()
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "the kept backup keys are shown to a person, not to an agent",
					NextStep: onThisHost(b, "Ask the person who runs this host to run 'sudo qhost control backup-keys'.")}
			}
			if err := b.Open(c, false); err != nil {
				return err
			}
			var res control.ControlBackupKeysResult
			if err := b.Run(c.Context(), client.CallTimeout, control.ControlBackupKeysCommand, control.ControlBackupKeysArgs{Host: host}, &res); err != nil {
				return b.Failure(err)
			}
			if len(res.Keys) == 0 && host != "" {
				return clitext.UsageFailure("this host keeps no backup key of a host called "+host,
					"Run the command without --host to see the hosts whose keys are kept.")
			}
			return showBackupKeys(c, program, env, res)
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "show only the keys of this host")
	return cmd
}

func showBackupKeys(c *cobra.Command, program *cobracli.Program, env Env, res control.ControlBackupKeysResult) error {
	out := output.Collection{Columns: []string{"host", "target", "key", "kept_at", "coupled", "host_key_fingerprint"}}
	unread := 0
	for _, k := range res.Keys {
		if k.Key == "" {
			unread++
		} else {
			env.Secrets.Add(k.Key)
		}
		out.Rows = append(out.Rows, output.Row{"host": k.Host, "target": k.Target, "key": k.Key, "kept_at": k.KeptAt.UTC().Format(time.RFC3339),
			"coupled": k.Coupled, "host_key_fingerprint": k.Fingerprint})
	}
	w := c.ErrOrStderr()
	if len(res.Keys) == 0 {
		_, _ = fmt.Fprintln(w, "This host keeps no backup key of another host yet. 'qhost control hosts' shows in backup_keys what is kept of each.")
	}
	if unread > 0 {
		_, _ = fmt.Fprintf(w, "warning: %d of the kept keys cannot be read, because this host no longer has its own key that they were encrypted to. "+
			"Couple again with those hosts to keep their keys anew.\n", unread)
	}
	if res.More {
		_, _ = fmt.Fprintln(w, "warning: not every key fits into one answer; show a single host with --host.")
	}
	return output.Encode(c.OutOrStdout(), program.Format(), out)
}
