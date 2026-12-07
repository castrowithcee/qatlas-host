package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// networkRemover removes the proxy network of a stack; *compose.Deployer implements it. Without one the
// network is left to the administrator, and the answer says so.
type networkRemover interface {
	RemoveProxyNetwork(ctx context.Context, st stacks.Stack, log compose.Logger) (string, error)
}

// networkRemoverOf returns the deployer as a networkRemover, or nil when it cannot remove a network.
func networkRemoverOf(d engine.Deployer) networkRemover {
	r, _ := d.(networkRemover)
	return r
}

// networkService answers the stack.network.* commands. It changes the file of the join and the network of
// the stack, never the compose files, and starts no run: a change takes effect at the next rollout.
type networkService struct {
	eng    *sourceSet
	store  *appnet.Store
	remove networkRemover
	log    *slog.Logger
}

const networkWhenNothing = "Nothing changed."

func registerNetworkCommands(r *control.Registry, eng *sourceSet, stateDir string, remove networkRemover, log *slog.Logger) error {
	s := &networkService{eng: eng, store: appnet.Open(stateDir), remove: remove, log: log}
	for name, cmd := range map[string]control.Command{
		control.StackNetworkShowCommand:  inStack(reading(s.handler(s.show)), stackField),
		control.StackNetworkJoinCommand:  inStack(changing(s.handler(s.join)), stackField),
		control.StackNetworkLeaveCommand: inStack(changing(s.handler(s.leave)), stackField),
		control.StackNetworkAdoptCommand: inStack(changing(s.handler(s.adopt)), stackField),
	} {
		if err := r.Register(name, cmd); err != nil {
			return err
		}
	}
	return nil
}

// handler decodes the arguments and loads the stack, then runs op on it.
func (s *networkService) handler(op func(ctx context.Context, st stacks.Stack, a control.StackNetworkArgs) (any, error)) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.StackNetworkArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !backup.ValidStack(a.Stack) {
			return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
		}
		if s.store == nil {
			return nil, control.NewError(control.CodeInternal, "the service has no state directory to keep the file of a join in")
		}
		st, err := s.eng.LoadStack(ctx, a.Stack)
		if err != nil {
			return nil, runsAnswer(err)
		}
		return op(ctx, st, a)
	}
}

// answer maps an error of the appnet package to a fixed answer; the reasons it names hold only names of the
// stack and its services.
func (s *networkService) answer(err error, what string) error {
	switch {
	case errors.Is(err, appnet.ErrNotJoinable), errors.Is(err, appnet.ErrNotAdoptable):
		return control.NewError(control.CodeInvalid, printable(err.Error()))
	case formatnum.Is(err):
		return control.NewError(control.CodeInternal, printable(err.Error()))
	}
	s.log.Warn("stack network", "action", what, "error", printable(err.Error()))
	return control.NewError(control.CodeInternal, "the join of the stack cannot be "+what+"; the service log has the cause")
}

// state reports the join of st as it is now.
func (s *networkService) state(st stacks.Stack) (control.StackNetworkResult, error) {
	status, err := s.store.Status(st)
	if err != nil {
		return control.StackNetworkResult{}, err
	}
	res := control.StackNetworkResult{
		Stack: printable(st.Name), State: string(status.State), Network: status.Network,
		Services: printableAll(status.Services), Problem: printable(status.Problem),
	}
	if status.State == appnet.StateFile {
		res.File = s.store.Path(st)
		// A file whose service cannot join has no lines to offer; Problem says why.
		if lines, err := appnet.Lines(st, status.Services[0]); err == nil {
			res.Lines = lines
		}
	}
	return res, nil
}

func (s *networkService) show(_ context.Context, st stacks.Stack, _ control.StackNetworkArgs) (any, error) {
	res, err := s.state(st)
	if err != nil {
		return nil, s.answer(err, "read")
	}
	return res, nil
}

