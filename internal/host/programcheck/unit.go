// Package programcheck compares the installed programs of the host with their packages once a day. The system runs it as root
// in a unit of its own; the host service only reads the result. Nobody but root chooses what is compared or where the
// result goes.
package programcheck

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// The units and what they leave.
const (
	ServiceUnit = ownunits.ProgramCheck + ".service"
	TimerUnit   = ownunits.ProgramCheck + ".timer"
	unitDir     = "/usr/local/lib/systemd/system/"
	ServicePath = unitDir + ServiceUnit
	TimerPath   = unitDir + TimerUnit
	// StateDir is the state folder of the unit (StateDirectory=), which only root writes.
	StateDir = "/var/lib/" + ownunits.ProgramCheck
	// ResultPath is the result of the last run, root:qhost and 0640, so the host service only reads it.
	ResultPath = StateDir + "/result.json"
)

// Timer is the timer unit that starts the comparison at calendar, an OnCalendar value. A run missed while the host was off
// follows at the next start.
func Timer(calendar string) string {
	return "# Written by qhost. It compares the installed programs with their packages, a while after the updates of the schedule.\n" +
		"[Unit]\nDescription=qhost daily comparison of the installed programs with their packages\n\n" +
		"[Timer]\nOnCalendar=" + calendar + "\nRandomizedDelaySec=10m\nPersistent=true\n\n" +
		"[Install]\nWantedBy=timers.target\n"
}

// State is what the unit does right now.
type State string

const (
	Idle State = "idle"
	// Waiting is a run that was asked for and waits for its turn among the heavy tasks of the host.
	Waiting State = "waiting"
	// Running also covers the wait for the end of an installation of packages.
	Running State = "running"
)

// Systemctl runs systemctl with the arguments and returns its output.
type Systemctl func(ctx context.Context, args ...string) ([]byte, error)

// Look asks systemd what a unit such as ServiceUnit does. It needs no root.
func Look(ctx context.Context, systemctl Systemctl, unit string) (State, error) {
	out, err := systemctl(ctx, "show", "-p", "LoadState", "-p", "ActiveState", "-p", "Job", "--", unit)
	if err != nil {
		return "", err
	}
	values := map[string]string{}
	for line := range strings.Lines(string(out)) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		values[k] = v
	}
	if values["LoadState"] != "loaded" {
		return "", fmt.Errorf("%s is not set up", unit)
	}
	if s := values["ActiveState"]; s == "activating" || s == "deactivating" {
		return Running, nil
	}
	if job, _ := strconv.Atoi(values["Job"]); job > 0 {
		return Waiting, nil
	}
	return Idle, nil
}

// Start asks systemd for a run of the unit now and does not wait for it. It returns what the unit did before: only when that is Idle a
// run was asked for, otherwise the one that is there goes on.
func Start(ctx context.Context, systemctl Systemctl, unit string) (State, error) {
	before, err := Look(ctx, systemctl, unit)
	if err != nil || before != Idle {
		return before, err
	}
	_, err = systemctl(ctx, "start", "--no-block", "--", unit)
	return Idle, err
}
