package service

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

var errFollowUnreadable = control.NewError(control.CodeInternal,
	"the setting whether the instance follows the channels of the host cannot be read or stored; see the service log")

// submit hands ev to the host service when the instance follows the channels of the host, and to the own
// channels otherwise; it tells whether the event was taken, as notifier.Dispatcher.Submit does. A dropped event
// counts as delivered, so the record of update notices stays in the instance. A setting that cannot be read
// leaves the event to the own channels: nothing is lost, and the host service never sees it.
func (n *notifyService) submit(ev notifier.Event) bool {
	follow, err := n.follow.FollowsHost()
	if err != nil {
		n.log.Warn("the setting whether the instance follows the channels of the host is not readable; it sends through its own",
			"event", ev.Type, "stack", ev.Stack, "error", err)
	}
	if !follow || err != nil {
		return n.disp.Submit(ev)
	}
	if err := eventdrop.Write(n.eventDir, ev, n.secrets); err != nil {
		n.log.Warn("notification not handed to the host service", "event", ev.Type, "stack", ev.Stack, "error", err)
		return false
	}
	if ev.Delivered != nil {
		ev.Delivered(true)
	}
	return true
}

func (n *notifyService) handleFollowShow(_ context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	follow, err := n.follow.FollowsHost()
	if err != nil {
		n.log.Error("notification follow setting not readable", "error", err)
		return nil, errFollowUnreadable
	}
	return control.NotifyFollowInfo{FollowHost: follow}, nil
}

func (n *notifyService) handleFollowSet(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.NotifyFollowArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.FollowHost == nil {
		return nil, control.NewError(control.CodeBadRequest, "follow_host is required")
	}
	if *a.FollowHost && n.eventDir == "" {
		return nil, control.NewError(control.CodeInvalid, "this instance has no drop folder for the host service")
	}
	if err := n.follow.Set(*a.FollowHost); err != nil {
		n.log.Error("notification follow setting not stored", "error", err)
		return nil, errFollowUnreadable
	}
	return control.NotifyFollowInfo{FollowHost: *a.FollowHost}, nil
}
