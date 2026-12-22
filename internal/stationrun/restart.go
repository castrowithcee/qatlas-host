package stationrun

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// direct holds for each action what must be true of its target for an order to run it, on top of the rules the plan of
// the action has. It returns the arguments the action runs with and how long no other order may do the same again. An
// action that is missing here never runs.
var direct = map[string]func(ctx context.Context, rd hostservices.Reader, args []string) (run []string, gap time.Duration, err error){
	hostchange.ActionServiceRestart: directRestart,
}

// restartProperties are read of a service before an order restarts it.
var restartProperties = slices.Concat([]string{"Id", "Type", "StartLimitIntervalUSec"}, reachProperties)

func directRestart(ctx context.Context, rd hostservices.Reader, args []string) ([]string, time.Duration, error) {
	if len(args) != 1 || hostservices.ValidUnit(args[0]) != nil {
		return nil, 0, &Error{control.CodeOrderInvalid}
	}
	p, err := rd.Properties(ctx, args[0], restartProperties...)
	if err != nil {
		return nil, 0, err
	}
	// Every name counts, since systemd restarts the same service for an alias.
	names, err := hostservices.UnitNames(p["Names"])
	if err != nil {
		return nil, 0, needsApproval(err)
	}
	id := p["Id"]
	names = append(names, id, args[0])
	switch {
	case slices.ContainsFunc(names, ownunits.Is):
		return nil, 0, &Error{control.CodeOrderRefused}
	case p["LoadState"] != "loaded", hostservices.ValidUnit(id) != nil, !restartable(p), slices.ContainsFunc(names, isSensitive):
		return nil, 0, &Error{control.CodeOrderNeedsApproval}
	}
	gap, err := restartGap(p["StartLimitIntervalUSec"])
	if err == nil {
		err = checkReach(ctx, rd, id, p)
	}
	if err != nil {
		return nil, 0, needsApproval(err)
	}
	return []string{id}, gap, nil
}

// needsApproval is the refusal of an order that may be fine but was not shown to be, with the reason for the log.
func needsApproval(reason error) error {
	return fmt.Errorf("%w: %w", &Error{control.CodeOrderNeedsApproval}, reason)
}

const (
	minGap = time.Minute
	// maxGap is how long the record of an order is kept at least, so a longer gap cannot be told from the records.
	maxGap = time.Hour
)

// restartGap is how long a service is not restarted by another order: the time in which systemd counts its starts, so
// that orders never use up the starts it allows and leave the service down. limit is that time as systemd prints it.
func restartGap(limit string) (time.Duration, error) {
	// Days and more, "infinity" and a property this systemd does not have are no duration here and fail.
	d, err := time.ParseDuration(strings.ReplaceAll(strings.ReplaceAll(limit, "min", "m"), " ", ""))
	if err != nil || d > maxGap {
		return 0, fmt.Errorf("its starts are counted within %q", limit)
	}
	return max(d, minGap), nil
}

// restartable reports whether a service has a process now, waits for its next start after a crash or has failed. A
// restart then brings back what the host was running anyway. A service that is stopped is not started by an order, and
// one that did its work once, which systemd shows as active and exited, is not made to do it again.
func restartable(p map[string]string) bool {
	if p["Type"] == "oneshot" {
		return false
	}
	switch p["ActiveState"] {
	case "active", "reloading":
		return p["SubState"] != "exited"
	case "activating":
		return strings.HasPrefix(p["SubState"], "auto-restart")
	case "failed":
		return true
	}
	return false
}
