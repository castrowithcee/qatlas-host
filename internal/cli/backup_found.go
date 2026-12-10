package cli

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// backupFoundRoot is the root of the files found reads; tests point it elsewhere.
var backupFoundRoot = "/"

// newBackupFoundCommand lists the backups of restic and borg that exist but that qhost does not run. It reads the
// files itself with the rights of the caller, so what only root may read is named, not read.
func newBackupFoundCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "found",
		Short: "List backups with restic or borg that exist but are not run by qhost (reads only)",
		Long: "found looks for backups that were set up without qhost and changes nothing: systemd timers whose service starts\n" +
			"restic, borg, borgmatic or resticprofile, /etc/crontab, /etc/cron.d, the period folders /etc/cron.hourly to\n" +
			"/etc/cron.monthly, the crontab of root and the files of borgmatic and resticprofile. Each row has an id that stays\n" +
			"the same while the entry is not edited, the tool, what starts it (timer, cron or config-file), its unit or file,\n" +
			"the repository without any password, the schedule, the last run where systemd records it, and the names (never\n" +
			"the values) of the passwords and key files it uses. No key, password file or environment file is opened, and\n" +
			"links are not followed. found reads with your own rights: a place only root may read, such as the crontab of\n" +
			"root, is named on standard error as not readable without sudo; run 'sudo qhost backup found' to read it. The\n" +
			"backups of qhost itself are left out.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			res := backupforeign.Detect(backupFoundRoot)
			if len(res.Unreadable) > 0 {
				_, _ = c.ErrOrStderr().Write([]byte("note: not readable without sudo: " + strings.Join(res.Unreadable, ", ") + "\n"))
			}
			return output.Encode(c.OutOrStdout(), program.Format(), backupFoundRows(res))
		},
	}
}

func backupFoundRows(res backupforeign.Result) output.Collection {
	rows := []output.Row{}
	for _, f := range res.Findings {
		rows = append(rows, output.Row{"id": f.ID, "tool": f.Tool, "trigger": f.Trigger, "source": f.Source, "repository": f.Repository,
			"schedule": f.Schedule, "last_run": f.LastRun, "credentials": strings.Join(f.Credentials, ",")})
	}
	return output.Collection{Columns: []string{"id", "tool", "trigger", "source", "repository", "schedule", "last_run", "credentials"}, Rows: rows}
}

func init() {
	tools.Register("backup.found", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(backupFoundRows(backupforeign.Detect(backupFoundRoot)), nil)
	})
}
