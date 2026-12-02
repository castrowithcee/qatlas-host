package service

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// notReadyInfo is the wire form of a stack that is not ready, nil for a ready one or one without a stored value.
func notReadyInfo(r *engine.Readiness) *control.HoldInfo {
	if r == nil || r.Ready {
		return nil
	}
	return &control.HoldInfo{Since: r.Since}
}
