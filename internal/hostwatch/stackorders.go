package hostwatch

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// StackAllowed asks the host of p what this station may run on its stacks without an approval.
func (w *Watch) StackAllowed(p pairings.Pairing) (control.StationStackAllowedResult, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationStackAllowedResult{}, err
	}
	res, err := stationquery.AllowedStacks(w.ctx, p, keys)
	return res, proposalError(p, err, "the question")
}

// SendStackOrder signs the order of a for the host of p and no other, and sends it once.
func (w *Watch) SendStackOrder(p pairings.Pairing, a control.ControlStackOrderArgs) (control.StationOrderResult, error) {
	var none control.StationOrderResult
	o := a.Order()
	if !o.Valid() || !orderNumber.MatchString(a.Number) {
		return none, control.NewError(control.CodeInvalid, "an order names one action on one stack of an engine, a container only to restart one, "+
			"and a number of 32 hexadecimal digits")
	}
	keys, err := w.keys()
	if err != nil {
		return none, err
	}
	res, err := stationquery.SendStackOrder(w.ctx, p, keys, a.Number, o)
	return res, orderError(p, err, "the order")
}

// StackOrderStatus asks the host of p how the order number for a stack of engine stands.
func (w *Watch) StackOrderStatus(p pairings.Pairing, engine, number string) (control.StationOrderResult, error) {
	if !orderNumber.MatchString(number) || !control.ValidStationEngine(engine) {
		return control.StationOrderResult{}, control.NewError(control.CodeInvalid, "this is not the number of an order for a stack of an engine")
	}
	keys, err := w.keys()
	if err != nil {
		return control.StationOrderResult{}, err
	}
	res, err := stationquery.StackOrderStatus(w.ctx, p, keys, engine, number)
	return res, orderError(p, err, "the question")
}

// StackOrders asks the host of p for the latest orders of this station for stacks.
func (w *Watch) StackOrders(p pairings.Pairing) (control.StationStackOrdersResult, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationStackOrdersResult{}, err
	}
	res, err := stationquery.StackOrders(w.ctx, p, keys)
	return res, proposalError(p, err, "the question")
}
