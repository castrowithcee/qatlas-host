package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// The changes of a stack folder reach the service that has the folder bound.

func (b *engineBackend) SourceChanges(ctx context.Context, path string) (control.SourceChangesResult, error) {
	return onFolder(b, ctx, path, false, func(c *tui.ChannelBackend) (control.SourceChangesResult, error) { return c.SourceChanges(ctx, path) })
}

func (b *engineBackend) SourceChangesAll(ctx context.Context) (control.SourceChangesAllResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.SourceChangesAllResult, error) { return c.SourceChangesAll(ctx) })
}

func (b *engineBackend) SourceDiff(ctx context.Context, path, file string) (control.SourceDiffResult, error) {
	return onFolder(b, ctx, path, false, func(c *tui.ChannelBackend) (control.SourceDiffResult, error) { return c.SourceDiff(ctx, path, file) })
}

func (b *engineBackend) SourceDiscard(ctx context.Context, path string, files []string) (control.SourceDiscardResult, error) {
	return onFolder(b, ctx, path, false, func(c *tui.ChannelBackend) (control.SourceDiscardResult, error) {
		return c.SourceDiscard(ctx, path, files)
	})
}

func (b *engineBackend) SourceCommit(ctx context.Context, args control.SourceCommitArgs) (control.SourceCommitResult, error) {
	return onFolder(b, ctx, args.Path, false, func(c *tui.ChannelBackend) (control.SourceCommitResult, error) { return c.SourceCommit(ctx, args) })
}

func (b *engineBackend) SourceAbort(ctx context.Context, args control.SourceAbortArgs) (control.SourceAbortResult, error) {
	return onFolder(b, ctx, args.Path, false, func(c *tui.ChannelBackend) (control.SourceAbortResult, error) { return c.SourceAbort(ctx, args) })
}

func (b *engineBackend) SourceResolve(ctx context.Context, args control.SourceResolveArgs) (control.SourceResolveResult, error) {
	return onFolder(b, ctx, args.Path, false, func(c *tui.ChannelBackend) (control.SourceResolveResult, error) { return c.SourceResolve(ctx, args) })
}

func (b *engineBackend) SourceCommitMerge(ctx context.Context, args control.SourceCommitMergeArgs) (control.SourceCommitMergeResult, error) {
	return onFolder(b, ctx, args.Path, false, func(c *tui.ChannelBackend) (control.SourceCommitMergeResult, error) {
		return c.SourceCommitMerge(ctx, args)
	})
}

func (b *engineBackend) SourceFollowRemote(ctx context.Context, args control.SourceFollowRemoteArgs) (control.SourceFollowRemoteResult, error) {
	return onFolder(b, ctx, args.Path, false, func(c *tui.ChannelBackend) (control.SourceFollowRemoteResult, error) {
		return c.SourceFollowRemote(ctx, args)
	})
}

func (b *engineBackend) SourceMergeRemote(ctx context.Context, args control.SourceMergeRemoteArgs) (control.SourceMergeRemoteResult, error) {
	return onFolder(b, ctx, args.Path, false, func(c *tui.ChannelBackend) (control.SourceMergeRemoteResult, error) {
		return c.SourceMergeRemote(ctx, args)
	})
}

var _ tui.ChangesBackend = (*engineBackend)(nil)
