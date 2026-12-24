package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// stackService lets the Stack block of the recipe actions reach the deploy service of the system engine.
type stackService struct{}

func init() {
	hostchange.SetStackService(stackService{})
	hostchange.SetRouteGateway(routes.ProxyGateway)
}

type stackEngineKey struct{}

// callStacksOf makes the deploy service of the engine t the one stackCall reaches. Only a step that was given its engine
// says so; every other one belongs to the system engine, whatever engine the command was routed to.
func callStacksOf(ctx context.Context, t engineTarget) context.Context {
	return context.WithValue(ctx, stackEngineKey{}, t)
}

func stackCall(ctx context.Context, limit time.Duration, command string, args, result any) error {
	t, _ := ctx.Value(stackEngineKey{}).(engineTarget)
	err := callFor(ctx, limit, t.endpoint(), command, args, result)
	if t.inst != nil && errors.Is(err, client.ErrNotRunning) {
		return fmt.Errorf("the deploy service for the rootless engine of %s is not running; start it with 'sudo systemctl start %s'", t.inst.User(), t.inst.Unit())
	}
	if errors.Is(err, client.ErrNotRunning) {
		return notRunningError("the deploy service is not running; set it up with 'sudo qhost deploy-service setup' and turn the area on with 'sudo qhost area enable deploy'")
	}
	return err
}

// source reads the source bound to root, nil when there is none.
func (stackService) source(ctx context.Context, root string) (*control.SourceStatus, error) {
	var res control.SourceListResult
	if err := stackCall(ctx, client.CallTimeout, control.SourceListCommand, nil, &res); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(res.Sources, func(s control.SourceStatus) bool { return s.Path == root })
	if i < 0 {
		return nil, nil
	}
	return &res.Sources[i], nil
}

func (s stackService) Bound(ctx context.Context, root string) (bool, error) {
	src, err := s.source(ctx, root)
	return src != nil, err
}

// Changed returns those of the files that the service lists as uncommitted changes of the source.
func (stackService) Changed(ctx context.Context, root string, files []string) ([]string, error) {
	var changes control.SourceChangesResult
	if err := stackCall(ctx, client.CallTimeout, control.SourceChangesCommand, control.SourceChangesArgs{Path: root}, &changes); err != nil {
		return nil, err
	}
	var out []string
	for _, c := range changes.Changes {
		if slices.Contains(files, c.Path) {
			out = append(out, c.Path)
		}
	}
	return out, nil
}

// Commit commits the changed ones of the files, as the person behind sudo; with none changed it does nothing. With
// confirmed no limit on new stacks holds back the stacks they lie in. The head it commits at is the one the working
// copy has now, read through repo.fetch: the head of the source list is the one of the last poll, which a commit made
// with git outside the service leaves behind for a whole interval. It asks again when the head moved meanwhile.
func (s stackService) Commit(ctx context.Context, root string, files []string, confirmed bool) error {
	return whenReady(ctx, func() error {
		src, err := s.source(ctx, root)
		if err != nil {
			return err
		}
		if src == nil {
			return fmt.Errorf("%s is not a source of the deploy service", root)
		}
		var head control.RepoFetchResult
		if err := stackCall(ctx, client.CallTimeout, control.RepoFetchCommand, control.RepoFetchArgs{Dir: root}, &head); err != nil {
			return err
		}
		want, err := s.Changed(ctx, root, files)
		if err != nil || len(want) == 0 {
			return err
		}
		a := control.SourceCommitArgs{Path: root, Files: want, Head: head.Head, SudoUID: uint32(changeEnv.sudoUID()), ConfirmStacks: confirmed}
		err = stackCall(ctx, remoteCallLimit, control.SourceCommitCommand, a, &control.SourceCommitResult{})
		var remote *control.Error
		if confirmed && errors.As(err, &remote) && remote.Code == control.CodeBadRequest {
			// An older service refuses an argument it does not know, and holds no stack back.
			a.ConfirmStacks = false
			err = stackCall(ctx, remoteCallLimit, control.SourceCommitCommand, a, &control.SourceCommitResult{})
		}
		return err
	})
}

// Release unbinds the source; the folder stays.
func (stackService) Release(ctx context.Context, root string) error {
	return stackCall(ctx, client.CallTimeout, control.SourceRemoveCommand, control.SourceRemoveArgs{Path: root}, &control.SourceRemoveResult{})
}

// Stop stops the stack; a stack the service does not know is already not running. It waits for a run that is
// active, such as the one a commit of the routes starts.
func (stackService) Stop(ctx context.Context, name string) error {
	return whenReady(ctx, func() error {
		err := stackCall(ctx, control.StackActionTimeout, control.StackStopCommand, control.StackActionArgs{Stack: name}, &control.StackActionResult{})
		var remote *control.Error
		if errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack {
			return nil
		}
		return err
	})
}

// stackRetryEvery and stackRetryFor bound how long a call that needs the stack waits for its first run: right after
// the commit the service may not know the stack yet or may still be running it.
var (
	stackRetryEvery = 2 * time.Second
	stackRetryFor   = 3 * time.Minute
)

// whenReady repeats call while the service says the stack is unknown, busy or running.
func whenReady(ctx context.Context, call func() error) error {
	return whenReadyWithin(ctx, stackRetryFor, call)
}

func whenReadyWithin(ctx context.Context, limit time.Duration, call func() error) error {
	deadline := time.Now().Add(limit)
	for {
		err := call()
		var remote *control.Error
		retry := errors.As(err, &remote) && slices.Contains([]string{control.CodeNoSuchStack, control.CodeBusy, control.CodeRunActive, control.CodeHeadMoved}, remote.Code)
		if !retry || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(stackRetryEvery):
		}
	}
}

// Start starts a run of the stack. A run that is active is the one the commit before started, so it is not waited for.
func (stackService) Start(ctx context.Context, stack string) error {
	return whenReady(ctx, func() error {
		err := stackCall(ctx, remoteCallLimit, control.DeployCommand, control.DeployArgs{Stack: stack}, &control.DeployResult{})
		var remote *control.Error
		if errors.As(err, &remote) && remote.Code == control.CodeRunActive {
			return nil
		}
		return err
	})
}

// SetSecret writes one key of secrets.env of the stack through the service, which keeps it out of Git.
func (stackService) SetSecret(ctx context.Context, stack, key, value string) error {
	return whenReady(ctx, func() error {
		return stackCall(ctx, client.CallTimeout, control.SecretSetCommand, control.SecretSetArgs{Stack: stack, Key: key, Value: value}, &control.SecretResult{})
	})
}

// Deploy starts a run of the stack, so that it uses the secrets written before.
func (stackService) Deploy(ctx context.Context, stack string) error {
	return whenReady(ctx, func() error {
		return stackCall(ctx, remoteCallLimit, control.DeployCommand, control.DeployArgs{Stack: stack}, &control.DeployResult{})
	})
}

// JoinProxyNetwork joins the service to the network of its stack with the proxy, through the command of the
// service, and says where the join is held.
func (stackService) JoinProxyNetwork(ctx context.Context, stack, service string) (string, error) {
	var res control.StackNetworkResult
	err := stackCall(ctx, client.CallTimeout, control.StackNetworkJoinCommand, control.StackNetworkArgs{Stack: stack, Service: service}, &res)
	return res.State, err
}
