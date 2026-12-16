package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ContainerStatsBackend is what the Resource use sections of the stack detail and the container detail need of a
// Backend: the stored history of the container resources of one stack.
type ContainerStatsBackend interface {
	ContainerStats(ctx context.Context, args control.ContainerStatsArgs) (control.ContainerStatsResult, error)
}

var _ ContainerStatsBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) ContainerStats(ctx context.Context, args control.ContainerStatsArgs) (res control.ContainerStatsResult, err error) {
	err = b.call(ctx, control.ContainerStatsCommand, args, &res)
	return res, err
}
