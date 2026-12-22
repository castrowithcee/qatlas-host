package service

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// allowedLook bounds the look at the containers for a control station; it is below controlserve.StacksTimeout.
const allowedLook = 5 * time.Second

// handleAllowed answers what the control station may run right now, by stack. The names of containers are told only for a
// stack on which it may restart one.
func (o *stationOrders) handleAllowed(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	owned, _, err := o.eng.ownedStacks()
	res := control.StationStackAllowedResult{Unanswered: err != nil && len(o.eng.sources()) > 0}
	holder, err := o.gate.Holder(proposals.SubmitterOf(ctx).Station)
	if err != nil {
		return nil, o.refusal(err)
	}
	rights := o.rights(holder)
	restarts := false
	for _, ref := range owned {
		st := control.StationStackAllowed{Stack: ref.st.Name}
		for _, action := range control.GrantActions {
			if _, ok := rights(action, ref.st.Name); ok {
				st.Actions = append(st.Actions, action)
				restarts = restarts || action == control.GrantActionContainerRestart
			}
		}
		res.Stacks = append(res.Stacks, st)
	}
	if restarts {
		res.Unanswered = !o.nameContainers(ctx, res.Stacks) || res.Unanswered
	}
	return res.Checked(o.engine), nil
}

// nameContainers adds the names of the containers to list. Without them nothing could be chosen, so the action goes when they
// cannot be read, and the result is false.
func (o *stationOrders) nameContainers(ctx context.Context, list []control.StationStackAllowed) bool {
	ctx, cancel := context.WithTimeout(ctx, allowedLook)
	defer cancel()
	all, err := o.own(ctx)
	names := map[string][]string{}
	for _, ct := range all {
		names[ct.Labels[projectLabel]] = append(names[ct.Labels[projectLabel]], ct.Name)
	}
	for i := range list {
		list[i].Containers = slices.Sorted(slices.Values(names[list[i].Stack]))
		if err != nil {
			list[i].Actions = slices.DeleteFunc(list[i].Actions, func(a string) bool { return a == control.GrantActionContainerRestart })
		}
	}
	return err == nil
}
