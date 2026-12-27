package service

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// hostFacts is what a stack check reads of the host.
type hostFacts struct {
	hostBackupOff func() bool
	// rootless tells whether the container engine is rootless.
	rootless bool
	// docker reads the running containers; nil means none are read.
	docker Docker
	// probeDelays remembers when the first healthcheck probe of a container is due, by container ID: it never changes
	// for a container, and reading it takes one request each.
	probeDelays delayMemo
	// snapshot reads the engine state; nil means no window result is read.
	snapshot func() (engine.Snapshot, error)
}

// backupOff reads the host-wide backup switch afresh for a stack check.
func (r *repoService) backupOff() stackcheck.Option {
	return stackcheck.HostBackupOff(hostIsOff(r.hostBackupOff))
}

// hostIsOff reads the host-wide backup switch afresh; a service without one has backups on.
func hostIsOff(off func() bool) bool { return off != nil && off() }

// backupSwitch is the host-wide backup switch as status shows it.
func backupSwitch(off func() bool) string {
	if hostIsOff(off) {
		return "off"
	}
	return "on"
}

// backupOrigin is the backup that applies to a stack as the settings answer shows it.
func backupOrigin(p stacks.BackupPlan) *control.BackupOrigin {
	o := &control.BackupOrigin{Source: p.Source}
	if b := p.Rules; b != nil {
		o.Paths, o.Volumes, o.Keep = printableAll(b.Paths), printableAll(b.Volumes), b.Keep
	}
	return o
}

func printableAll(in []string) []string {
	var out []string
	for _, s := range in {
		out = append(out, printable(s))
	}
	return out
}
