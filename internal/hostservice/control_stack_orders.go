package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// stackOrderSpecs are the commands about orders for stacks of coupled hosts.
func (s *server) stackOrderSpecs() []commandSpec {
	return []commandSpec{
		{control.ControlStackAllowedCommand, auditlog.OperationControlPermissions, control.ClassRead, s.controlStackAllowed},
		{control.ControlStackOrderCommand, auditlog.OperationControlOrder, control.ClassChange, s.controlStackOrder},
		{control.ControlStackOrderStatusCommand, auditlog.OperationControlOrderStatus, control.ClassRead, s.controlStackOrderStatus},
		{control.ControlStackOrdersCommand, auditlog.OperationControlOrderStatus, control.ClassRead, s.controlStackOrders},
	}
}

// controlStackAllowed asks a coupled host what this host may run on its stacks.
func (s *server) controlStackAllowed(c *call) (any, error) {
	var a control.ControlPermissionsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StackAllowed(a, c.atStation)
}

// controlStackOrder signs an order for a stack of a coupled host and sends it once.
func (s *server) controlStackOrder(c *call) (any, error) {
	var a control.ControlStackOrderArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StackOrder(a, c.atStation)
}

// controlStackOrderStatus asks a coupled host how an order for a stack stands.
func (s *server) controlStackOrderStatus(c *call) (any, error) {
	var a control.ControlStackOrderStatusArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StackOrderStatus(a, c.atStation)
}

// controlStackOrders asks a coupled host for the latest orders of this host for stacks.
func (s *server) controlStackOrders(c *call) (any, error) {
	var a control.ControlPermissionsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StackOrders(a, c.atStation)
}
