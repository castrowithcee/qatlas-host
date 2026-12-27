package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// deviceSpecs are the commands that bring a new device to the hosts of a control station.
func (s *server) deviceSpecs() []commandSpec {
	return []commandSpec{
		{control.ControlDeviceRequestCommand, auditlog.OperationControlDevice, control.ClassChange, s.controlDeviceRequest},
		{control.ControlDeviceProposeCommand, auditlog.OperationControlDevice, control.ClassChange, s.controlDevicePropose},
		{control.ControlDeviceImportCommand, auditlog.OperationControlDevice, control.ClassChange, s.controlDeviceImport},
	}
}

// controlDeviceRequest makes the text of this host as a new device of another control station.
func (s *server) controlDeviceRequest(c *call) (any, error) {
	var a control.DeviceRequestArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.RequestDevice(a)
}

// controlDevicePropose proposes a new device to the coupled hosts.
func (s *server) controlDevicePropose(c *call) (any, error) {
	var a control.DeviceProposeArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.ProposeDevice(a)
}

// controlDeviceImport takes the hosts of another control station.
func (s *server) controlDeviceImport(c *call) (any, error) {
	var a control.DeviceImportArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.ImportDevice(a)
}
