package engine

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrRemovalRefused means a removal did not start because of the state of the working copy; nothing was removed
// and the error carries the reason.
var ErrRemovalRefused = errors.New("the stack cannot be removed now")

// ErrPushUnclear means a push failed and the remote could not be asked whether it took the commit.
var ErrPushUnclear = errors.New("the push failed and the remote does not answer, so it is unknown whether it took the commit")

// StackRemover is the git layer of a removal; *gitrepo.Repo implements it.
type StackRemover interface {
	RemoveStackCommit(ctx context.Context, folder, settings, message string) (string, error)
	HoldsStack(ctx context.Context, commit, folder, settings string) (inFolder, hasSettings bool, err error)
	UnstageStack(ctx context.Context, folder, settings string) error
}

var _ StackRemover = (*gitrepo.Repo)(nil)

// RemovalTarget names what git has of a stack that is removed. Folder is its folder in the repository, "" when no
// folder is the stack's any more. Landed is the commit of an earlier attempt that did not finish, "" when there is
// none. Local is a source without a remote.
type RemovalTarget struct {
	Name, Folder, Landed string
	Local                bool
}

func (t RemovalTarget) settings() string { return stacks.SettingsPath(t.Name) }

// RemovalFacts are what the working copy says about a removal, without a fetch. Changes are the uncommitted
// changes that would be lost. Commit tells that the branch as last fetched still has the folder or the settings,
// InSettings that it has the settings, Follow that the working copy does.
type RemovalFacts struct {
	Changes                    []Change
	Commit, InSettings, Follow bool
}

func (e *Engine) remover() (Binding, StackRemover, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return b, nil, err
	}
	wc, ok := b.Copy.(StackRemover)
	if !ok {
		return b, nil, ErrNoDeployer
	}
	return b, wc, nil
}

// RemovalFacts reads the facts for t and changes nothing.
func (e *Engine) RemovalFacts(ctx context.Context, t RemovalTarget) (RemovalFacts, error) {
	var out RemovalFacts
	b, wc, err := e.remover()
	if err != nil {
		return out, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return out, err
	}
	defer e.lock.Unlock()
	status, err := b.Copy.Status(ctx)
	if err != nil {
		return out, err
	}
	list, _ := e.LoadStacks(b.Dir)
	for _, c := range status {
		if _, _, own := gitrepo.ChangeOwner(c, list); own || gitrepo.IsDeleted(c.Code) || !t.holds(c.Path) {
			continue
		}
		out.Changes = append(out.Changes, Change{Path: c.Path, Kind: kindOf(c.Code), Stack: t.Name})
	}
	head, err := b.Copy.Head(ctx)
	if err != nil {
		return out, err
	}
	remote, err := b.Copy.RemoteHead(ctx)
	if err != nil {
		return out, err
	}
	inFolder, inSettings, err := wc.HoldsStack(ctx, head, t.Folder, t.settings())
	if err != nil {
		return out, err
	}
	out.Follow = inFolder || inSettings
	landed, err := landedIn(ctx, b.Copy, t.Landed, remote)
	if err != nil || landed {
		return out, err
	}
	inFolder, out.InSettings, err = wc.HoldsStack(ctx, remote, t.Folder, t.settings())
	out.Commit = inFolder || out.InSettings
	return out, err
}

// holds tells whether the repository path p belongs to the stack.
func (t RemovalTarget) holds(p string) bool {
	switch {
	case p == t.settings():
		return true
	case t.Folder == stacks.RootFolder:
		return p != stacks.SettingsTop && !strings.HasPrefix(p, stacks.SettingsTop+"/")
	}
	return t.Folder != "" && strings.HasPrefix(p, t.Folder+"/")
}

func landedIn(ctx context.Context, wc WorkingCopy, landed, commit string) (bool, error) {
	if landed == "" {
		return false, nil
	}
	return wc.IsAncestor(ctx, landed, commit)
}

// FolderReturned tells whether folder is in the working copy again by a commit after landed, the commit that
// deleted it: it then belongs to somebody else and no longer to the removal.
func (e *Engine) FolderReturned(ctx context.Context, folder, landed string) (bool, error) {
	b, wc, err := e.remover()
	if err != nil || landed == "" || folder == "" {
		return false, err
	}
	head, err := b.Copy.Head(ctx)
	if err != nil {
		return false, err
	}
	if ok, err := b.Copy.IsAncestor(ctx, landed, head); err != nil || !ok {
		return false, err
	}
	in, _, err := wc.HoldsStack(ctx, head, folder, stacks.SettingsPath("x"))
	return in, err
}

