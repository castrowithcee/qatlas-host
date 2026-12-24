package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ControlProposeProfile sends a profile to coupled hosts through the host service, which checks it again.
func (h *HostChannel) ControlProposeProfile(ctx context.Context, a control.ProfileProposeArgs) (res control.ProfileProposeResult, err error) {
	command := control.ControlProfileProposeCommand
	if len(a.Direct) > 0 {
		command = control.ControlProfileAssignCommand
	}
	err = client.Do(ctx, h.endpoint, control.ControlProfileTimeout, command, a, &res)
	return res, err
}
