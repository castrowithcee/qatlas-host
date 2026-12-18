package servicetest

import "github.com/castrowithcee/qatlas-host/internal/gitrepo"

// UnfitPaths finds nothing a commit would refuse.
func (c *copyOf) UnfitPaths([]string) (map[string]gitrepo.Unfit, error) {
	return nil, nil
}