// ExternalVolumes tells which volumes a stack that left the repository declared external, from its files at the commit
// it last ran at; known is false when the history does not tell.
func (e *Engine) ExternalVolumes(ctx context.Context, name, folder string) (names []string, known bool, err error) {
	b, err := e.cfg.Source()
	if err != nil {
		return nil, false, err
	}
	st, _, err := e.Stack(name)
	if err != nil {
		return nil, false, err
	}
	commit := st.Deployed
	if commit == "" && st.LastRun != nil {
		commit = st.LastRun.Commit
	}
	if commit == "" {
		return nil, false, nil
	}
	settings, err := b.Copy.FileAt(ctx, commit, stacks.SettingsPath(name))
	if err != nil {
		return nil, false, nil
	}
	names, known = stacks.ExternalVolumes(func(file string) ([]byte, error) {
		return b.Copy.FileAt(ctx, commit, path.Join(folder, file))
	}, settings)
	return names, known, nil
}

// Removal is a removal under way. It holds the run slot of the stack from BeginRemoval to Close, so that no run
// and no other work on the stack starts, and between its steps a hold on the working copy, so that nobody moves it.
type Removal struct {
	e    *Engine
	b    Binding
	wc   StackRemover
	t    RemovalTarget
	held bool
	// Imported says that the removal takes an import back: nothing is remembered of the stack, so that it can be
	// imported again.
	Imported bool
}

// BeginRemoval takes the run slot of the stack; ErrRunActive while a run or other work has it.
func (e *Engine) BeginRemoval(ctx context.Context, t RemovalTarget) (*Removal, error) {
	b, wc, err := e.remover()
	if err != nil {
		return nil, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return nil, err
	}
	defer e.lock.Unlock()
	if err := b.blocked(t.Name); err != nil {
		return nil, err
	}
	if _, err := e.claim(t.Name, "stack remove"); err != nil {
		return nil, err
	}
	return &Removal{e: e, b: b, wc: wc, t: t, held: true}, nil
}

// Close frees the run slot.
func (r *Removal) Close() {
	r.e.countClaim(r.t.Name)
	r.e.free(r.t.Name, r.held)
}

// exclusive gives up the hold and returns with the working-copy lock held once no run relies on the working copy.
func (r *Removal) exclusive(ctx context.Context) error {
	if r.held {
		r.e.releaseHold()
		r.held = false
	}
	wctx, cancel := context.WithTimeout(ctx, r.e.cfg.LockWait)
	defer cancel()
	err := r.e.exclusive(wctx)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return &BusyError{Runs: slices.DeleteFunc(r.e.activeStacks(), func(n string) bool { return n == r.t.Name })}
	}
	return err
}

// Commit publishes the deletion of the folder and the settings file before anything is removed: one commit with
// nothing else in it, on the freshly fetched branch, pushed as a fast-forward and once more after a rejection. A
// failure therefore leaves the host as it was. The working copy does not follow yet, see Follow. It returns the
// commit, "" when the branch has neither any more. A source without a remote commits in Follow instead, because
// its commit moves the working copy at once. Afterwards the stack carries the stopped mark, so nothing starts it
// even if the service ends before Follow.
func (r *Removal) Commit(ctx context.Context, message string) (string, error) {
	if err := r.exclusive(ctx); err != nil {
		return "", err
	}
	defer func() { r.held = true; r.e.share() }()
	r.e.refs.Lock()
	defer r.e.refs.Unlock()
	wc := r.b.Copy
	if c, err := wc.Conflict(ctx); err != nil {
		return "", err
	} else if c.Open() {
		return "", fmt.Errorf("%w: a merge or another Git operation is open in the working copy; finish it or take it back with 'qhost source abort' first", ErrRemovalRefused)
	}
	commit := ""
	if !r.t.Local {
		var err error
		if commit, err = r.publish(ctx, message); err != nil {
			return "", err
		}
	}
	now := r.e.cfg.Clock.Now().UTC()
	err := r.e.update(func(s State) (State, error) {
		s = normalize(s)
		if cur, ok := s.Stacks[r.t.Name]; ok && cur.Stopped == nil {
			cur.Stopped = &Hold{Since: now}
			s.Stacks[r.t.Name] = cur
		}
		return s, nil
	})
	return commit, err
}

