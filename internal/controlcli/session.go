package controlcli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
)

// Session answers many commands on an own control station that its caller opens and locks, for an interface that stays
// open. Its methods wait for the network. Once the station is locked they fail.
type Session struct{ own }

// NewSession is the session on st, whose work ends with ctx.
func NewSession(ctx context.Context, st *ownstation.Station) *Session {
	return &Session{own{env: Env{Secrets: &redact.Redactor{}}, station: st, ctx: ctx}}
}

// Open does nothing, since the caller opened the station.
func (s *Session) Open(*cobra.Command, bool) error { return nil }

// Close does nothing, since the caller locks the station.
func (s *Session) Close() {}

// ControlHosts reads the results of the latest round, or asks the hosts now with refresh.
func (s *Session) ControlHosts(_ context.Context, refresh bool) (control.HostsResult, error) {
	core, err := s.station.Core()
	if err != nil {
		return control.HostsResult{}, err
	}
	return core.Hosts.Hosts(refresh)
}

func (s *Session) ControlProposals(ctx context.Context, host string) (res control.ControlProposalsResult, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlProposalsCommand, control.ControlProposalsArgs{Host: host}, &res)
	return res, err
}

func (s *Session) ControlPropose(ctx context.Context, a control.ControlProposeArgs) (res control.StationProposal, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlProposeCommand, a, &res)
	return res, err
}

func (s *Session) ControlProposeProfile(ctx context.Context, a control.ProfileProposeArgs) (res control.ProfileProposeResult, err error) {
	command := control.ControlProfileProposeCommand
	if len(a.Direct) > 0 {
		command = control.ControlProfileAssignCommand
	}
	err = s.Run(ctx, control.ControlProfileTimeout, command, a, &res)
	return res, err
}

func (s *Session) ControlWithdraw(ctx context.Context, a control.ControlWithdrawArgs) (res control.StationProposal, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlWithdrawCommand, a, &res)
	return res, err
}

func (s *Session) ControlPermissions(ctx context.Context, host string) (res control.StationPermissionsResult, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlPermissionsCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (s *Session) ControlStationKey(ctx context.Context, host string) (res control.ControlStationKeyResult, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlStationKeyCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (s *Session) ControlOrders(ctx context.Context, host string) (res control.StationOrdersResult, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlOrdersCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (s *Session) ControlStackAllowed(ctx context.Context, host string) (res control.StationStackAllowedResult, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlStackAllowedCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (s *Session) ControlStackOrders(ctx context.Context, host string) (res control.StationStackOrdersResult, err error) {
	err = s.Run(ctx, control.CoupledTimeout, control.ControlStackOrdersCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (s *Session) ControlMovePreview(ctx context.Context, a control.ControlMovePreviewArgs) (res control.ControlMovePreview, err error) {
	err = s.Run(ctx, control.ControlMovePreviewTimeout, control.ControlMovePreviewCommand, a, &res)
	return res, err
}

func (s *Session) ControlMoveStart(ctx context.Context, a control.ControlMovePreviewArgs) (res control.ControlMove, err error) {
	err = s.Run(ctx, control.ControlMoveTimeout, control.ControlMoveStartCommand, a, &res)
	return res, err
}

func (s *Session) ControlMoveList(ctx context.Context) (res control.ControlMoveList, err error) {
	err = s.Run(ctx, control.ControlMoveTimeout, control.ControlMoveListCommand, struct{}{}, &res)
	return res, err
}

func (s *Session) ControlMoveShow(ctx context.Context, id string) (control.ControlMove, error) {
	return s.moveCommand(ctx, control.ControlMoveShowCommand, id)
}

func (s *Session) ControlMoveContinue(ctx context.Context, id string) (control.ControlMove, error) {
	return s.moveCommand(ctx, control.ControlMoveContinueCommand, id)
}

func (s *Session) ControlMoveCancel(ctx context.Context, id string) (control.ControlMove, error) {
	return s.moveCommand(ctx, control.ControlMoveCancelCommand, id)
}

func (s *Session) moveCommand(ctx context.Context, command, id string) (res control.ControlMove, err error) {
	err = s.Run(ctx, control.ControlMoveTimeout, command, control.ControlMoveArgs{ID: id}, &res)
	return res, err
}

// Command runs a command of 'qhost control' in this process, args beginning with control, and hands it secret as standard
// input. It returns what the command printed, and its failure, a *cli.Failure with a next step.
func (s *Session) Command(args []string, secret []byte) (out []byte, err error) {
	root := &cobra.Command{Use: "qhost"}
	program, err := cobracli.New(root, cobracli.Options{Version: "v0.0.0", Redactor: s.env.Secrets})
	if err != nil {
		return nil, err
	}
	env := s.env
	env.Choose = func(*cobra.Command, string) (Backend, error) { return s, nil }
	env.Terminal = Terminal{Stdin: func() io.Reader { return bytes.NewReader(secret) }, IsTerminal: func(*os.File) bool { return false }}
	group := &cobra.Command{Use: "control"}
	group.AddCommand(Commands(program, env)...)
	root.AddCommand(group)
	keepFailure(group, &err)
	root.SetContext(s.ctx)
	var stdout, stderr bytes.Buffer
	if code := program.Execute(args, &stdout, &stderr); code != cli.ExitSuccess && err == nil {
		// The arguments of the interface are fixed, so only a mistake in it comes here.
		err = errors.New(strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), err
}

// keepFailure puts the error of the command below c that runs into err, since the program only prints it.
func keepFailure(c *cobra.Command, err *error) {
	if run := c.RunE; run != nil {
		c.RunE = func(c *cobra.Command, args []string) error { *err = run(c, args); return *err }
	}
	for _, sub := range c.Commands() {
		keepFailure(sub, err)
	}
}

var _ Backend = (*Session)(nil)
