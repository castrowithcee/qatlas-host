package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// tableWorld plays nft, the unit of the table and Docker under firewalld. The table is loaded only from its file, as
// nft -f does, so a test sees the ports the file released.
type tableWorld struct {
	loaded   bool
	released []hostfirewall.OpenPort
	active   bool
	enabled  bool
	docker   bool
	legacy   bool // iptables -V names the legacy backend
	// foreign is a table inet qhost that qhost did not load.
	foreign    bool
	failEnable bool
}

func (t *tableWorld) read(name string, args []string) ([]byte, bool, error) {
	switch name + " " + strings.Join(args, " ") {
	case "nft list tables":
		out := "table inet firewalld\n"
		if t.loaded || t.foreign {
			out += "table inet qhost\n"
		}
		return []byte(out), true, nil
	case "iptables -V":
		if t.legacy {
			return []byte("iptables v1.8.9 (legacy)\n"), true, nil
		}
		return []byte("iptables v1.8.10 (nf_tables)\n"), true, nil
	case "systemctl is-active docker":
		return activeOut(t.docker)
	case "systemctl is-active " + hostfirewall.ContainerUnit:
		return activeOut(t.active)
	}
	return nil, false, nil
}

func activeOut(on bool) ([]byte, bool, error) {
	if on {
		return []byte("active\n"), true, nil
	}
	return []byte("inactive\n"), true, errors.New("exit status 3")
}

// runTable plays the commands of the table; done is false for every other command.
func (w *fwWorld) runTable(c Command) (bool, error) {
	t := &w.table
	unit := w.path(hostfirewall.ContainerUnitPath)
	if len(c.Argv) > 3 && c.Argv[0] == "rm" {
		return true, removeDemoFiles(c.Argv[3:])
	}
	switch strings.Join(c.Argv, " ") {
	case "nft -f " + w.path(hostfirewall.ContainerTableFile):
		return true, t.load(w)
	case "nft " + tableUnload.Argv[1]:
		t.loaded, t.released = false, nil
		return true, nil
	case "systemctl daemon-reload":
		return true, nil
	case "systemctl enable --now -- " + hostfirewall.ContainerUnit:
		if _, err := os.Stat(unit); err != nil || t.failEnable {
			return true, errors.New("Failed to enable unit")
		}
		t.enabled, t.active = true, true
		return true, t.load(w)
	case "systemctl disable --now -- " + hostfirewall.ContainerUnit:
		if _, err := os.Stat(unit); err != nil {
			return true, errors.New("Unit file does not exist")
		}
		t.enabled, t.active = false, false
		return true, nil
	}
	return false, nil
}

