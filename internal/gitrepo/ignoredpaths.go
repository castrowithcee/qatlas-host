package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// IgnoredPaths is IsIgnored for many paths with one git; it returns those the ignore rules cover.
func (r *Repo) IgnoredPaths(ctx context.Context, paths []string) (map[string]bool, error) {
	for _, p := range paths {
		if err := checkRepoPath(p); err != nil {
			return nil, err
		}
	}
	ignored := map[string]bool{}
	if len(paths) == 0 {
		return ignored, nil
	}
	out, err := r.runIO(ctx, true, maxStdout, nil, ioOptions{stdin: strings.NewReader(strings.Join(paths, "\x00") + "\x00")},
		"check-ignore", "--no-index", "-z", "--stdin")
	var failure *runFailure
	if err != nil && (!errors.As(err, &failure) || failure.code != 1) { // 1 says that none is ignored
		return nil, fmt.Errorf("check-ignore failed: %w", err)
	}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			ignored[p] = true
		}
	}
	return ignored, nil
}
