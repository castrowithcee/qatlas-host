package stationquery

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

var orderStates = []string{control.StationOrderRunning, control.StationOrderDone, control.StationOrderFailed, control.StationOrderUnclear}

// SendOrder hands the signed order number to the host of p, at most once. The answer comes before the action has ended.
// The error is a *ProposalError: ReasonUnclear means that the order may have run, OrderStatus tells more; with
// every other reason nothing was run. ReasonUnsupported is a host of an earlier release, and ReasonRefused carries one
// of the control.CodeOrder codes.
func SendOrder(ctx context.Context, p pairings.Pairing, keys pairings.Keys, number string, order []byte) (control.StationOrderResult, error) {
	return sendOrder(ctx, p, keys, control.StationOrderCommand, control.StationOrderArgs{Order: order}, number)
}

// SendProfileOrder is SendOrder for an order for a profile, whose text travels beside it.
func SendProfileOrder(ctx context.Context, p pairings.Pairing, keys pairings.Keys, number string, order []byte, text string) (control.StationOrderResult, error) {
	return sendOrder(ctx, p, keys, control.StationOrderCommand, control.StationOrderArgs{Order: order, Profile: text}, number)
}

func sendOrder(ctx context.Context, p pairings.Pairing, keys pairings.Keys, question string, args any, number string) (control.StationOrderResult, error) {
	raw, err := askOnce(ctx, p, keys, question, args, true)
	if err != nil {
		var e *ProposalError
		if errors.As(err, &e) && e.Reason == ReasonRefused && e.Code == control.CodeOrderUnclear {
			err = &ProposalError{Reason: ReasonUnclear}
		}
		return control.StationOrderResult{}, err
	}
	got, ok := readOrder(raw, number)
	if !ok {
		return control.StationOrderResult{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}

// OrderStatus asks the host of p how the order number of this station stands. The error is a *ProposalError.
func OrderStatus(ctx context.Context, p pairings.Pairing, keys pairings.Keys, number string) (control.StationOrderResult, error) {
	return orderStatus(ctx, p, keys, control.StationOrderStatusCommand, control.StationOrderStatusArgs{Number: number}, number)
}

func orderStatus(ctx context.Context, p pairings.Pairing, keys pairings.Keys, question string, args any, number string) (control.StationOrderResult, error) {
	raw, err := askOnce(ctx, p, keys, question, args, false)
	if err != nil {
		return control.StationOrderResult{}, err
	}
	got, ok := readOrder(raw, number)
	if !ok {
		return control.StationOrderResult{}, &ProposalError{Reason: ReasonInvalidAnswer}
	}
	return got, nil
}

func readOrder(raw json.RawMessage, number string) (got control.StationOrderResult, ok bool) {
	ok = json.Unmarshal(raw, &got) == nil && got.Number == number && slices.Contains(orderStates, got.State)
	return got.Bounded(), ok
}

var orderNumber = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Orders asks the host of p for the latest orders of this station. The error is a *ProposalError; ReasonUnsupported is a
// host of an earlier release, which lists none.
func Orders(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (control.StationOrdersResult, error) {
	res := control.StationOrdersResult{Orders: []control.StationOrder{}}
	raw, err := askOnce(ctx, p, keys, control.StationOrdersCommand, nil, false)
	if err != nil {
		return res, err
	}
	var got control.StationOrdersResult
	if json.Unmarshal(raw, &got) != nil || len(got.Orders) > control.StationMaxOrders {
		return res, &ProposalError{Reason: ReasonInvalidAnswer}
	}
	for _, o := range got.Orders {
		if !orderNumber.MatchString(o.Number) || !slices.Contains(orderStates, o.State) {
			return control.StationOrdersResult{}, &ProposalError{Reason: ReasonInvalidAnswer}
		}
		end := control.StationOrderResult{Reason: o.Reason, Ports: o.Ports, RestartNeeded: o.RestartNeeded, Profile: o.Profile}.Bounded()
		out := control.StationOrder{Number: o.Number, State: o.State, Action: cleanText(o.Action), Args: []string{}, Started: plausibleTime(o.Started),
			Reason: end.Reason, Ports: end.Ports, RestartNeeded: end.RestartNeeded, Profile: end.Profile}
		for _, a := range o.Args[:min(len(o.Args), maxActions)] {
			out.Args = append(out.Args, cleanText(a))
		}
		res.Orders = append(res.Orders, out)
	}
	return res, nil
}

// The bounds of what a host may claim about its permissions.
const (
	maxPermissions = 32
	maxActions     = 64
)

// Permissions asks the host of p what it lets this station run without an approval right now. The error is a
// *ProposalError; ReasonUnsupported is a host of an earlier release, which permits nothing. The answer is for display and
// for the choice between an order and a proposal: the host decides again about each order.
func Permissions(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (control.StationPermissionsResult, error) {
	res := control.StationPermissionsResult{Groups: []control.StationPermission{}}
	raw, err := askOnce(ctx, p, keys, control.StationPermissionsCommand, nil, false)
	if err != nil {
		return res, err
	}
	var got control.StationPermissionsResult
	if json.Unmarshal(raw, &got) != nil || len(got.Groups) > maxPermissions {
		return res, &ProposalError{Reason: ReasonInvalidAnswer}
	}
	for _, g := range got.Groups {
		out := control.StationPermission{Group: cleanText(g.Group), Actions: []string{}}
		for _, a := range g.Actions[:min(len(g.Actions), maxActions)] {
			out.Actions = append(out.Actions, cleanText(a))
		}
		if g.Expires != nil {
			var end time.Time
			if end = plausibleTime(*g.Expires); end.IsZero() {
				return control.StationPermissionsResult{Groups: []control.StationPermission{}}, &ProposalError{Reason: ReasonInvalidAnswer}
			}
			out.Expires = &end
		}
		res.Groups = append(res.Groups, out)
	}
	return res, nil
}
