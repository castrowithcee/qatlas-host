package cli

import (
	"context"
	"errors"
	"net"
	"os"
	"os/user"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

const rootHelperCommand = "root-helper"

func newRootHelperCommand() *cobra.Command {
	return &cobra.Command{
		Use:    rootHelperCommand,
		Short:  "Run one task of the root helper on the connection systemd hands over",
		Hidden: true,
		Long: "root-helper is what the helper unit starts as root for each connection on " + roothelper.DefaultSocket + ",\n" +
			"with the connection as standard input and output. It reads one request, runs exactly one task of its fixed list\n" +
			"(auth-events: login attempts over SSH since a point in time; oom-events: the processes the kernel ended for\n" +
			"lack of memory since a point in time, with time, program and service; ssh-keys: the fingerprints in the authorized_keys\n" +
			"files of all local users; station-pair: the line of a control station with its key in place of its valid\n" +
			"invitation in " + control.StationKeysFile + "; station-sweep: the removal of the expired invitations there),\n" +
			"writes the answer and ends. It refuses an unknown task and every input outside the\n" +
			"schema of its task, and its answer holds only the named fields, never a log line or a key. It first checks that root\n" +
			"or the host service's user is on the other end of the connection and lowers its capabilities to those of the\n" +
			"task. Each run writes one line with the task and its outcome to standard error, which is the service log.\n" +
			"Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if os.Geteuid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "the root helper needs root",
					NextStep: "The helper unit starts it for each request; it is not run by hand."}
			}
			conn, err := net.FileConn(os.Stdin)
			if err != nil {
				return &cli.Failure{Code: output.CodeUsage, Message: "the root helper runs only on a connection of its socket", Cause: err,
					NextStep: "The helper unit starts it for each request; it is not run by hand."}
			}
			defer conn.Close()
			// A client that never ends its request must not keep the process.
			_ = conn.SetDeadline(time.Now().Add(roothelper.Timeout))
			ctx, cancel := context.WithTimeout(c.Context(), roothelper.Timeout)
			defer cancel()
			h := roothelper.New(c.ErrOrStderr(), serviceUIDs()...)
			h.Stations = helperStations{}
			return h.ServeConn(ctx, conn)
		},
	}
}

// serviceUIDs is the user ID of the host service's user, who may order tasks besides root. A host without that
// user admits root only.
func serviceUIDs() []uint32 {
	u, err := user.Lookup(control.HostEndpoint().ServiceUser)
	if err != nil {
		return nil
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil
	}
	return []uint32{uint32(uid)}
}

// helperStations gives the root helper the key file of the control stations through the host changes, which write
// it one way for all, and turns their refusals into those of the helper.
type helperStations struct{}

func (helperStations) Pair(id, key string, now time.Time) error {
	err := hostchange.PairStation(id, key, now)
	switch {
	case errors.Is(err, hostchange.ErrNoInvitation):
		return roothelper.ErrNoInvitation
	case errors.Is(err, hostchange.ErrKeyInUse):
		return roothelper.ErrKeyInUse
	}
	return err
}

func (helperStations) Sweep(now time.Time) ([]string, error) { return hostchange.SweepInvitations(now) }
