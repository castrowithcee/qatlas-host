package cli

import (
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
)

// hostRebootCheck reads whether the host needs a restart; a host without a known package manager never does.
func hostRebootCheck() (hostservice.RebootState, error) {
	env := pkgmgr.SystemEnv()
	be := pkgmgr.Detect(env)
	if be == nil {
		return hostservice.RebootState{}, nil
	}
	r, err := be.Reboot(env)
	return hostservice.RebootState{Required: r.Required, Reason: r.Reason, Packages: r.Packages}, err
}