// removeDemoFiles plays rm -f --.
func removeDemoFiles(paths []string) error {
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (t *tableWorld) load(w *fwWorld) error {
	data, err := os.ReadFile(w.path(hostfirewall.ContainerTableFile))
	if err != nil {
		return err
	}
	ports, err := hostfirewall.ParseContainerTable(data)
	if err != nil {
		return err
	}
	t.loaded, t.released = true, ports
	return nil
}

func (t *tableWorld) releases(port int, proto string) bool {
	return slices.Contains(t.released, hostfirewall.OpenPort{Port: port, Protocol: proto})
}

// newTableFixture is a host that firewalld leads, with Docker running and publishing demoNat. The zone opens the SSH
// port 2222 and 9443/tcp in both configurations and 51820/udp in the permanent one only.
func newTableFixture(t *testing.T) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newFirewalldFixture(t)
	w.firewalld.ports = map[string][]string{
		layerRuntime:   {"2222/tcp", "9443/tcp"},
		layerPermanent: {"2222/tcp", "9443/tcp", "51820/udp"},
	}
	for _, d := range []string{"etc/docker", "etc/systemd/system", "usr/sbin"} {
		if err := os.MkdirAll(w.path(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{"etc/docker/daemon.json": "{}\n", "usr/sbin/nft": "demo program\n",
		hostfirewall.ReasonsFile[1:]: string(hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{{Port: 9443, Protocol: "tcp", Reason: "demo admin panel"}}))} {
		if err := os.WriteFile(w.path(name), []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	w.containers = containerWorld{nat: map[string]string{"iptables": demoNat}}
	w.table.docker = true
	return w, r
}

func (w *fwWorld) tableCalls() []string {
	var out []string
	for _, c := range w.calls {
		if !strings.HasPrefix(c, "[builtin]") {
			out = append(out, c)
		}
	}
	return out
}

func TestFirewalldContainersSetsUpTheTableAndOpensPublishedPorts(t *testing.T) {
	w, r := newTableFixture(t)
	plan, err := r.Registry.Preview(ActionFirewallContainers, nil)
	if err != nil || !strings.Contains(plan.Sentence, hostfirewall.ContainerUnit) || !strings.Contains(plan.Commands[0].Display(), zonePlaceholder) {
		t.Fatalf("preview %v %q %v", err, plan.Sentence, plan.Commands)
	}
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	want := []string{
		"firewall-cmd --zone=public --add-port=8080/tcp",
		"firewall-cmd --permanent --zone=public --add-port=8080/tcp",
		"firewall-cmd --zone=public --add-port=51820/udp",
		"systemctl daemon-reload",
		"systemctl enable --now -- " + hostfirewall.ContainerUnit,
	}
	if got := w.tableCalls(); !slices.Equal(got, want) {
		t.Errorf("commands %q, want %q", got, want)
	}
	assertTableSetUp(t, w)
}

// assertTableSetUp checks the host after the setup of newTableFixture.
func assertTableSetUp(t *testing.T, w *fwWorld) {
	t.Helper()
	for _, p := range []hostfirewall.OpenPort{{Port: 2222, Protocol: "tcp"}, {Port: 8080, Protocol: "tcp"}, {Port: 9443, Protocol: "tcp"}, {Port: 51820, Protocol: "udp"}} {
		if !w.table.releases(p.Port, p.Protocol) {
			t.Errorf("the table does not release %+v: %+v", p, w.table.released)
		}
	}
	if len(w.table.released) != 4 || !w.table.enabled {
		t.Errorf("table %+v", w.table)
	}
	reasons := w.reasons(t)
	if hostfirewall.ReasonOf(reasons, "tcp", 8080) != hostfirewall.DockerPortReason || hostfirewall.ReasonOf(reasons, "udp", 51820) != hostfirewall.DockerPortReason ||
		hostfirewall.ReasonOf(reasons, "tcp", 9443) != "demo admin panel" {
		t.Errorf("reasons %+v", reasons)
	}
	if got := w.list(t); len(got) != 4 || got[1] != dockerPort(8080, "tcp") {
		t.Errorf("list %+v", got)
	}
	if got := w.read(t, hostfirewall.ContainerUnitPath); got != hostfirewall.ContainerUnitContent {
		t.Errorf("unit %q", got)
	}
}

func TestFirewalldContainersUndoRemovesTheTableAndClosesWhatItOpened(t *testing.T) {
	w, r := newTableFixture(t)
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"3000", "tcp", "demo api"}, nil); err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	u, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied || u.Entry.Check != CheckPassed {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	want := []string{
		"systemctl disable --now -- " + hostfirewall.ContainerUnit,
		tableUnload.Display(),
		"rm -f -- " + w.path(hostfirewall.ContainerUnitPath) + " " + w.path(hostfirewall.ContainerTableFile),
		"systemctl daemon-reload",
		"firewall-cmd --zone=public --remove-port=8080/tcp",
		"firewall-cmd --permanent --zone=public --remove-port=8080/tcp",
		"firewall-cmd --zone=public --remove-port=51820/udp",
	}
	if got := w.tableCalls(); !slices.Equal(got, want) {
		t.Errorf("commands %q, want %q", got, want)
	}
	assertTableGone(t, w)
	// 51820/udp was in the permanent configuration before and stays there; 3000 was opened by hand.
	if !slices.Equal(w.firewalld.ports[layerRuntime], []string{"2222/tcp", "9443/tcp", "3000/tcp"}) ||
		!slices.Contains(w.firewalld.ports[layerPermanent], "51820/udp") || slices.Contains(w.firewalld.ports[layerPermanent], "8080/tcp") {
		t.Errorf("ports %v", w.firewalld.ports)
	}
	reasons := w.reasons(t)
	if len(reasons) != 2 || hostfirewall.ReasonOf(reasons, "tcp", 3000) != "demo api" {
		t.Errorf("reasons %+v", reasons)
	}
	if got := w.list(t); len(got) != 3 || got[1].Port != 3000 {
		t.Errorf("list %+v", got)
	}
}

// assertTableGone checks that the table, the unit and its file are gone.
func assertTableGone(t *testing.T, w *fwWorld) {
	t.Helper()
	if w.table.loaded || w.table.enabled {
		t.Errorf("table %+v", w.table)
	}
	for _, p := range []string{hostfirewall.ContainerUnitPath, hostfirewall.ContainerTableFile} {
		if _, err := os.Stat(w.path(p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there", p)
		}
	}
}

func TestFirewalldContainersUndoKeepsTheSSHPortAndAChangedReason(t *testing.T) {
	w, r := newTableFixture(t)
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallReasonSet, []string{"51820", "udp", "demo vpn"}, nil); err != nil {
		t.Fatal(err)
	}
	w.sshPorts = []int{8080}
	w.calls = nil
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	for _, c := range w.firewallCmds() {
		t.Errorf("no port may be closed: %s", c)
	}
}

func TestFirewalldOpenKeepsTheTable(t *testing.T) {
	w, r := newTableFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil {
		t.Fatal(err)
	}
	plan, err := r.Registry.Preview(ActionFirewallOpen, []string{"3000", "tcp", "demo api"})
	if err != nil || !strings.Contains(plan.Sentence, hostfirewall.ContainerTableFile) || !slices.Contains(displays(plan.Commands), "nft -f "+w.path(hostfirewall.ContainerTableFile)) {
		t.Fatalf("preview %v %q %v", err, plan.Sentence, plan.Commands)
	}
	w.calls = nil
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"3000", "tcp", "demo api"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if !w.table.releases(3000, "tcp") || !slices.Contains(w.calls, "nft -f "+w.path(hostfirewall.ContainerTableFile)) {
		t.Errorf("the table must release the port: %+v %q", w.table.released, w.calls)
	}
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied || w.table.releases(3000, "tcp") {
		t.Fatalf("undo: %v %+v %+v", err, u.Entry, w.table.released)
	}
}

func TestFirewalldCloseKeepsTheTable(t *testing.T) {
	w, r := newTableFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil {
		t.Fatal(err)
	}
	closed, err := r.Apply(t.Context(), ActionFirewallClose, []string{"8080", "tcp"}, nil)
	if err != nil || closed.Entry.Result != ResultApplied || w.table.releases(8080, "tcp") {
		t.Fatalf("close: %v %+v %+v", err, closed.Entry, w.table.released)
	}
	if u, err := r.Undo(t.Context(), closed.Entry.ID); err != nil || u.Entry.Result != ResultApplied || !w.table.releases(8080, "tcp") {
		t.Fatalf("undo of close: %v %+v %+v", err, u.Entry, w.table.released)
	}
}

func TestFirewalldContainersRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(w *fwWorld)
		want string
	}{
		"docker stopped":  {func(w *fwWorld) { w.table.docker = false }, "Docker does not run"},
		"docker nftables": {func(w *fwWorld) { writeDemo(w, "etc/docker/daemon.json", `{"firewall-backend": "nftables"}`) }, "nftables"},
		"iptables legacy": {func(w *fwWorld) { w.table.legacy = true }, "iptables-nft"},
		"nft missing":     {func(w *fwWorld) { _ = os.Remove(w.path("usr/sbin/nft")) }, "nftables first"},
		"foreign table":   {func(w *fwWorld) { w.table.foreign = true }, "did not set up"},
		"foreign unit":    {func(w *fwWorld) { writeDemo(w, "usr/lib/systemd/system/"+hostfirewall.ContainerUnit, "[Unit]\n") }, "exists already"},
		"file only":       {func(w *fwWorld) { writeDemo(w, hostfirewall.ContainerTableFile, "table inet qhost {}\n") }, "cannot tell"},
		"foreign file": {func(w *fwWorld) {
			writeDemo(w, hostfirewall.ContainerTableFile, "table inet qhost {}\n")
			writeDemo(w, hostfirewall.ContainerUnitPath, hostfirewall.ContainerUnitContent)
		}, "not written by qhost"},
		"newer file": {func(w *fwWorld) {
			writeDemo(w, hostfirewall.ContainerTableFile, "# qhost firewall for containers, format 2\n")
			writeDemo(w, hostfirewall.ContainerUnitPath, hostfirewall.ContainerUnitContent)
		}, "newer"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newTableFixture(t)
			tc.set(w)
			var ref *RefusedError
			if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); !errors.As(err, &ref) || !strings.Contains(ref.Msg, tc.want) {
				t.Fatalf("got %v, want a refusal with %q", err, tc.want)
			}
			if len(w.calls) != 0 || w.firewalld.changes != 0 {
				t.Errorf("nothing may run: %v", w.calls)
			}
		})
	}
}

