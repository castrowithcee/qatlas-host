package stationquery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
)

// SendStackOrder signs o for the host of p with the key that host holds of this station and hands it to the deploy service
// of its engine, at most once. number is 32 random hexadecimal digits, by which StackOrderStatus finds the order again. An
// error that is no *ProposalError is one from before anything was sent; the others are those of SendOrder.
func SendStackOrder(ctx context.Context, p pairings.Pairing, keys pairings.Keys, number string, o control.StackOrder) (control.StationOrderResult, error) {
	var none control.StationOrderResult
	if !o.Valid() || !control.ValidStationOrderNumber(number) {
		return none, errors.New("the order is not valid")
	}
	order := stationorder.New(p.HostKeyFingerprint, p.ID, o.Action, o.Args(), time.Now())
	order.Number = number
	signed, err := stationorder.Sign(keys.Find(p.KeyFingerprint), order)
	if err != nil {
		return none, fmt.Errorf("sign the order: %w", err)
	}
	return sendOrder(ctx, p, keys, control.StationStackOrderCommand, control.StationStackOrderArgs{Engine: o.Engine, Order: signed}, number)
}

// StackOrderStatus asks the deploy service of engine on the host of p how the order number of this station stands. The
// error is a *ProposalError.
func StackOrderStatus(ctx context.Context, p pairings.Pairing, keys pairings.Keys, engine, number string) (control.StationOrderResult, error) {
	return orderStatus(ctx, p, keys, control.StationStackOrderStatusCommand, control.StationStackOrderStatusArgs{Engine: engine, Number: number}, number)
}

// StackOrders asks the host of p for the latest orders of this station for stacks, of every engine. The error is a
// *ProposalError; ReasonUnsupported is a host of an earlier release, which ran none.
func StackOrders(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (control.StationStackOrdersResult, error) {
	raw, err := askOnce(ctx, p, keys, control.StationStackOrdersCommand, nil, false)
	var got control.StationStackOrdersResult
	if err == nil && json.Unmarshal(raw, &got) != nil {
		err = &ProposalError{Reason: ReasonInvalidAnswer}
	}
	if err != nil {
		return control.StationStackOrdersResult{Orders: []control.StationOrder{}}, err
	}
	return got.CheckedHost(), nil
}

// AllowedStacks asks the host of p what this station may run on its stacks right now without an approval. The error is a
// *ProposalError; ReasonUnsupported is a host of an earlier release, which permits nothing. The answer is for display and for
// the choice between an order and a proposal: the host decides again about each order.
func AllowedStacks(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (control.StationStackAllowedResult, error) {
	raw, err := askOnce(ctx, p, keys, control.StationStackAllowedCommand, nil, false)
	var got control.StationStackAllowedResult
	if err == nil && json.Unmarshal(raw, &got) != nil {
		err = &ProposalError{Reason: ReasonInvalidAnswer}
	}
	if err != nil {
		return control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{}}, err
	}
	return got.CheckedHost(), nil
}
