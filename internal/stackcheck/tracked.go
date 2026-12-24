package stackcheck

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// withTracked returns the tracked files of the stack, from the repository root, and the stack knowing them, so that its
// data folders take no git of their own.
func withTracked(ctx context.Context, s stacks.Stack, git Git) (stacks.Stack, []string, error) {
	tracked, err := git.TrackedFiles(ctx, s.Folder)
	if err != nil || s.Folder == stacks.RootFolder {
		return s.WithTracked(tracked), tracked, err
	}
	below := make([]string, len(tracked))
	for i, p := range tracked {
		below[i] = strings.TrimPrefix(p, s.Folder+"/")
	}
	return s.WithTracked(below), tracked, nil
}
