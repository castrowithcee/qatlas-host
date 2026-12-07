package cli

import (
	"context"
	"net"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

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
			"(auth-events: login attempts over SSH since a point in time; ssh-keys: the fingerprints in the authorized_keys\n" +
			"files of all local users), writes the answer and ends. It refuses an unknown task and every input outside the\n" +
			"schema of its task, and its answer holds only the named fields, never a log line or a key. Each run writes one\n" +
			"line with the task and its outcome to standard error, which is the service log. Needs root.",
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
			return roothelper.New(c.ErrOrStderr()).Serve(ctx, conn, conn)
		},
	}
}
