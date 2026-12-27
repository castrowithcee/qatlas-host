package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// notRunningError is client.ErrNotRunning in words that tell what to do.
type notRunningError string

func (e notRunningError) Error() string { return string(e) }
func (e notRunningError) Unwrap() error { return client.ErrNotRunning }

// Committed returns the head of the working copy and those of the files that have a change since. The head is read first:
// a change committed in between then counts as committed.
func (s stackService) Committed(ctx context.Context, root string, files []string) (commit string, open []string, err error) {
	err = whenReady(ctx, func() error {
		var head control.RepoFetchResult
		if err := stackCall(ctx, client.CallTimeout, control.RepoFetchCommand, control.RepoFetchArgs{Dir: root}, &head); err != nil {
			return err
		}
		commit, open, err = head.Head, nil, nil
		var res control.SourceChangesResult
		if err := stackCall(ctx, client.CallTimeout, control.SourceChangesCommand, control.SourceChangesArgs{Path: root}, &res); err != nil {
			return err
		}
		if res.Truncated {
			return fmt.Errorf("%s has too many changes that are not committed to list them all", root)
		}
		for _, c := range res.Changes {
			if slices.Contains(files, c.Path) {
				open = append(open, c.Path)
			}
		}
		return nil
	})
	return commit, open, err
}

// stackIdleFor bounds the wait for a run under way. It is longer than stackRetryFor, because until then the undo cannot
// put a change by hand back into the folder.
var stackIdleFor = 10 * time.Minute

// Idle waits until nothing of the deploy service works on the stack, given that the uncommitted file guard keeps new
// runs from starting. The list of changes waits for a poll that read the folder before the guard was there, so the
// status after it misses no run. A service that is away for stackRetryFor has ended its runs, and its next start finds
// the guard.
func (stackService) Idle(ctx context.Context, root, stack, guard string) error {
	var away time.Time
	return whenReadyWithin(ctx, stackIdleFor, func() error {
		err := stackIdle(ctx, root, stack, guard)
		switch {
		case !errors.Is(err, client.ErrNotRunning):
			away = time.Time{}
			return err
		case away.IsZero():
			away = time.Now()
		case time.Since(away) >= stackRetryFor:
			return nil
		}
		return untilBack(err)
	})
}

func stackIdle(ctx context.Context, root, stack, guard string) error {
	changed, err := stackService{}.Changed(ctx, root, []string{guard})
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		return fmt.Errorf("the deploy service does not see %s/%s as a change that is not committed, so it would not hold back a run", root, guard)
	}
	var st control.StatusResult
	if err := stackCall(ctx, client.CallTimeout, control.StatusCommand, nil, &st); err != nil {
		return err
	}
	if slices.ContainsFunc(st.Engine.Stacks, func(s control.StackStatus) bool { return s.Name == stack && s.ActiveRun+s.Busy != "" }) {
		return control.NewError(control.CodeRunActive, "the deploy service still works on the stack "+stack)
	}
	return nil
}

// Restore commits the files as the commit has them. During an update of qhost the service may be away for a moment, or
// still be the previous version, which does not know the command and so commits nothing.
func (stackService) Restore(ctx context.Context, root, commit string, files []string) error {
	return whenReady(ctx, func() error {
		a := control.SourceRestoreFilesArgs{Path: root, Files: files, Commit: commit, SudoUID: uint32(changeEnv.sudoUID())}
		return untilBack(stackCall(ctx, remoteCallLimit, control.SourceRestoreFilesCommand, a, &control.SourceRestoreFilesResult{}))
	})
}

// untilBack lets whenReady also wait for a service that is away or of another version.
func untilBack(err error) error {
	var remote *control.Error
	if errors.Is(err, client.ErrNotRunning) || errors.As(err, &remote) && remote.Code == control.CodeUnknownCommand {
		return control.NewError(control.CodeBusy, err.Error())
	}
	return err
}
