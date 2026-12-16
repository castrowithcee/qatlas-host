package profilehost

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Compare reads the profiles assigned in dir, merges them and compares the wanted state with the host. An error means
// the profiles cannot be merged.
func Compare(ctx context.Context, dir string, e profile.Env) ([]profile.Drift, error) {
	eff, err := profile.Load(dir)
	if err != nil {
		return nil, err
	}
	return profile.CompareWanted(ctx, eff, e), nil
}
