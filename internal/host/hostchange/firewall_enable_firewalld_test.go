package hostchange

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// rhelWorld plays a Rocky Linux host without a firewall: dnf, firewall-offline-cmd, the unit of firewalld and Docker,
// below a temporary root. Nothing real is touched.
type rhelWorld struct {
	*fwWorld
	unit   string
	docker bool
	// failOn makes the command with this beginning fail.
	failOn string
}

const (
	zoneFile        = "etc/firewalld/zones/public.xml"
	shippedZoneFile = "usr/lib/firewalld/zones/public.xml"
	shippedZone     = "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<zone>\n  <!-- comes with firewalld -->\n  <short>Public</short>\n" +
		"  <service name=\"cockpit\"/>\n</zone>\n"
)

func (w *rhelWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Builtin {
		return w.fwWorld.Run(ctx, c)
	}
	line := strings.Join(c.Argv, " ")
	w.calls = append(w.calls, line)
	if w.failOn != "" && strings.HasPrefix(line, w.failOn) {
		return nil, errors.New("exit status 1")
	}
	if _, err := os.Stat(w.path("usr/sbin/firewalld")); err != nil && strings.Contains(line, "-- firewalld") {
		return nil, errors.New("Unit firewalld.service not loaded")
	}
	switch {
	case strings.HasPrefix(line, "dnf -y install"):
		return nil, w.install()
	case strings.HasPrefix(line, "dnf -y ") && slices.Contains(c.Argv, "remove"):
		return nil, os.Remove(w.path("usr/sbin/firewalld"))
	case c.Argv[0] == firewallOfflineCmd:
		for _, l := range []string{layerRuntime, layerPermanent} {
			w.firewalld.change(l, c.Argv[2])
		}
		return nil, w.addToZone(c.Argv[2])
	case line == "systemctl start -- firewalld":
		w.kind = fwFirewalld
	case line == "systemctl stop -- firewalld":
		w.kind = "none"
	case strings.HasPrefix(line, "systemctl enable"):
		w.unit = "enabled"
	case strings.HasPrefix(line, "systemctl disable"):
		w.unit = "disabled"
	}
	return nil, nil
}

// addToZone writes the whole zone anew, as firewalld does, with what the option opens.
func (w *rhelWorld) addToZone(option string) error {
	zone, err := os.ReadFile(w.path(zoneFile))
	if err != nil {
		zone, _ = os.ReadFile(w.path(shippedZoneFile))
	}
	entry := "  <service name=\"ssh\"/>\n"
	if p, ok := strings.CutPrefix(option, "--add-port="); ok {
		entry = "  <port port=\"" + strings.TrimSuffix(p, "/tcp") + "\" protocol=\"tcp\"/>\n"
	}
	text := strings.Replace(strings.Replace(string(zone), "  <!-- comes with firewalld -->\n", "", 1), "</zone>", entry+"</zone>", 1)
	return os.WriteFile(w.path(zoneFile), []byte(text), 0o600)
}

