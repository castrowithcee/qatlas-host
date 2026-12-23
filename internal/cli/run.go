package cli

import (
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
)

// hostEndpoint, hostStateDir and hostEventDrops name the channel and the state of the host service and the drop
// folders of the deploy instances; tests replace them.
var (
	hostEndpoint   = control.HostEndpoint
	hostStateDir   = func() string { return hostservice.DefaultStateDir }
	hostEventDrops = func() string { return eventdrop.DefaultRoot }
)

// protectMemory keeps other processes of the service user from attaching to or dumping the host service; tests
// replace it, so the test process stays as it is.
var protectMemory = func() error { return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) }

func newRunCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Run the qhost host service in the foreground",
		Long: "run is what the host service unit starts: it serves root and the administrators of the group qhost on its\n" +
			"channel, checks the administrator right in /etc/group on every request and keeps the action log\n" +
			"('qhost audit') until it receives SIGTERM or SIGINT, then ends with exit code 0. It logs to stderr. The\n" +
			"deploy service is started by its own unit with 'qhost deploy-service run'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := protectMemory(); err != nil {
				return fmt.Errorf("cannot protect the memory of the host service: %w", err)
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return hostservice.Run(ctx, slog.New(slog.NewTextHandler(c.ErrOrStderr(), nil)).With("pid", os.Getpid()),
				hostservice.Config{Version: version, Endpoint: hostEndpoint(), StationEndpoints: stationChannels(), StateDir: hostStateDir(),
					InstanceEvents: hostEventDrops(), RebootCheck: hostRebootCheck, FailedServices: hostservices.Reader{}.Failed, SecurityWatch: true, Schedule: schedulePaths(), CredentialsDir: os.Getenv("CREDENTIALS_DIRECTORY"),
					HookSetUp: func() bool { return deploysetup.HookInstalled("") }, DeploySetUp: deployInstalled, DeployPresent: deployPresent, Hooks: hostHooks, Backup: hostBackupConfig()})
		},
	}
}
