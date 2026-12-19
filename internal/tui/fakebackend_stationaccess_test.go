package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// accessBackend adds the switches of rootless instances, by engine, to a fake Backend; an instance not listed always
// answers, so it has no switch.
type accessBackend struct {
	*fakeBackend
	access map[string]control.StationAccessInfo
}

func (b accessBackend) StationAccess(ctx context.Context) (control.StationAccessInfo, error) {
	if a, ok := b.access[EngineOf(ctx)]; ok {
		return a, nil
	}
	return control.StationAccessInfo{On: true, Always: true}, nil
}