func (w *rhelWorld) install() error {
	for _, d := range []string{"usr/sbin", "etc/firewalld/zones", "usr/lib/firewalld/zones"} {
		if err := os.MkdirAll(w.path(d), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(w.path(shippedZoneFile), []byte(shippedZone), 0o644); err != nil {
		return err
	}
	return os.WriteFile(w.path("usr/sbin/firewalld"), nil, 0o755)
}

func (w *rhelWorld) env(inner func(context.Context, string, ...string) ([]byte, error)) func(context.Context, string, ...string) ([]byte, error) {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch call := name + " " + strings.Join(args, " "); call {
		case "systemctl is-active docker":
			if w.docker {
				return []byte("active\n"), nil
			}
			return []byte("inactive\n"), errors.New("exit status 3")
		case "systemctl is-enabled firewalld":
			return []byte(w.unit + "\n"), nil
		}
		if name == firewallOfflineCmd {
			return w.firewalld.run(args, false)
		}
		return inner(ctx, name, args...)
	}
}

// newRHELFixture is a host whose firewalld is installed and off, or missing, with SSH on the given ports.
func newRHELFixture(t *testing.T, installed bool, ssh ...int) (*rhelWorld, *Runner) {
	t.Helper()
	base, r := newReasonFixture(t, "none")
	w := &rhelWorld{fwWorld: base, unit: "disabled"}
	w.sshPorts, w.firewalld = ssh, firewalldWorld{ports: map[string][]string{}, ssh: []string{layerRuntime, layerPermanent}}
	if err := os.RemoveAll(w.path("etc/ufw")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path("etc/os-release"), []byte("ID=rocky\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=10.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if installed {
		if err := w.install(); err != nil {
			t.Fatal(err)
		}
	}
	h := w.host()
	h.Env.Run = w.env(h.Env.Run)
	reg := NewRegistry()
	if err := RegisterFirewallActions(reg, h); err != nil {
		t.Fatal(err)
	}
	r.Registry, r.Exec = reg, w
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	return w, r
}

func (w *rhelWorld) commands() []string {
	return slices.DeleteFunc(slices.Clone(w.calls), func(c string) bool { return strings.HasPrefix(c, builtinPrefix) })
}

func TestFirewalldEnableInstallsOpensSSHBeforeTheStartAndItsUndoRemovesAll(t *testing.T) {
	w, r := newRHELFixture(t, false, 24680)
	w.docker = true
	res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.RevertOpen() {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	wantCalls(t, w.commands(), "dnf -y install firewalld", "firewall-offline-cmd --zone=public --add-port=24680/tcp",
		"systemctl enable -- firewalld", "systemctl start -- firewalld", "systemctl restart -- docker")
	if got := w.list(t); len(got) != 1 || got[0] != (hostfirewall.OpenPort{Port: 24680, Protocol: "tcp", Reason: SSHPortReason}) {
		t.Errorf("list %+v", got)
	}
	w.calls = nil
	u, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	wantCalls(t, w.commands(), "systemctl stop -- firewalld", "systemctl restart -- docker", "dnf -y --setopt=clean_requirements_on_remove=0 remove firewalld")
	for _, f := range []string{zoneFile, "etc/qhost/port-reasons.json", "etc/qhost-deploy/firewall-ports.json"} {
		if _, err := os.Stat(w.path(f)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the undo left %s: %v", f, err)
		}
	}
}

func TestFirewalldEnableOfAnInstalledFirewalldKeepsWhatItsZoneOpens(t *testing.T) {
	w, r := newRHELFixture(t, true, 22)
	res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	wantCalls(t, w.commands(), "systemctl enable -- firewalld", "systemctl start -- firewalld")
	w.calls = nil
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	wantCalls(t, w.commands(), "systemctl stop -- firewalld", "systemctl disable -- firewalld")

	w, r = newRHELFixture(t, true, 22)
	w.firewalld.ssh = nil
	if res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil); err != nil || res.Entry.Result != ResultApplied ||
		!slices.Contains(w.calls, "firewall-offline-cmd --zone=public --add-service=ssh") {
		t.Fatalf("a zone without SSH: %v %+v %q", err, res.Entry, w.calls)
	}
}

func TestFirewalldEnableIsTakenBackWhenAStepFails(t *testing.T) {
	w, r := newRHELFixture(t, true, 24680)
	w.docker, w.failOn = true, "systemctl restart"
	res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
	if err != nil || res.Entry.Result == ResultApplied || w.kind != "none" {
		t.Fatalf("%v %+v, firewall %s", err, res.Entry, w.kind)
	}
}

func TestFirewalldEnableRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(w *rhelWorld)
		want  string
	}{
		"runs already": {func(w *rhelWorld) { w.kind = fwFirewalld }, "nothing to do"},
		"masked":       {func(w *rhelWorld) { w.unit = "masked" }, "masked"},
		"no ssh port":  {func(w *rhelWorld) { w.sshErr = errors.New("demo") }, "sshd -T"},
	} {
		w, r := newRHELFixture(t, true, 22)
		tc.setup(w)
		if _, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil); !isRefused(err, tc.want) || len(w.calls) != 0 {
			t.Errorf("%s: %v %q", name, err, w.calls)
		}
	}
}
