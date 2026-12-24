package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

// moveSpecs are the commands about the moves of several stacks between two coupled hosts.
func (s *server) moveSpecs() []commandSpec {
	return []commandSpec{
		{control.ControlMoveStartCommand, auditlog.OperationControlMoveStart, control.ClassPropose, s.controlMoveStart},
		{control.ControlMoveListCommand, auditlog.OperationControlMoveShow, control.ClassRead, func(*call) (any, error) { return s.station.Moves() }},
		{control.ControlMoveShowCommand, auditlog.OperationControlMoveShow, control.ClassRead,
			s.controlMove(func(st *station.Station, a control.ControlMoveArgs, _ func(string)) (control.ControlMove, error) {
				return st.ShowMove(a)
			})},
		{control.ControlMoveContinueCommand, auditlog.OperationControlMoveContinue, control.ClassPropose, s.controlMove((*station.Station).ContinueMove)},
		{control.ControlMoveCancelCommand, auditlog.OperationControlMoveCancel, control.ClassPropose, s.controlMove((*station.Station).CancelMove)},
	}
}

// controlMoveStart keeps a new move, which the service then leads in the background.
func (s *server) controlMoveStart(c *call) (any, error) {
	var a control.ControlMovePreviewArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StartMove(a, c.atStation)
}

// controlMove answers a command about a kept move, with do of the station.
func (s *server) controlMove(do func(*station.Station, control.ControlMoveArgs, func(string)) (control.ControlMove, error)) func(*call) (any, error) {
	return func(c *call) (any, error) {
		var a control.ControlMoveArgs
		if err := decodeArgs(c.args, &a); err != nil {
			return nil, err
		}
		return do(s.station, a, c.atStation)
	}
}