func (s *networkService) join(_ context.Context, st stacks.Stack, a control.StackNetworkArgs) (any, error) {
	if a.Service == "" {
		return nil, control.NewError(control.CodeInvalid, "name the service that joins the network")
	}
	before, err := s.state(st)
	if err != nil {
		return nil, s.answer(err, "read")
	}
	if err := s.store.Set(st, a.Service); err != nil {
		return nil, s.answer(err, "written")
	}
	res, err := s.state(st)
	if err != nil {
		return nil, s.answer(err, "read")
	}
	res.Changed = before.State != res.State || !slices.Equal(before.Services, res.Services)
	if res.State == control.NetworkStateCompose {
		res.Notice = "The compose files of the stack already join " + printable(res.Network) + ", so qhost passes no file of its own. Nothing changes."
		return res, nil
	}
	res.Notice = fmt.Sprintf("Service %s will join the network %s at the next rollout of the stack ('qhost stack deploy %s' starts one). "+
		"The running containers are not touched before. At every rollout the network is created if it is missing, and docker compose gets the file as its last compose file.",
		printable(a.Service), printable(res.Network), printable(st.Name))
	return res, nil
}

func (s *networkService) leave(ctx context.Context, st stacks.Stack, _ control.StackNetworkArgs) (any, error) {
	before, err := s.state(st)
	if err != nil {
		return nil, s.answer(err, "read")
	}
	if err := s.store.Remove(st); err != nil {
		return nil, s.answer(err, "removed")
	}
	res := control.StackNetworkResult{Stack: before.Stack, State: control.NetworkStateNone, Network: before.Network, Lines: before.Lines}
	switch before.State {
	case control.NetworkStateNone:
		res.Notice = networkWhenNothing
		return res, nil
	case control.NetworkStateCompose:
		// The user's compose files hold the join; only they can end it.
		res.State, res.Services = control.NetworkStateCompose, before.Services
		res.Notice = "The join is in the compose files of the stack, which qhost never changes. Remove its lines there; qhost has no file of its own to remove."
		return res, nil
	}
	res.Changed = true
	res.Notice = "The join ends at the next rollout of the stack ('qhost stack deploy " + printable(st.Name) + "' starts one): docker compose is no longer given the file. " +
		"The service keeps its other networks. To keep the join, put the lines into the compose file of the stack."
	res.Note = s.removeNetwork(ctx, st)
	return res, nil
}

// removeNetwork removes the network and answers what the administrator has to do when that is not possible.
func (s *networkService) removeNetwork(ctx context.Context, st stacks.Stack) string {
	if s.remove == nil {
		return "The network " + appnet.NetworkName(st.Name) + " is left in place; remove it with 'docker network rm " + appnet.NetworkName(st.Name) + "' when no container uses it."
	}
	out := &projectLog{}
	note, err := s.remove.RemoveProxyNetwork(ctx, st, out)
	if err != nil {
		s.log.Warn("stack network", "action", "remove network", "error", printable(err.Error()))
		return printable(fmt.Sprintf("The file is removed, but removing the network %s failed: %s. Remove it with 'docker network rm %s' when no container uses it.",
			appnet.NetworkName(st.Name), out.reason(err), appnet.NetworkName(st.Name)))
	}
	return printable(note)
}

func (s *networkService) adopt(_ context.Context, st stacks.Stack, a control.StackNetworkArgs) (any, error) {
	before, err := s.state(st)
	if err != nil {
		return nil, s.answer(err, "read")
	}
	if err := s.store.Adopt(st, a.Service); err != nil {
		return nil, s.answer(err, "taken over")
	}
	res, err := s.state(st)
	if err != nil {
		return nil, s.answer(err, "read")
	}
	// The compose files still hold the join, so the state stays compose until the user removes the lines.
	res.File = s.store.Path(st)
	res.Changed = true
	service := a.Service
	if service == "" {
		service = before.Services[0]
	}
	res.Notice = "qhost keeps the join of " + printable(service) + " in its own file now. The compose file of the stack still holds the lines: remove them yourself, " +
		"and the join stays as qhost's file from the next rollout on."
	return res, nil
}
