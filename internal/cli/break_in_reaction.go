package cli

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/breakinrun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

func newBreakInReactionCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "break-in-reaction",
		Short:  "Answer one suspicion of a break-in on the connection systemd hands over",
		Hidden: true,
		Long: "break-in-reaction is what the unit of the automatic reaction starts as root for each connection on\n" +
			breakinrun.DefaultSocket + ", with the connection as standard input and output. It reads one order and\n" +
			"ends once that is done. An order only names a login by its account, address and time. The reaction reads the login, its\n" +
			"session and the failed logins or bans of its address in the 24 hours before from the journal of the system and the\n" +
			"blocking tools itself, and does nothing if they do not show a suspicion, if the login is older than 10 minutes, if\n" +
			breakin.SettingFile + " does not switch the reaction on, or if the address is known or belongs to\n" +
			"this host. It then blocks the address for the time of that file and ends the session, through the journal and the rules\n" +
			"of 'qhost host apply', and knows no other action. Each login is answered once and at most 10 in an hour, counted below\n" +
			breakinrun.DefaultDir + " before anything runs. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			const byHand = "The unit of the reaction starts it for each suspicion; it is not run by hand."
			if os.Geteuid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "the reaction to a suspicion needs root", NextStep: byHand}
			}
			conn, err := net.FileConn(os.Stdin)
			unix, ok := conn.(*net.UnixConn)
			if err != nil || !ok {
				return &cli.Failure{Code: output.CodeUsage, Message: "the reaction to a suspicion runs only on a connection of its socket", Cause: err, NextStep: byHand}
			}
			defer func() { _ = unix.Close() }()
			ctx, cancel := context.WithTimeout(c.Context(), breakinrun.RunTimeout)
			defer cancel()
			r, err := newBreakInReaction(c.ErrOrStderr())
			if err != nil {
				return err
			}
			return r.ServeConn(ctx, unix)
		},
	}
}

// newBreakInReaction is the reaction of this host. Its registry holds the block of an address and the end of a session and
// nothing else, so no order reaches another action. Nobody is behind its changes, so no login counts as an own one.
func newBreakInReaction(log io.Writer) (*breakinrun.Runner, error) {
	login := hostchange.DefaultLoginHost()
	login.Nobody = true
	address := hostchange.DefaultAddressHost()
	address.Login = login
	registry := hostchange.NewRegistry()
	if err := errors.Join(hostchange.RegisterSessionActions(registry, login), hostchange.RegisterAddressActions(registry, address)); err != nil {
		return nil, err
	}
	return &breakinrun.Runner{
		Setting: readReactionSetting,
		Known: func() ([]string, error) {
			return breakinrun.ReadKnown(filepath.Join(control.HostEndpoint().Dir, breakinrun.KnownFile))
		},
		Own:     address.Own,
		Logins:  roothelper.New(log).Logins,
		Banned:  hostchange.BannedBetween,
		Runs:    breakinrun.Runs{Dir: breakinrun.DefaultDir},
		Journal: changeEnv.openJournal,
		Changes: func(j *hostchange.Journal) *hostchange.Runner {
			return &hostchange.Runner{Registry: registry, Journal: j, Exec: hostchange.SystemExecutor{}, Now: time.Now, Automatic: true}
		},
		Now:     time.Now,
		Log:     log,
		Allowed: serviceUIDs(),
	}, nil
}
