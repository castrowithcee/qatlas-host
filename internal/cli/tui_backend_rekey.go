package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

var _ tui.RekeyBackend = (*engineBackend)(nil)

func (b *engineBackend) RepoProbeChanged(ctx context.Context, url string) (control.RepoProbeResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.RepoProbeResult, error) { return c.RepoProbeChanged(ctx, url) })
}

func (b *engineBackend) RepoRekey(ctx context.Context, args control.RepoRekeyArgs) (control.RepoRekeyResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.RepoRekeyResult, error) { return c.RepoRekey(ctx, args) })
}