// publish builds and pushes the commit. The caller has the working copy to itself and holds the ref lock.
func (r *Removal) publish(ctx context.Context, message string) (string, error) {
	wc := r.b.Copy
	for attempt := 1; ; attempt++ {
		behind, landed, err := r.fetched(ctx)
		if err != nil || landed {
			return "", err
		}
		c, err := r.wc.RemoveStackCommit(ctx, r.t.Folder, r.t.settings(), message)
		switch {
		case errors.Is(err, gitrepo.ErrUnchanged):
			return "", nil
		case err != nil:
			return "", fmt.Errorf("commit: %w", err)
		case r.t.Folder == stacks.RootFolder && behind:
			// Everything at the root counts as the stack, so files nobody has seen here yet would go with it.
			return "", fmt.Errorf("%w: the branch has commits the working copy does not have yet; let qhost fetch them first ('qhost source fetch')", ErrRemovalRefused)
		}
		err = wc.Push(ctx, c)
		if err == nil {
			return c, nil
		}
		if errors.Is(err, gitrepo.ErrPushRejected) && attempt == 1 {
			continue
		}
		return c, r.pushFailed(ctx, c, err)
	}
}

// fetched brings the branch up to date and tells whether the working copy is behind it and whether it has the commit
// of an earlier attempt already.
func (r *Removal) fetched(ctx context.Context) (behind, landed bool, err error) {
	wc := r.b.Copy
	if err := wc.Fetch(ctx); err != nil {
		return false, false, fmt.Errorf("fetch: %w", err)
	}
	head, err := wc.Head(ctx)
	if err != nil {
		return false, false, err
	}
	remote, err := wc.RemoteHead(ctx)
	if err != nil {
		return false, false, err
	}
	if landed, err = landedIn(ctx, wc, r.t.Landed, remote); err != nil || landed {
		return false, landed, err
	}
	if ok, err := wc.IsAncestor(ctx, head, remote); err != nil || !ok {
		return false, false, errors.Join(errDiverged, err)
	}
	return head != remote, false, nil
}

// pushFailed judges a push that reported an error: nil when the remote took the commit all the same.
func (r *Removal) pushFailed(ctx context.Context, c string, cause error) error {
	var refused *gitrepo.RemoteRejectedError
	if errors.Is(cause, gitrepo.ErrPushRejected) || errors.As(cause, &refused) {
		return cause
	}
	wc := r.b.Copy
	if err := wc.Fetch(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrPushUnclear, cause)
	}
	remote, err := wc.RemoteHead(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPushUnclear, cause)
	}
	if ok, err := landedIn(ctx, wc, c, remote); err == nil && ok {
		return nil
	}
	return cause
}

// Follow brings the working copy to the branch once the folder and the settings file are gone from the disk, so it
// deletes no file itself, and leaves of the stack's state only what its history needs: the runs, the last run and
// the mark that it is removed. A source without a remote gets its commit here, which Follow returns.
func (r *Removal) Follow(ctx context.Context, message string) (string, error) {
	if err := r.exclusive(ctx); err != nil {
		return "", err
	}
	defer r.e.lock.Unlock()
	r.e.refs.Lock()
	defer r.e.refs.Unlock()
	if err := r.wc.UnstageStack(ctx, r.t.Folder, r.t.settings()); err != nil {
		return "", err
	}
	commit, err := r.landLocal(ctx, message)
	if err != nil {
		return "", err
	}
	wc := r.b.Copy
	head, err := wc.Head(ctx)
	if err != nil {
		return commit, err
	}
	remote, err := wc.RemoteHead(ctx)
	if err != nil {
		return commit, err
	}
	if head != remote {
		if err := wc.FastForward(ctx, remote); err != nil {
			return commit, fmt.Errorf("fast-forward: %w", err)
		}
	}
	err = r.forget()
	r.e.Wake()
	return commit, err
}

// landLocal commits the deletion in a source without a remote, "" when that was done before or is not needed. The
// caller has the working copy to itself.
func (r *Removal) landLocal(ctx context.Context, message string) (string, error) {
	if !r.t.Local {
		return "", nil
	}
	head, err := r.b.Copy.Head(ctx)
	if err != nil {
		return "", err
	}
	if landed, err := landedIn(ctx, r.b.Copy, r.t.Landed, head); err != nil || landed {
		return "", err
	}
	c, err := r.wc.RemoveStackCommit(ctx, r.t.Folder, r.t.settings(), message)
	if errors.Is(err, gitrepo.ErrUnchanged) {
		return "", nil
	}
	if err == nil {
		err = r.b.Copy.Push(ctx, c)
	}
	if err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	return c, nil
}

// forget leaves of the state of the stack what its history needs.
func (r *Removal) forget() error {
	if r.Imported {
		return r.e.setStack(r.t.Name, nil)
	}
	return r.e.update(func(s State) (State, error) {
		s = normalize(s)
		if cur, ok := s.Stacks[r.t.Name]; ok {
			left := StackState{Folder: cur.Folder, LastRun: cur.LastRun, Removed: true}
			left.Findings = []Finding{r.e.removedFinding(left, r.t.Name, nil, nil)}
			s.Stacks[r.t.Name] = left
		}
		return s, nil
	})
}
