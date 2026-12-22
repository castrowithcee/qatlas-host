package hostwatch

import (
	"errors"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

var orderNumber = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Permissions asks the host of p what it lets this station run without an approval.
func (w *Watch) Permissions(p pairings.Pairing) (control.StationPermissionsResult, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationPermissionsResult{}, err
	}
	res, err := stationquery.Permissions(w.ctx, p, keys)
	return res, proposalError(p, err, "the question")
}

// SendOrder signs the order for the restart of a service for the host of p and no other, and sends it once.
func (w *Watch) SendOrder(p pairings.Pairing, a control.ControlOrderArgs) (control.StationOrderResult, error) {
	var none control.StationOrderResult
	if !serviceName.MatchString(a.RestartService) || !orderNumber.MatchString(a.Number) {
		return none, control.NewError(control.CodeInvalid, "an order names the full name of a service, such as nginx.service, and a number of 32 hexadecimal digits")
	}
	keys, err := w.keys()
	if err != nil {
		return none, err
	}
	order := stationorder.New(p.HostKeyFingerprint, p.ID, "service.restart", []string{a.RestartService}, time.Now())
	order.Number = a.Number
	signed, err := stationorder.Sign(keys.Find(p.KeyFingerprint), order)
	if err != nil {
		w.Log.Warn("an order cannot be signed", "error", err.Error())
		return none, control.NewError(control.CodeInternal, "the order cannot be signed with the key this host holds of this station; nothing was sent")
	}
	res, err := stationquery.SendOrder(w.ctx, p, keys, order.Number, signed)
	return res, orderError(p, err, "the order")
}

// OrderStatus asks the host of p how the order number of this station stands.
func (w *Watch) OrderStatus(p pairings.Pairing, number string) (control.StationOrderResult, error) {
	if !orderNumber.MatchString(number) {
		return control.StationOrderResult{}, control.NewError(control.CodeInvalid, "this is not the number of an order")
	}
	keys, err := w.keys()
	if err != nil {
		return control.StationOrderResult{}, err
	}
	res, err := stationquery.OrderStatus(w.ctx, p, keys, number)
	return res, orderError(p, err, "the question")
}

// Orders asks the host of p for the latest orders of this station.
func (w *Watch) Orders(p pairings.Pairing) (control.StationOrdersResult, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationOrdersResult{}, err
	}
	res, err := stationquery.Orders(w.ctx, p, keys)
	return res, proposalError(p, err, "the question")
}

// orderError is proposalError, with the refusals of a host about orders under their own codes.
func orderError(p pairings.Pairing, err error, what string) error {
	var e *stationquery.ProposalError
	if errors.As(err, &e) {
		name := stationquery.Name(p)
		switch {
		case e.Reason == stationquery.ReasonUnclear:
			return control.NewError(control.CodeOrderUnclear, what+" was sent to "+name+", but no valid answer came back, so it may run")
		case e.Reason == stationquery.ReasonRefused:
			if known, ok := control.ErrOrder(e.Code); ok {
				return control.NewError(known.Code, name+": "+known.Message)
			}
		}
	}
	return proposalError(p, err, what)
}
