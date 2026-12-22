package stationrun

import (
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// direct holds for each action what must be true of its target for an order to run it, on top of the rules the plan of
// the action has. It returns the arguments the action runs with. An action that is missing here never runs.
var direct = map[string]func(ctx context.Context, rd hostservices.Reader, args []string) ([]string, error){
	hostchange.ActionServiceRestart: directRestart,
}

// restartProperties are read of a service before an order restarts it.
var restartProperties = slices.Concat([]string{"Id", "Names", "LoadState", "ActiveState", "SubState", "Type"}, systemActions, relations)

var (
	// systemActions name what systemd does with the whole host when the service ends, fails or starts too often.
	systemActions = []string{"SuccessAction", "FailureAction", "StartLimitAction", "JobTimeoutAction"}
	// relations name the units that a restart of the service or its failure starts, stops or restarts along with it.
	relations = []string{"Requires", "Requisite", "Wants", "BindsTo", "Upholds", "OnSuccess", "OnFailure", "PropagatesStopTo",
		"RequiredBy", "BoundBy", "ConsistsOf"}
)

// sensitive are the units whose restart can restart or stop the host, open a console or a session on it, open its
// firewall for a moment, or takes the message bus from everything that runs. A template stands for all its instances.
var sensitive = map[string]bool{
	"systemd-reboot.service": true, "systemd-poweroff.service": true, "systemd-halt.service": true, "systemd-kexec.service": true,
	"systemd-soft-reboot.service": true, "systemd-exit.service": true, "systemd-suspend.service": true, "systemd-hibernate.service": true,
	"systemd-hybrid-sleep.service": true, "systemd-suspend-then-hibernate.service": true,
	"reboot.target": true, "poweroff.target": true, "halt.target": true, "kexec.target": true, "soft-reboot.target": true, "exit.target": true,
	"ctrl-alt-del.target": true, "suspend.target": true, "hibernate.target": true, "hybrid-sleep.target": true, "suspend-then-hibernate.target": true,
	"rescue.target": true, "emergency.target": true, "rescue.service": true, "emergency.service": true, "debug-shell.service": true,
	"initrd-switch-root.service": true,

	"getty@.service": true, "serial-getty@.service": true, "container-getty@.service": true, "autovt@.service": true, "kmsconvt@.service": true,
	"console-getty.service": true, "display-manager.service": true,

	// A watchdog or a fence that is not fed in time restarts the host.
	"watchdog.service": true, "wd_keepalive.service": true, "sbd.service": true, "corosync.service": true, "pacemaker.service": true,

	"firewalld.service": true,

	"dbus.service": true, "dbus-broker.service": true,
}

func isSensitive(unit string) bool {
	if at := strings.IndexByte(unit, '@'); at >= 0 {
		unit = unit[:at+1] + unit[strings.LastIndexByte(unit, '.'):]
	}
	return sensitive[unit]
}

func directRestart(ctx context.Context, rd hostservices.Reader, args []string) ([]string, error) {
	if len(args) != 1 || hostservices.ValidUnit(args[0]) != nil {
		return nil, &Error{control.CodeOrderInvalid}
	}
	p, err := rd.Properties(ctx, args[0], restartProperties...)
	if err != nil {
		return nil, err
	}
	// Every name counts, since systemd restarts the same service for an alias.
	id := p["Id"]
	names := append(strings.Fields(p["Names"]), id, args[0])
	switch {
	case slices.ContainsFunc(names, ownunits.Is):
		return nil, &Error{control.CodeOrderRefused}
	case p["LoadState"] != "loaded", hostservices.ValidUnit(id) != nil, !restartable(p), slices.ContainsFunc(names, isSensitive):
		return nil, &Error{control.CodeOrderNeedsApproval}
	}
	for _, name := range systemActions {
		if v := p[name]; v != "" && v != "none" {
			return nil, &Error{control.CodeOrderNeedsApproval}
		}
	}
	for _, name := range relations {
		if slices.ContainsFunc(strings.Fields(p[name]), isSensitive) {
			return nil, &Error{control.CodeOrderNeedsApproval}
		}
	}
	return []string{id}, nil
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
