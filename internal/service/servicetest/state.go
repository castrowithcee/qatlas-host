package servicetest

import "github.com/castrowithcee/qatlas-host/internal/gitrepo"

// Clones is the number of clones made.
func (g *Git) Clones() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.clones
}

// LastConfig is the gitrepo configuration of the latest call.
func (g *Git) LastConfig() gitrepo.Config {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.last
}