func TestFirewalldContainersRefusesTheSecondSetup(t *testing.T) {
	_, r := newTableFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); !errors.As(err, &ref) || !strings.Contains(ref.Msg, "on already") {
		t.Fatalf("got %v", err)
	}
}

func writeDemo(w *fwWorld, name, content string) {
	_ = os.MkdirAll(filepath.Dir(w.path(name)), 0o755)
	_ = os.WriteFile(w.path(name), []byte(content), 0o644)
}

func TestFirewalldContainersFailedSetupGoesBack(t *testing.T) {
	w, r := newTableFixture(t)
	w.table.failEnable = true
	list := w.read(t, hostfirewall.ReasonsFile)
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	for _, p := range []string{hostfirewall.ContainerUnitPath, hostfirewall.ContainerTableFile, hostfirewall.PortsFile} {
		if _, err := os.Stat(w.path(p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there", p)
		}
	}
	if w.read(t, hostfirewall.ReasonsFile) != list || w.table.loaded {
		t.Errorf("reasons or table not back: %+v", w.table)
	}
	if !slices.Equal(w.firewalld.ports[layerRuntime], []string{"2222/tcp", "9443/tcp"}) || slices.Contains(w.firewalld.ports[layerPermanent], "8080/tcp") {
		t.Errorf("ports %v", w.firewalld.ports)
	}
}

func TestFirewalldContainersAreTakenBackAfterTheDeadline(t *testing.T) {
	w, r := newTableFixture(t)
	r.RevertAfter = 10 * time.Minute
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.RevertAt.IsZero() {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	r.Now = func() time.Time { return res.Entry.RevertAt.Add(time.Second) }
	back, err := r.RevertDue(t.Context(), res.Entry.ID)
	if err != nil || back.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, back.Entry)
	}
	if w.table.loaded || slices.Contains(w.firewalld.ports[layerRuntime], "8080/tcp") {
		t.Errorf("not taken back: %+v %v", w.table, w.firewalld.ports)
	}
}
