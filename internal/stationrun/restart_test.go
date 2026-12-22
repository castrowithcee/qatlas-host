package stationrun

import (
	"maps"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

func with(p map[string]string, kv ...string) map[string]string {
	p = maps.Clone(p)
	for i := 0; i < len(kv); i += 2 {
		p[kv[i]] = kv[i+1]
	}
	return p
}

const own = ownunits.Host + ".service"

func TestOnlyAServiceThatRunsOrFailedIsRestarted(t *testing.T) {
	running := unit("active", "running")
	// Instances of templates are derived, never written out.
	getty, serial := ownunits.Instance("getty", "tty1"), ownunits.Instance("serial-getty", "ttyS0")
	w := newWorld(t)
	for _, c := range []struct {
		name  string
		unit  string
		props map[string]string
		want  string
	}{
		{"running", web, running, ""},
		{"reloading", web, unit("reloading", "reload"), ""},
		{"waits for its restart", web, unit("activating", "auto-restart"), ""},
		{"failed", web, unit("failed", "failed"), ""},
		{"stopped", web, unit("inactive", "dead"), control.CodeOrderNeedsApproval},
		{"starting", web, unit("activating", "start"), control.CodeOrderNeedsApproval},
		{"stopping", web, unit("deactivating", "stop"), control.CodeOrderNeedsApproval},
		{"did its work once", web, unit("active", "exited"), control.CodeOrderNeedsApproval},
		{"failed oneshot", web, with(unit("failed", "failed"), "Type", "oneshot"), control.CodeOrderNeedsApproval},
		{"running oneshot", web, with(running, "Type", "oneshot"), control.CodeOrderNeedsApproval},
		{"masked", web, with(running, "LoadState", "masked"), control.CodeOrderNeedsApproval},
		{"unknown", "demo-none.service", nil, control.CodeOrderNeedsApproval},
		{"not a service", "reboot.target", nil, control.CodeOrderInvalid},
		{"an option", "--force", nil, control.CodeOrderInvalid},

		{"stopped reboot", "systemd-reboot.service", with(unit("inactive", "dead"), "Type", "oneshot"), control.CodeOrderNeedsApproval},
		{"running reboot", "systemd-reboot.service", running, control.CodeOrderNeedsApproval},
		{"running poweroff", "systemd-poweroff.service", running, control.CodeOrderNeedsApproval},
		{"root shell", "debug-shell.service", running, control.CodeOrderNeedsApproval},
		{"console", getty, running, control.CodeOrderNeedsApproval},
		{"serial console", serial, running, control.CodeOrderNeedsApproval},
		{"reboots when it ends", web, with(running, "SuccessAction", "reboot"), control.CodeOrderNeedsApproval},
		{"reboots when it fails", web, with(running, "FailureAction", "reboot-force"), control.CodeOrderNeedsApproval},
		{"reboots when restarted often", web, with(running, "StartLimitAction", "poweroff"), control.CodeOrderNeedsApproval},
		{"pulls in a reboot", web, with(running, "Wants", "demo-db.service reboot.target"), control.CodeOrderNeedsApproval},
		{"fails into the emergency shell", web, with(running, "OnFailure", "emergency.target"), control.CodeOrderNeedsApproval},
		{"stops the console with it", web, with(running, "RequiredBy", getty), control.CodeOrderNeedsApproval},

		{"alias of the reboot", "demo-alias.service", with(running, "Id", "systemd-reboot.service", "Names", "systemd-reboot.service demo-alias.service"), control.CodeOrderNeedsApproval},
		{"alias of a login screen", "gdm.service", with(running, "Id", "gdm.service", "Names", "gdm.service display-manager.service"), control.CodeOrderNeedsApproval},
		{"own service", own, running, control.CodeOrderRefused},
		{"alias of the own service", "demo-alias.service", with(running, "Id", own, "Names", own+" demo-alias.service"), control.CodeOrderRefused},
		{"own instance", ownunits.Instance(ownunits.StationRunner, "1-2-3"), running, control.CodeOrderRefused},
	} {
		w.units = map[string]map[string]string{}
		if c.props != nil {
			w.units[c.unit] = c.props
		}
		data, _ := w.restart(c.unit)
		if c.want != "" {
			w.refused(c.name, data, c.want)
			continue
		}
		before := len(w.ran)
		if code := w.send(data); code != "" || len(w.ran) != before+1 {
			t.Errorf("%s: code %q, ran %q", c.name, code, w.ran)
		}
	}
}

func TestAnAliasRestartsTheServiceByItsOwnName(t *testing.T) {
	w := newWorld(t)
	w.units["sshd.service"] = with(unit("active", "running"), "Id", "ssh.service", "Names", "ssh.service sshd.service")
	w.units["ssh.service"] = w.units["sshd.service"]
	data, _ := w.restart("sshd.service")
	if code := w.send(data); code != "" || w.commands() != "systemctl restart -- ssh.service" {
		t.Errorf("code %q, ran %q", code, w.commands())
	}
}
