// Package filecheck finds changed system files with AIDE once a day. AIDE reads the files and writes a database of them; this
// package compares it with the stored one, takes over what an update of packages or qhost itself explains and keeps the rest
// open until an administrator accepts it. The system runs it as root in a unit of its own; the host service only reads the
// result.
package filecheck

import (
	"path"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The units and what they leave.
const (
	ServiceUnit = ownunits.FileCheck + ".service"
	TimerUnit   = ownunits.FileCheck + ".timer"
	unitDir     = "/usr/local/lib/systemd/system/"
	ServicePath = unitDir + ServiceUnit
	TimerPath   = unitDir + TimerUnit
	// ConfigPath is the configuration that the recipe writes. Without it there is nothing to do.
	ConfigPath = recipes.AideConfigPath
	// StateDir is the state folder of the unit (StateDirectory=), which nobody but root may list. All in it is for root
	// only but ResultPath, which is root:qhost and 0640.
	StateDir   = recipes.AideDataDir
	ResultPath = StateDir + "/" + recipes.AideResultFile
)

const (
	// Limit ends a run with a result of its own, before the unit does (TimeoutStartSec=).
	Limit = 2 * time.Hour
	// MaxRun is the longest time a run can take with the limits of the unit.
	MaxRun = 140 * time.Minute
)

// store is the state folder. Only root changes what is in it.
type store struct{ dir string }

func (s store) file(name string) string { return path.Join(s.dir, name) }

// Timer is the timer unit that starts the run at calendar, an OnCalendar value. A run missed while the host was off follows
// at the next start.
func Timer(calendar string) string {
	return "# Written by qhost. It looks for changed system files with AIDE, where the software recipe aide is installed.\n" +
		"[Unit]\nDescription=qhost daily look for changed system files\n\n" +
		"[Timer]\nOnCalendar=" + calendar + "\nRandomizedDelaySec=10m\nPersistent=true\n\n" +
		"[Install]\nWantedBy=timers.target\n"
}
