package uninstall

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
)

// planProgram adds the removal of the program, and before it of the link that lets sudo find it on the RHEL family,
// if that link is the one of qhost.
func (h Host) planProgram(plan *Plan, file func(string) error) error {
	if sudolink.Wanted(h.Root) {
		state, err := sudolink.Check(h.Root)
		if err != nil {
			return err
		}
		if state == sudolink.Present {
			plan.Steps = append(plan.Steps, Step{Command: "rm " + sudolink.Path,
				do: func(context.Context) error { return sudolink.Remove(h.Root) }})
		}
	}
	return file(binaryPath)
}
