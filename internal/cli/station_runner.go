package cli

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

const stationRunnerCommand = "station-runner"

func newStationRunnerCommand() *cobra.Command {
	var network bool
	cmd := &cobra.Command{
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
			"so an order whose run breaks off is unclear and never runs again.\n" +
			"With --network it is the other runner, on " + stationrun.DefaultNetSocket + ". It runs only the orders for updates\n" +
			"and recipes, which download packages, and the runner without the flag never runs those. It answers nothing else.\n" +
			"An update never restarts the host, a recipe never changes the firewall. A run may take hours, and no signal ends\n" +
			"it: a package run that breaks off leaves the host half updated. Needs root.",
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
			timeout := stationrun.RunTimeout
			if network {
				timeout = stationrun.NetRunTimeout
				// Nobody reads the channel. Unlike an ignored signal, one that is caught here is not ignored by the programs a
				// run starts.
				signal.Notify(make(chan os.Signal, 1), syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
			}
			ctx, cancel := context.WithTimeout(c.Context(), timeout)
			defer cancel()
			r, err := newStationRunner(network, c.ErrOrStderr())
			if err != nil {
				return err
			}
			return r.ServeConn(ctx, unix)
		},
	}
	cmd.Flags().BoolVar(&network, "network", false, "run only the orders that need the network, updates and recipes")
	return cmd
}

// newStationRunner is the runner of this host without network or, with network, the one with it. Its registry holds the
// actions of its own groups and nothing else, so no order reaches another one whatever a permission says.
func newStationRunner(network bool, log io.Writer) (*stationrun.Runner, error) {
	services := hostservices.Reader{}
	registry, err := stationRunnerActions(network, services)
	if err != nil {
		return nil, err
	}
	return &stationrun.Runner{
		Check:    stationgate.System().Check,
		Network:  network,
		Packages: pkgmgr.SystemEnv(),
		Records:  stationrecords.Records{Dir: stationrun.DefaultDir, Now: time.Now},
		Services: services,
		Journal:  changeEnv.openJournal,
		Changes: func(j *hostchange.Journal, station string) *hostchange.Runner {
			return &hostchange.Runner{Registry: registry, Journal: j, Exec: hostchange.SystemExecutor{}, Now: time.Now, Station: station}
		},
		Log:     log,
		Allowed: serviceUIDs(),
	}, nil
}

func stationRunnerActions(network bool, services hostservices.Reader) (*hostchange.Registry, error) {
	all, registry := hostchange.NewRegistry(), hostchange.NewRegistry()
	err := errors.Join(hostchange.RegisterServiceActions(all, services), hostchange.RegisterPackageActions(all, pkgmgr.SystemEnv()),
		hostchange.RegisterRecipeActions(all, hostchange.RecipeHost{Env: pkgmgr.SystemEnv(), Services: services, Recipes: recipes.Default()}))
	for _, g := range stationperms.Groups() {
		if g == stationperms.GroupStacks {
			continue // the deploy service runs these
		}
		for _, id := range stationperms.Actions(g) {
			d, ok := all.Lookup(id)
			switch {
			case !ok:
				err = errors.Join(err, errors.New("the station runner has no action "+id))
			case stationperms.NeedsNetwork(id) == network:
				err = errors.Join(err, registry.Register(d))
			}
		}
	}
	return registry, err
}
