package controlserve

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// StackOrders answers a question of control.StationStackOrderQuestion, with its arguments as decoded for the question, from
// the deploy services in sources. An order goes to the one of the engine it is sent for, which checks the signed order
// itself; an engine that is unknown or off is answered like one that permits nothing. The lists ask all of them. Every
// answer of a service is checked.
func StackOrders(ctx context.Context, question string, args any, sources []StackSource) (json.RawMessage, error) {
	switch a := args.(type) {
	case control.StationStackOrderArgs:
		var r control.StationOrderResult
		err := callEngine(ctx, question, a.Engine, a, control.CodeOrderNotPermitted, orderText(control.CodeOrderNotPermitted), sources, &r)
		if errors.Is(err, ErrNotConnected) {
			return nil, control.NewError(control.CodeOrderUnavailable, orderText(control.CodeOrderUnavailable))
		}
		return checkedOrder(r, r.Number, err)
	case control.StationStackOrderStatusArgs:
		var r control.StationOrderResult
		err := callEngine(ctx, question, a.Engine, a, control.CodeOrderUnknown, orderText(control.CodeOrderUnknown), sources, &r)
		return checkedOrder(r, a.Number, err)
	}
	var list any
	var err error
	if question == control.StationStackAllowedCommand {
		list, err = askAll(ctx, question, sources, control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{}},
			control.StationStackAllowedResult{Unanswered: true})
	} else {
		list, err = askAll(ctx, question, sources, control.StationStackOrdersResult{Orders: []control.StationOrder{}},
			control.StationStackOrdersResult{Unanswered: true})
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(list)
}

// checkedOrder is r as the answer about the order number; one that is about none is an answer that did not come.
func checkedOrder(r control.StationOrderResult, number string, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	r, ok := r.Checked(number)
	if !ok {
		return nil, errors.New("the answer of the deploy service is not about the order")
	}
	return json.Marshal(r)
}

func orderText(code string) string {
	e, _ := control.ErrOrder(code)
	return e.Message
}
