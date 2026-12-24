package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// profileProposeSpecs are the commands that send a profile to the coupled hosts of this control station.
func (s *server) profileProposeSpecs() []commandSpec {
	return []commandSpec{{control.ControlProfileProposeCommand, auditlog.OperationControlProfile, control.ClassPropose, s.controlProfilePropose}}
}

// controlProfilePropose proposes a profile to coupled hosts. It checks the profile again, so that a password leaves this
// host for no caller.
func (s *server) controlProfilePropose(c *call) (any, error) {
	var a control.ProfileProposeArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	format, err := profile.CheckOutgoing(a.Layer, a.Profile)
	if err != nil {
		return nil, control.NewError(control.CodeInvalid, err.Error())
	}
	return s.station.ProposeProfile(a, format)
}
