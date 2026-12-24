package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

// controlHandoverStart begins the handover of a stack between two coupled hosts.
func (s *server) controlHandoverStart(c *call) (any, error) {
	var a control.ControlHandoverStartArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StartHandover(a, c.atStation)
}

// controlHandover answers a command about a handover that began, with do of the station, which the service makes after its commands.
func (s *server) controlHandover(do func(*station.Station, control.ControlHandoverArgs, func(string)) (control.ControlHandover, error)) func(*call) (any, error) {
	return func(c *call) (any, error) {
		var a control.ControlHandoverArgs
		if err := decodeArgs(c.args, &a); err != nil {
			return nil, err
		}
		return do(s.station, a, c.atStation)
	}
}

// controlMovePreview compares what a move of several stacks takes with what the target has.
func (s *server) controlMovePreview(c *call) (any, error) {
	var a control.ControlMovePreviewArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.PreviewMove(a, c.atStation)
}
