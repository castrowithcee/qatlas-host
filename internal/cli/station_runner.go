package cli

import (
	"context"
	"io"
	"net"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

const stationRunnerCommand = "station-runner"

func newStationRunnerCommand() *cobra.Command {
	return &cobra.Command{
		Use:    stationRunnerCommand,
		Short:  "Run one order of a control station on the connection systemd hands over",
		Hidden: true,
		Long: "station-runner is what the unit of the station runner starts as root for each connection on\n" +
			stationrun.DefaultSocket + ", with the connection as standard input and output. It reads one\n" +
			"request and ends once that is done: run an order of a control station, tell how an order stands, or list the\n" +
			"outcomes the host service has not told yet and mark them.\n" +
			"An order runs only if a control station of the role propose signed it with the key this host holds of it, for\n" +
			"this host and for a moment that is not over, if 'qhost control permission' allows the station the action, and if\n" +
			"its number was never used. All of that is read from files that only root writes; who hands the order over does\n" +
			"not count, although only root and the user of the host service may connect. A service is restarted only while\n" +
			"it runs or after it failed and not twice within a minute; the services of qhost and those whose restart can\n" +
			"restart the host or touches an access to it never are. The action then goes through the journal and the rules of 'qhost host apply'.\n" +
			"The number is on disk below " + stationrun.DefaultDir + " before the action starts,\n" +
			"so an order whose run breaks off is unclear and never runs again. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			const byHand = "The unit of the station runner starts it for each request; it is not run by hand."
			if os.Geteuid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "the station runner needs root", NextStep: byHand}
			}
			conn, err := net.FileConn(os.Stdin)
			unix, ok := conn.(*net.UnixConn)
			if err != nil || !ok {
				return &cli.Failure{Code: output.CodeUsage, Message: "the station runner runs only on a connection of its socket", Cause: err, NextStep: byHand}
			}
			defer func() { _ = unix.Close() }()
			// A client that never ends its request must not keep the process.
			_ = unix.SetDeadline(time.Now().Add(stationrun.AnswerTimeout))
			ctx, cancel := context.WithTimeout(c.Context(), stationrun.RunTimeout)
			defer cancel()
			r, err := newStationRunner(c.ErrOrStderr())
			if err != nil {
				return err
			}
			return r.ServeConn(ctx, unix)
		},
	}
}

// newStationRunner is the runner of this host. Its registry holds the actions on services and nothing else, so no order
// reaches another one whatever a permission says.
func newStationRunner(log io.Writer) (*stationrun.Runner, error) {
	services := hostservices.Reader{}
	registry := hostchange.NewRegistry()
	if err := hostchange.RegisterServiceActions(registry, services); err != nil {
		return nil, err
	}
	return &stationrun.Runner{
		Check:    stationgate.System().Check,
		Records:  stationrun.Records{Dir: stationrun.DefaultDir, Now: time.Now},
		Services: services,
		Journal:  changeEnv.openJournal,
		Changes: func(j *hostchange.Journal, station string) *hostchange.Runner {
			return &hostchange.Runner{Registry: registry, Journal: j, Exec: hostchange.SystemExecutor{}, Now: time.Now, Station: station}
		},
		Log:     log,
		Allowed: serviceUIDs(),
	}, nil
}
