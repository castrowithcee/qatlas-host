package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// RestoreFiles commits the state the files rels have in the commit from, without reading or changing them in the
// working copy (see gitrepo.Repo.RestorePaths), with who named in the message. A file that differs there is a local
// change afterwards, which keeps its stack out of every run. Unlike CommitChanges it takes a stack that does not load,
// because it commits nothing of the folder. It holds the run slot of each stack the files lie in and refuses with
// ErrRunActive. A rejected push is repeated once as in CommitChanges. It returns the commit, empty when the branch has
// the files in that state already.
func (e *Engine) RestoreFiles(ctx context.Context, from string, rels []string, who string) (string, error) {
	for _, rel := range rels {
		if err := cleanPath(rel); err != nil {
			return "", &gitrepo.PathError{Path: rel, Err: err}
		}
	}
	b, err := e.cfg.Source()
	if err != nil {
		return "", err
	}
	if err := e.lockCommand(ctx); err != nil {
		return "", err
	}
	defer e.lock.Unlock()
	e.refs.Lock()
	defer e.refs.Unlock()
	list, err := e.LoadStacks(b.Dir)
	if err != nil {
		return "", fmt.Errorf("read stacks: %w", err)
	}
	release, err := e.claimOwners(list, rels, "restore files")
	if err != nil {
		return "", err
	}
	defer release()
	paths := slices.Sorted(slices.Values(rels))
	message := fmt.Sprintf("Restore %s as committed before, by %s", strings.Join(paths, ", "), who)
	commit, err := b.Copy.RestorePaths(ctx, from, paths, list, message)
	if errors.Is(err, gitrepo.ErrPushRejected) {
		if _, err := e.catchUp(ctx, b.Copy); err != nil {
			return "", err
		}
		commit, err = b.Copy.RestorePaths(ctx, from, paths, list, message)
	}
	switch {
	case errors.Is(err, gitrepo.ErrUnchanged):
		return "", nil
	case err != nil:
		return "", err
	}
	e.cfg.Logger.Info("stack files restored in the repository", "commit", commit, "files", len(paths))
	e.Wake()
	return commit, nil
}

// claimOwners takes the run slot of every stack one of the files lies in; release gives them all up.
func (e *Engine) claimOwners(list []stacks.Stack, rels []string, label string) (release func(), err error) {
	var taken []func()
	release = func() {
		for _, r := range taken {
			r()
		}
	}
	for _, st := range list {
		if !slices.ContainsFunc(rels, func(p string) bool {
			folder, in, _ := gitrepo.ChangeOwner(gitrepo.Change{Path: p}, list)
			return in && folder == st.Folder
		}) {
			continue
		}
		r, err := e.claim(st.Name, label)
		if err != nil {
			release()
			return nil, err
		}
		taken = append(taken, r)
	}
	return release, nil
}
