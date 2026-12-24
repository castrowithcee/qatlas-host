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

// updateActions are the actions of the host administration behind the OrderUpdates words. Security updates are ordered
// without a name, and the host takes those it has.
var updateActions = map[string]string{
	control.OrderUpdatesAll: "packages.upgrade", control.OrderUpdatesSecurity: "packages.upgrade-security", control.OrderUpdatesRefresh: "packages.refresh",
}

// orderOf translates a into the action it stands for.
func orderOf(a control.ControlOrderArgs) (action string, args []string, err error) {
	named := 0
	for _, v := range []string{a.RestartService, a.Updates, a.Recipe} {
		if v != "" {
			named++
		}
	}
	switch {
	case !orderNumber.MatchString(a.Number) || named != 1 || a.Recipe == "" && (a.Configure || len(a.Settings) > 0):
	case serviceName.MatchString(a.RestartService):
		return "service.restart", []string{a.RestartService}, nil
	case updateActions[a.Updates] != "":
		return updateActions[a.Updates], nil, nil
	case recipeName.MatchString(a.Recipe):
		if !settingsShaped(a.Settings) {
			break
		}
		return recipeAction(a.Configure), append([]string{a.Recipe}, a.Settings...), nil
	}
	return "", nil, control.NewError(control.CodeInvalid, "an order names one change, the full name of a service such as nginx.service, "+
		"the updates or a recipe, and a number of 32 hexadecimal digits")
}

// SendOrder signs the order of a for the host of p and no other, and sends it once.
func (w *Watch) SendOrder(p pairings.Pairing, a control.ControlOrderArgs) (control.StationOrderResult, error) {
	var none control.StationOrderResult
	action, args, err := orderOf(a)
	if err != nil {
		return none, err
	}
	keys, signed, err := w.sign(p, a.Number, action, args)
	if err != nil {
		return none, err
	}
	res, err := stationquery.SendOrder(w.ctx, p, keys, a.Number, signed)
	return res, orderError(p, err, "the order")
}

// SendProfileOrder signs the order that gives layer of the host of p the profile text, and sends both once.
func (w *Watch) SendProfileOrder(p pairings.Pairing, number, layer, text string) (control.StationOrderResult, error) {
	var none control.StationOrderResult
	if !orderNumber.MatchString(number) {
		return none, control.NewError(control.CodeInvalid, "this is not the number of an order")
	}
	keys, signed, err := w.sign(p, number, control.ActionStationProfile, control.StationProfileOrderArgs(layer, text))
	if err != nil {
		return none, err
	}
	res, err := stationquery.SendProfileOrder(w.ctx, p, keys, number, signed, text)
	return res, orderError(p, err, "the order")
}

// sign makes the order number for the host of p and no other.
func (w *Watch) sign(p pairings.Pairing, number, action string, args []string) (pairings.Keys, []byte, error) {
	keys, err := w.keys()
	if err != nil {
		return keys, nil, err
	}
	order := stationorder.New(p.HostKeyFingerprint, p.ID, action, args, time.Now())
	order.Number = number
	signed, err := stationorder.Sign(keys.Find(p.KeyFingerprint), order)
	if err != nil {
		w.Log.Warn("an order cannot be signed", "error", err.Error())
		return keys, nil, control.NewError(control.CodeInternal, "the order cannot be signed with the key this host holds of this station; nothing was sent")
	}
	return keys, signed, nil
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
