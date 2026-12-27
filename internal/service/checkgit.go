package service

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ignoredPaths is implemented by a WorkingCopy that can judge many paths at once; see gitrepo.Repo.IgnoredPaths.
type ignoredPaths interface {
	IgnoredPaths(ctx context.Context, paths []string) (map[string]bool, error)
}

// checkGit answers what the check of many stacks asks of git from one listing and one look at the ignore rules, so
// that it does not run git twice per stack. What it was not made for, it passes on.
type checkGit struct {
	stackcheck.Git
	tracked map[string][]string // by top-level folder
	ignored map[string]bool     // by path, for the paths asked
}

// checkGitOf returns the git for the check of the stacks of one working copy.
func checkGitOf(ctx context.Context, wc WorkingCopy, list []stacks.Stack) (stackcheck.Git, error) {
	bulk, ok := wc.(ignoredPaths)
	if !ok || len(list) < 2 || slices.ContainsFunc(list, func(st stacks.Stack) bool { return st.Folder == stacks.RootFolder }) {
		return wc, nil
	}
	files, err := wc.TrackedFiles(ctx, stacks.RootFolder)
	if err != nil {
		return wc, nil // more files than one answer of git holds, or its error comes again
	}
	g := checkGit{Git: wc, tracked: make(map[string][]string, len(list)), ignored: make(map[string]bool, len(list))}
	for _, f := range files {
		if top, _, nested := strings.Cut(f, "/"); nested {
			g.tracked[top] = append(g.tracked[top], f)
		}
	}
	ask := make([]string, len(list))
	for i, st := range list {
		ask[i] = path.Join(st.Folder, stacks.SecretsFile)
	}
	covered, err := bulk.IgnoredPaths(ctx, ask)
	if err != nil {
		return nil, err
	}
	for _, p := range ask {
		g.ignored[p] = covered[p]
	}
	return g, nil
}

func (g checkGit) TrackedFiles(_ context.Context, dir string) ([]string, error) {
	return g.tracked[dir], nil
}

func (g checkGit) IsIgnored(ctx context.Context, p string) (bool, error) {
	if ignored, ok := g.ignored[p]; ok {
		return ignored, nil
	}
	return g.Git.IsIgnored(ctx, p)
}
