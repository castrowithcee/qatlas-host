package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ContainerMetricsBackend is what the retention field of the container metrics in Settings > General needs of a
// Backend: the setting of one deploy service, the one WithEngine names.
type ContainerMetricsBackend interface {
	ContainerMetricsSettings(ctx context.Context) (control.ContainerMetricsSettings, error)
}

var _ ContainerMetricsBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) ContainerMetricsSettings(ctx context.Context) (res control.ContainerMetricsSettings, err error) {
	err = b.call(ctx, control.ContainerMetricsSettingsCommand, nil, &res)
	return res, err
}
