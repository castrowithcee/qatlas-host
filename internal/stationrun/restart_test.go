package stationrun

import (
	"errors"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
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
	// The instance of a template is derived, never written out.
	getty := ownunits.Instance("getty", "tty1")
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
		{"console", getty, running, control.CodeOrderNeedsApproval},
		{"reboots when it ends", web, with(running, "SuccessAction", "reboot"), control.CodeOrderNeedsApproval},
		{"reboots when it fails", web, with(running, "FailureAction", "reboot-force"), control.CodeOrderNeedsApproval},
		{"reboots when restarted often", web, with(running, "StartLimitAction", "poweroff"), control.CodeOrderNeedsApproval},
		{"pulls in a reboot", web, with(running, "Wants", "demo-db.service reboot.target"), control.CodeOrderNeedsApproval},
		{"fails into the emergency shell", web, with(running, "OnFailure", "emergency.target"), control.CodeOrderNeedsApproval},
		{"stops the console with it", web, with(running, "RequiredBy", getty), control.CodeOrderNeedsApproval},

		{"starts of a day are counted", web, with(running, "StartLimitIntervalUSec", "1d"), control.CodeOrderNeedsApproval},
		{"starts are counted for ever", web, with(running, "StartLimitIntervalUSec", "infinity"), control.CodeOrderNeedsApproval},
		{"starts are not counted", web, with(running, "StartLimitIntervalUSec", "0"), ""},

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
		w.pass(minGap)
		data, _ = w.restart(c.unit)
		before := len(w.ran)
		if code := w.send(data); code != "" || len(w.ran) != before+1 {
			t.Errorf("%s: code %q, ran %q", c.name, code, w.ran)
		}
	}
}

func TestAServiceThatEndsOrGuardsTheHostNeedsAnApproval(t *testing.T) {
	const ssh = "ssh.service"
	running := unit("active", "running")
	for _, c := range []struct {
		name  string
		unit  string
		props map[string]string
	}{
		{"running reboot", "systemd-reboot.service", running},
		{"running poweroff", "systemd-poweroff.service", running},
		{"root shell", "debug-shell.service", running},
		{"serial console", ownunits.Instance("serial-getty", "ttyS0"), running},
		{"alias of the reboot", "demo-alias.service", with(running, "Id", "systemd-reboot.service", "Names", "systemd-reboot.service demo-alias.service")},
		{"alias of a login screen", "gdm.service", with(running, "Id", "gdm.service", "Names", "gdm.service display-manager.service")},

		{"SSH", ssh, running},
		{"SSH by its other name", "sshd.service", running},
		{"alias of SSH", "demo-alias.service", with(running, "Id", ssh, "Names", ssh+" demo-alias.service")},
		{"further name of SSH", web, with(running, "Id", web, "Names", web+" "+ssh)},
		{"session of a user", ownunits.Instance("user", "1000"), running},
		{"Tailscale", "tailscaled.service", running},
		{"OpenVPN", "openvpn.service", running},
		{"OpenVPN server", ownunits.Instance("openvpn-server", "demo"), running},
		{"WireGuard", ownunits.Instance("wg-quick", "wg0"), running},
		{"NetBird", "netbird.service", running},
		{"Headscale", "headscale.service", running},
		{"strongSwan", "strongswan-starter.service", running},
		{"network", "systemd-networkd.service", running},
		{"login manager", "systemd-logind.service", running},
		{"ufw", "ufw.service", running},
		{"nftables", "nftables.service", running},
		{"firewalld", "firewalld.service", running},
		{"fail2ban", "fail2ban.service", running},
		{"CrowdSec", "crowdsec.service", running},
		{"bouncer of CrowdSec", "crowdsec-firewall-bouncer.service", running},
	} {
		w := newWorld(t)
		w.units[c.unit] = c.props
		data, _ := w.restart(c.unit)
		w.refused(c.name, data, control.CodeOrderNeedsApproval)
	}
}

func TestAnAliasRestartsTheServiceByItsOwnName(t *testing.T) {
	w := newWorld(t)
	w.units["demo-alias.service"] = with(unit("active", "running"), "Id", "demo-db.service", "Names", "demo-db.service demo-alias.service")
	w.units["demo-db.service"] = w.units["demo-alias.service"]
	data, _ := w.restart("demo-alias.service")
	if code := w.send(data); code != "" || w.commands() != "systemctl restart -- demo-db.service" {
		t.Errorf("code %q, ran %q", code, w.commands())
	}
}

func TestAServiceIsRestartedOnceWithinItsGap(t *testing.T) {
	for limit, gap := range map[string]time.Duration{"0": time.Minute, "10s": time.Minute, "5min 30s": 5*time.Minute + 30*time.Second, "1h": time.Hour} {
		w := newWorld(t)
		w.units[web] = with(unit("active", "running"), "StartLimitIntervalUSec", limit)
		w.units["demo-alias.service"] = with(w.units[web], "Id", web, "Names", web+" demo-alias.service")
		w.units["demo-db.service"] = unit("active", "running")
		first, _ := w.restart(web)
		if code := w.send(first); code != "" {
			t.Fatal(code)
		}
		w.pass(gap - time.Second)
		second, number := w.restart("demo-alias.service")
		w.refused(limit+" too early", second, control.CodeOrderBusy)
		if got := w.state("desk", number); got != control.CodeOrderUnknown {
			t.Errorf("%s: the refused order used its number: %s", limit, got)
		}
		if other, _ := w.restart("demo-db.service"); w.send(other) != "" {
			t.Errorf("%s: another service is held back too", limit)
		}
		w.pass(time.Second)
		if code := w.send(second); code != "" {
			t.Errorf("%s: the same order after the gap: %s", limit, code)
		}
	}
}

func TestOrdersForOneServiceAtTheSameTimeRestartItOnce(t *testing.T) {
	w := newWorld(t)
	client := w.socket()
	var wg sync.WaitGroup
	var done, busy atomic.Int32
	for range 8 {
		data, _ := w.restart(web)
		wg.Go(func() {
			_, err := client.Run(t.Context(), "desk", data, nil)
			var refused *Error
			switch {
			case err == nil:
				done.Add(1)
			case errors.As(err, &refused) && refused.Code == control.CodeOrderBusy:
				busy.Add(1)
			default:
				t.Errorf("run: %v", err)
			}
		})
	}
	wg.Wait()
	if done.Load() != 1 || busy.Load() != 7 {
		t.Errorf("%d ran, %d busy", done.Load(), busy.Load())
	}
	testwait.Until(t, 5*time.Second, "the restart", func() bool { return w.commands() == restartWeb })
}

func TestOtherOrdersDoNotMakeAStationForgetARestart(t *testing.T) {
	w := newWorld(t)
	w.units[web] = with(unit("active", "running"), "StartLimitIntervalUSec", "1h")
	first, number := w.restart(web)
	if code := w.send(first); code != "" {
		t.Fatal(code)
	}
	w.told(number)
	for range stationrecords.MaxPerStation - 1 {
		o := stationorder.New(w.host, "desk", "service.restart", []string{"demo-db.service"}, w.clock())
		c, err := w.runner.Records.Claim(o, o.Args, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.runner.Records.Finish(c, stateDone, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	w.pass(30 * time.Minute)
	other, _ := w.order("desk", "service.restart", "demo-web2.service")
	w.units["demo-web2.service"] = unit("active", "running")
	w.refused("one more than fit", other, control.CodeOrderBusy)
	again, _ := w.restart(web)
	w.refused("the first service again", again, control.CodeOrderBusy)
}
