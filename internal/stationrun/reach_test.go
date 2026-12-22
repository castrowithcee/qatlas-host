package stationrun

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

func TestARestartThatNamesAProtectedUnitNeedsAnApproval(t *testing.T) {
	running := unit("active", "running")
	for name, props := range map[string]map[string]string{
		"the host service needs it":     with(running, "RequiredBy", own),
		"it is part of a runner":        with(running, "ConsistsOf", ownunits.Instance(ownunits.StationRunner, "1")),
		"it conflicts with SSH":         with(unit("failed", "failed"), "Conflicts", "shutdown.target sshd.service"),
		"a console requires it to run":  with(running, "RequisiteOf", ownunits.Instance("getty", "tty1")),
		"SSH is bound to it":            with(running, "BoundBy", "ssh.service"),
		"it pulls in the VPN":           with(running, "Wants", "tailscaled.service"),
		"a name that cannot be read":    with(running, "Wants", `"demo-\q.mount"`),
		"a relation that is no unit":    with(running, "Wants", "demo"),
		"it triggers the message bus":   with(running, "OnSuccess", "dbus.service"),
		"it takes the firewall with it": with(running, "PropagatesStopTo", "nftables.service"),
	} {
		w := newWorld(t)
		w.units[web] = props
		data, _ := w.restart(web)
		w.refused(name, data, control.CodeOrderNeedsApproval)
	}
}

func TestARestartIsFollowedOverTheUnitsBetween(t *testing.T) {
	const mid, far = "demo-mid.target", "demo-far.service"
	running, dead := unit("active", "running"), unit("inactive", "dead")
	skipped := with(dead, "ConditionResult", "no", "ConditionTimestamp", "@1893553445")
	for _, c := range []struct {
		name  string
		first []string
		units map[string]map[string]string
		runs  bool
	}{
		{"starts a root shell", []string{"Wants", mid}, map[string]map[string]string{
			mid: with(running, "Wants", far), far: with(running, "Requires", "debug-shell.service"), "debug-shell.service": dead}, false},
		{"finds the root shell running", []string{"Wants", mid}, map[string]map[string]string{
			mid: with(running, "Wants", "debug-shell.service"), "debug-shell.service": running}, true},
		{"stops SSH", []string{"RequiredBy", far}, map[string]map[string]string{
			far: with(running, "BoundBy", "ssh.service"), "ssh.service": running}, false},
		{"stops an own unit", []string{"ConsistsOf", far}, map[string]map[string]string{far: with(running, "RequiredBy", own), own: running}, false},
		{"would stop SSH, but what lies between does not run", []string{"RequiredBy", far}, map[string]map[string]string{
			far: with(dead, "BoundBy", "ssh.service"), "ssh.service": running}, true},
		{"ends the emergency shell", []string{"Requires", mid}, map[string]map[string]string{
			mid: with(running, "Conflicts", "emergency.service"), "emergency.service": running}, false},
		{"conflicts with an emergency shell nobody uses", []string{"Requires", mid}, map[string]map[string]string{
			mid: with(running, "Conflicts", "emergency.service"), "emergency.service": dead}, true},
		{"stops a firewall that conflicts with it", []string{"ConflictedBy", "firewalld.service"}, map[string]map[string]string{"firewalld.service": running}, false},
		{"restarts what reboots the host when it fails", []string{"RequiredBy", far}, map[string]map[string]string{far: with(running, "FailureAction", "reboot")}, false},
		{"starts what reboots the host when it fails", []string{"Wants", far}, map[string]map[string]string{far: with(dead, "FailureAction", "reboot")}, false},
		{"starts what fails into the emergency shell", []string{"Wants", far}, map[string]map[string]string{
			far: with(dead, "OnFailure", "emergency.target"), "emergency.target": dead}, false},
		{"skips what would reboot the host", []string{"Wants", far}, map[string]map[string]string{far: with(skipped, "FailureAction", "reboot-force", "OnFailure", "emergency.target"), "emergency.target": dead}, true},
		{"knows an alias of the root shell", []string{"Wants", mid}, map[string]map[string]string{
			mid: with(dead, "Id", "debug-shell.service", "Names", "debug-shell.service "+mid)}, false},
		{"goes round in a circle", []string{"Wants", mid, "RequiredBy", far}, map[string]map[string]string{
			mid: with(running, "Requires", far), far: with(running, "Wants", mid, "RequiredBy", web)}, true},
		{"needs a disk", []string{"Requires", `-.mount "dev-disk-by\\x2duuid-demo.device"`}, map[string]map[string]string{
			"-.mount": running, `dev-disk-by\x2duuid-demo.device`: running}, true},
		{"needs a unit without a state", []string{"Requires", mid}, map[string]map[string]string{mid: {"LoadState": "loaded"}}, false},
	} {
		w := newWorld(t)
		w.units = c.units
		w.units[web] = with(running, c.first...)
		data, _ := w.restart(web)
		if !c.runs {
			w.refused(c.name, data, control.CodeOrderNeedsApproval)
		} else if code := w.send(data); code != "" || w.commands() != restartWeb {
			t.Errorf("%s: code %q, ran %q", c.name, code, w.commands())
		}
	}
}

func TestARestartWhoseReachIsUnknownNeedsAnApproval(t *testing.T) {
	w := newWorld(t)
	w.units[web] = with(unit("active", "running"), "Wants", "demo-mid.target")
	show := w.runner.Services.Exec
	for name, answer := range map[string]func() ([]byte, []byte, error){
		"systemd fails": func() ([]byte, []byte, error) { return nil, nil, errors.New("exit status 1") },
		"another unit only": func() ([]byte, []byte, error) {
			return []byte("Id=x.target\nNames=x.target\nLoadState=loaded\nActiveState=active\n"), nil, nil
		},
	} {
		w.runner.Services.Exec = func(ctx context.Context, argv []string) ([]byte, []byte, error) {
			if slices.Contains(argv, "demo-mid.target") {
				return answer()
			}
			return show(ctx, argv)
		}
		data, _ := w.restart(web)
		w.refused(name, data, control.CodeOrderNeedsApproval)
	}
	w.runner.Services.Exec = func(ctx context.Context, argv []string) ([]byte, []byte, error) {
		if argv[len(argv)-1] == web {
			return show(ctx, argv)
		}
		// Every unit wants two others without an end.
		var out []string
		for _, u := range argv[slices.Index(argv, "--")+1:] {
			out = append(out, "Id="+u+"\nNames="+u+"\nLoadState=loaded\nActiveState=active\nWants=a"+u+" b"+u+"\n")
		}
		return []byte(strings.Join(out, "\n")), nil, nil
	}
	data, _ := w.restart(web)
	w.refused("too many", data, control.CodeOrderNeedsApproval)
}
