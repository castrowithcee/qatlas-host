package cli

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
)

// profileAsRoot compares the assigned profiles with the host for an interface that runs as root, without the host service,
// which cannot read every building block.
type profileAsRoot struct{}

func (profileAsRoot) ProfileCompare(ctx context.Context, _ bool) (control.ProfileCompareResult, error) {
	drifts, err := profilehost.Compare(ctx, profileDir(), profileEnvOf())
	return control.ProfileCompareResult{Compared: time.Now().UTC(), Blocks: hostservice.WireDrifts(drifts)}, err
}
