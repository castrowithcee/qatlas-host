package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// RekeyBackend is what replacing the pinned host key of a git server needs of a Backend. RepoRekey needs root.
type RekeyBackend interface {
	RepoProbeChanged(ctx context.Context, url string) (control.RepoProbeResult, error)
	RepoRekey(ctx context.Context, args control.RepoRekeyArgs) (control.RepoRekeyResult, error)
}

var _ RekeyBackend = (*ChannelBackend)(nil)

// RepoProbeChanged reads the host key like RepoProbe and, where the host is pinned with another key, answers
// with both keys instead of the host key error.
func (b *ChannelBackend) RepoProbeChanged(ctx context.Context, url string) (res control.RepoProbeResult, err error) {
	err = client.Do(ctx, b.endpoint, remoteCallLimit, control.RepoProbeCommand, control.RepoProbeArgs{URL: url, AllowChanged: true}, &res)
	return res, err
}

func (b *ChannelBackend) RepoRekey(ctx context.Context, args control.RepoRekeyArgs) (res control.RepoRekeyResult, err error) {
	err = client.Do(ctx, b.endpoint, remoteCallLimit, control.RepoRekeyCommand, args, &res)
	return res, err
}
