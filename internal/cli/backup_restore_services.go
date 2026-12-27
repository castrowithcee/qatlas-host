package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreServices lists the services and jobs of a snapshot; tests replace it.
var restoreServices = hostchange.CheckRestoreServices

const backupRestoreServicesLong = "restore-services brings what runs on the old server back from a snapshot: cron jobs and crontabs, own systemd\n" +
	"units and their drop-ins, sysctl and limits, time zone and language, the own lines of /etc/hosts and, on your\n" +
	"choice, sudo rules, WireGuard, the host name, the settings of packaged services such as /etc/nginx and your own\n" +
	"certificate authorities. Each is\n" +
	"an entry whose id is its path. state says whether it can come back; selected says whether the step takes it over;\n" +
	"reason says what to know before. The last rows name what stays out. Restore the accounts first with\n" +
	"restore-accounts and then the data with restore-data.\n\n" +
	"After your yes it runs the action backup.restore-services as root and reports each entry as applied, present or\n" +
	"skipped with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). One entry that fails\n" +
	"does not hold back the others.\n\n" +
	"Only what is missing is added. A file that differs stays and is named; replaced are only files that a package of\n" +
	"this server still has unchanged, the time zone and language files and, on your choice, the host name, each kept\n" +
	"below /var/lib/qhost-host/replaced. Own units that were enabled are enabled with systemctl and started; one\n" +
	"without its program, environment file or account stays off. Settings of packaged services need their package and\n" +
	"are taken back when the check of the service fails. Firewall and SSH are not part of this step.\n\n" +
	"A certificate authority is a trust anchor, so the entry names its subject and its end. It comes from\n" +
	"/usr/local/share/ca-certificates (Debian, Ubuntu) or /etc/pki/ca-trust/source/anchors (RHEL family), only as a\n" +
	"certificate without a private key, owned by root with mode 0644, and update-ca-certificates or update-ca-trust\n" +
	"then rebuilds the trust store.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestoreServicesCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-services", "Bring the jobs, units and settings of the old server back from a snapshot (needs root)",
		backupRestoreServicesLong, hostchange.ActionBackupRestoreServices, func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
			return hostrestore.Services(ctx, func(ctx context.Context) ([]hostchange.ServiceCheck, error) {
				return restoreServices(ctx, target, snapshot)
			})
		})
}
