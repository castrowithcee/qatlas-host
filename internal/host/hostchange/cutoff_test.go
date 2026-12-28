package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// stopped is what ends a run in these tests at one point, like the end of its process: nothing after it runs, but the
// lock of the journal is free, as the kernel leaves it.
type stopped struct{}

type stopper struct {
	Executor
	at, passed int
}

// pass ends the run at the point with the number at.
func (s *stopper) pass() {
	if s.passed == s.at {
		panic(stopped{})
	}
	s.passed++
}

func (s *stopper) Run(ctx context.Context, c Command) ([]byte, error) {
	s.pass()
	return s.Executor.Run(ctx, c)
}

// stopAt runs do, which changes the host through r, and ends it at the point with the number at: before each command,
// then after the last one, then after the deadline moved. It reports false when do ended before the point.
func stopAt(r *Runner, at int, do func()) (ended bool) {
	exec, order := r.Exec, r.OrderRevert
	s := &stopper{Executor: exec, at: at}
	orders := 0
	r.Exec = s
	r.OrderRevert = func(ctx context.Context, id string, t time.Time, stands bool) error {
		if orders++; orders == 1 {
			return order(ctx, id, t, stands)
		}
		s.pass()
		err := order(ctx, id, t, stands)
		s.pass()
		return err
	}
	defer func() {
		r.Exec, r.OrderRevert = exec, order
		if p := recover(); p != nil {
			if _, ended = p.(stopped); !ended {
				panic(p)
			}
		}
	}()
	do()
	return false
}

// cutHost is an invented host on which one action with a deadline runs. state is all of the host that the action touches.
type cutHost struct {
	r      *Runner
	root   string
	action string
	args   []string
	secret []byte
	// noDefault: the action has no deadline of its own.
	noDefault bool
	// with, if set, adds to the context of the change.
	with  func(context.Context) context.Context
	state func(t *testing.T) string
}

func (h cutHost) apply(t *testing.T) {
	t.Helper()
	if res, err := h.run(t); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%s: %s: %s %s %v", h.action, res.Entry.Result, res.Entry.Error, res.Entry.CheckError, err)
	}
}

func (h cutHost) run(t *testing.T) (Result, error) {
	if h.r.RevertAfter = 0; h.noDefault {
		h.r.RevertAfter = 10 * time.Minute
	}
	ctx := t.Context()
	if h.with != nil {
		ctx = h.with(ctx)
	}
	return h.r.Apply(ctx, h.action, h.args, h.secret)
}

// files is every file below root with its rights and content; the lines of a rule file of ufw in a fixed order, because
// ufw adds a rule at the end.
func files(t *testing.T, root string) string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if d.Type() == fs.ModeSymlink {
			to, err := os.Readlink(p)
			out[strings.TrimPrefix(p, root)] = "link to " + to
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fi, err := d.Info()
		text := string(data)
		if strings.HasSuffix(p, ".rules") {
			lines := strings.Split(strings.TrimSpace(text), "\n")
			slices.Sort(lines)
			text = strings.Join(lines, "\n")
		}
		out[strings.TrimPrefix(p, root)] = fmt.Sprintf("%04o %s", fi.Mode().Perm(), text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, p := range slices.Sorted(maps.Keys(out)) {
		fmt.Fprintf(&b, "== %s %s\n", p, out[p])
	}
	return b.String()
}

func portCutHost(t *testing.T, socket, rhel, semanage, before bool) cutHost {
	f := newPortFixture(t, socket)
	if rhel {
		f.onRHEL(t, semanage)
	}
	if before { // a port moved before
		f.write(t, SSHPortDropIn, "# Written by qhost: the ports of SSH, in a longer form than today.\nPort 22\n")
	}
	return cutHost{r: f.runner, root: f.root, action: ActionSSHPort, args: []string{"23456"}, state: func(t *testing.T) string {
		_, err := os.Stat(f.path(sshSocketDir))
		return files(t, f.root) + fmt.Sprint(f.labels, err == nil)
	}}
}

func hardenCutHost(t *testing.T) cutHost {
	f := newSSHFixture(t, includeLine, true)
	f.runner.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	return cutHost{r: f.runner, root: f.root, action: ActionSSHHarden, noDefault: true, state: func(t *testing.T) string { return files(t, f.root) }}
}

func enableCutHost(t *testing.T, installed bool) cutHost {
	w, r := newEnableFixture(t, installed)
	w.sshPorts = []int{2222, 2223}
	return cutHost{r: r, root: w.root, action: ActionFirewallEnable, state: func(t *testing.T) string {
		unit := w.unit
		if !w.installed {
			unit = ""
		}
		return files(t, w.root) + fmt.Sprint(w.on, w.installed, unit)
	}}
}

func enableRHELCutHost(t *testing.T, installed bool, zone string) cutHost {
	w, r := newRHELFixture(t, installed, 22, 24680)
	w.docker = true
	w.firewalld.ssh = nil
	if zone != "" {
		if err := os.WriteFile(w.path(zoneFile), []byte(zone), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cutHost{r: r, root: w.root, action: ActionFirewallEnable, state: func(t *testing.T) string {
		unit, all := w.unit, files(t, w.root)
		if !strings.Contains(all, "/usr/sbin/firewalld") {
			unit = ""
			// The fake of dnf leaves the zone the package came with.
			all = strings.Replace(all, "== /"+shippedZoneFile+" 0644 "+shippedZone+"\n", "", 1)
		}
		return all + fmt.Sprint(w.kind, unit)
	}}
}

func closeCutHost(t *testing.T) cutHost {
	f := newSSHExtFixture(t)
	return cutHost{r: f.r, root: f.w.root, action: ActionSSHCloseExternal, args: []string{vpnNet}, state: func(t *testing.T) string { return files(t, f.w.root) }}
}

func closeZoneCutHost(t *testing.T, services ...string) cutHost {
	f, world, _ := newSSHZoneFixture(t)
	for _, l := range world.layers {
		if len(services) > 0 {
			f.w.sshPorts = []int{22}
			l.objects["--zone=public"]["ports"], l.objects["--zone=public"]["services"] = nil, services
		}
	}
	return cutHost{r: f.r, root: f.w.root, action: ActionSSHCloseExternal, args: []string{vpnNet}, state: func(t *testing.T) string {
		out := files(t, f.w.root)
		for name, l := range world.snapshot() {
			for _, lists := range l.objects {
				for _, list := range lists {
					slices.Sort(list)
				}
			}
			out += fmt.Sprintf("%s %v\n", name, l.objects)
		}
		return sortedLines(out)
	}}
}

// changedLines are the lines that only one of two states has.
func changedLines(before, after string) string {
	var out strings.Builder
	was, is := strings.Split(before, "\n"), strings.Split(after, "\n")
	for _, side := range []struct {
		mark          string
		lines, others []string
	}{{"-", was, is}, {"+", is, was}} {
		for _, l := range side.lines {
			if !slices.Contains(side.others, l) {
				fmt.Fprintf(&out, "%s %s\n", side.mark, l)
			}
		}
	}
	return out.String()
}

func sortedLines(s string) string {
	lines := strings.Split(s, "\n")
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func takeoverCutHost(t *testing.T, kind string) cutHost {
	tk := nftTakeover()
	if kind == hostfirewall.TakeoverIptables {
		tk.Remove = []hostfirewall.Removal{
			{Program: "iptables", Rule: []string{"-p", "tcp", "--dport", "22", "-j", "ACCEPT"}, Position: 2},
			{Program: "iptables", Rule: []string{"-p", "tcp", "--dport", "6000:6010", "-j", "ACCEPT"}, Position: 3},
			{Program: "ip6tables", Rule: []string{"-p", "tcp", "--dport", "22", "-j", "ACCEPT"}, Position: 1},
		}
	}
	w, r := newTakeoverFixture(t, tk)
	w.units["netfilter-persistent.service"] = "enabled"
	setUpStep1(t, w, r, []string{kind, "22/tcp", "6000:6010/tcp"})
	return cutHost{r: r, root: w.root, action: ActionFirewallTakeoverOff, args: []string{kind}, noDefault: true, state: func(t *testing.T) string {
		present := make([]string, len(w.present))
		for i, p := range w.present {
			present[i] = fmt.Sprintf("%+v", p)
		}
		slices.Sort(present)
		return files(t, w.root) + fmt.Sprint(present, w.units)
	}}
}

func restoreFirewallCutHost(t *testing.T, kind, reasons string) cutHost {
	w, r, _ := restoreFirewallFixture(t, kind, fwUFW)
	if reasons != "" {
		if err := os.WriteFile(w.path(hostfirewall.ReasonsFile), []byte(reasons), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	// The undo writes the list for the ports that are open then, so it has to be there and right before.
	if res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9443", "tcp", "demo admin panel"}, nil); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	return cutHost{r: r, root: w.root, action: ActionBackupRestoreFirewall, args: restoreArgs("443/tcp", "6000:6010/udp", "8080/tcp"), state: func(t *testing.T) string {
		return files(t, w.root) + fmt.Sprint(w.firewalld.ports)
	}}
}

func restoreFirewallContainersCutHost(t *testing.T) cutHost {
	w, r := newContainerFixture(t)
	newRestoreWorld(t)
	if err := RegisterFirewallRestoreAction(r.Registry, w.host()); err != nil {
		t.Fatal(err)
	}
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	if res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	return cutHost{r: r, root: w.root, action: ActionBackupRestoreFirewall, args: restoreArgs("443/tcp"), state: func(t *testing.T) string { return files(t, w.root) }}
}

func restoreSSHCutHost(t *testing.T, before string) cutHost {
	w := newRestoreSSHWorld(t)
	w.addOldKey(t, "ecdsa") // a type that is not here before
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	if before != "" {
		w.write(t, SSHRestoredDropIn, before)
	}
	return cutHost{r: w.r, root: w.root, action: ActionBackupRestoreSSH, args: []string{"disk", "0123abcd", RestoreSSHKeys, maxAuthTries}, state: func(t *testing.T) string {
		return files(t, w.path("/etc")) + fmt.Sprint(w.kept(t))
	}}
}

var zoneBefore = "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<zone>\n  <short>Public</short>\n  <port protocol=\"tcp\" port=\"9443\"/>\n</zone>\n"

// cutHosts are the invented hosts by "<action>" or "<action>, <what is special>".
func cutHosts() map[string]func(t *testing.T) cutHost {
	out := deadlineCutHosts()
	for _, more := range []map[string]func(t *testing.T) cutHost{userCutHosts(), fileCutHosts(), firewallCutHosts(), firewallSetupCutHosts(),
		reasonCutHosts(), securityCutHosts(), addressCutHosts(), serviceCutHosts(), backupCutHosts(), recipeCutHosts(), ownCutHosts(), releaseCutHosts(), stackCutHosts(), vpnCutHosts()} {
		maps.Copy(out, more)
	}
	return out
}

func deadlineCutHosts() map[string]func(t *testing.T) cutHost {
	reasons := string(hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{{Port: 443, Protocol: "tcp", Reason: "kept from before"}}))
	return map[string]func(t *testing.T) cutHost{
		"ssh.port":                                   func(t *testing.T) cutHost { return portCutHost(t, false, false, false, false) },
		"ssh.port, moved before":                     func(t *testing.T) cutHost { return portCutHost(t, false, false, false, true) },
		"ssh.port, socket":                           func(t *testing.T) cutHost { return portCutHost(t, true, false, false, false) },
		"ssh.port, SELinux":                          func(t *testing.T) cutHost { return portCutHost(t, false, true, true, false) },
		"ssh.harden":                                 hardenCutHost,
		"firewall.enable, ufw missing":               func(t *testing.T) cutHost { return enableCutHost(t, false) },
		"firewall.enable, ufw installed":             func(t *testing.T) cutHost { return enableCutHost(t, true) },
		"firewall.enable, firewalld missing":         func(t *testing.T) cutHost { return enableRHELCutHost(t, false, "") },
		"firewall.enable, firewalld installed":       func(t *testing.T) cutHost { return enableRHELCutHost(t, true, "") },
		"firewall.enable, firewalld with a zone":     func(t *testing.T) cutHost { return enableRHELCutHost(t, true, zoneBefore) },
		"ssh.close-external, ufw":                    closeCutHost,
		"ssh.close-external, firewalld":              func(t *testing.T) cutHost { return closeZoneCutHost(t) },
		"ssh.close-external, firewalld with service": func(t *testing.T) cutHost { return closeZoneCutHost(t, "cockpit", "ssh") },
		"firewall.takeover-other-off, nftables":      func(t *testing.T) cutHost { return takeoverCutHost(t, hostfirewall.TakeoverNftables) },
		"firewall.takeover-other-off, iptables":      func(t *testing.T) cutHost { return takeoverCutHost(t, hostfirewall.TakeoverIptables) },
		"backup.restore-firewall, ufw":               func(t *testing.T) cutHost { return restoreFirewallCutHost(t, fwUFW, "") },
		"backup.restore-firewall, firewalld":         func(t *testing.T) cutHost { return restoreFirewallCutHost(t, fwFirewalld, "") },
		"backup.restore-firewall, with reasons":      func(t *testing.T) cutHost { return restoreFirewallCutHost(t, fwFirewalld, reasons) },
		"backup.restore-firewall, containers":        restoreFirewallContainersCutHost,
		"backup.restore-ssh":                         func(t *testing.T) cutHost { return restoreSSHCutHost(t, "") },
		"backup.restore-ssh, restored before": func(t *testing.T) cutHost {
			return restoreSSHCutHost(t, restoredSSHHead+"LoginGraceTime 60\n")
		},
	}
}

// TestChangeWithADeadlineStopsAnywhere ends the process of each action before its first command, after each command and at
// its end, and in each case also the process of the take-back at each of its points. Then the host is as before.
func TestChangeWithADeadlineStopsAnywhere(t *testing.T) {
	hostsInMemory(t)
	for name, build := range cutHosts() {
		t.Run(name, func(t *testing.T) {
			at := 0
			for more := true; more; at++ {
				first, step := pairsOf(at)
				for back, again := first, true; more && again; back += step {
					h := build(t)
					before := h.state(t)
					if more = stopAt(h.r, at, func() { h.apply(t) }); more {
						again = takeBackStopped(t, h, back)
						if after := h.state(t); after != before {
							t.Fatalf("the change stopped at %d, the take-back at %d (%v):\n%s", at, back, again, changedLines(before, after))
						}
					}
				}
			}
			// Before the one command, after it and after the deadline moved.
			if at < 4 {
				t.Errorf("only %d points", at)
			}
		})
	}
}

// hostsInMemory puts the invented hosts of a test in memory where that is possible: it makes thousands of them, and each
// waits for the disk at every write to the journal.
func hostsInMemory(t *testing.T) {
	const dir = "/dev/shm"
	if unix.Access(dir, unix.W_OK) == nil {
		t.Setenv("TMPDIR", dir)
	}
}

// pairsOf keeps the pairs of a point of a long change and one of its take-back from growing with the square of its length:
// a point tries only every step-th point of the take-back, fewer the later it is, each from another first one.
// TestTakeBackThatStoppedIsRepeated stops the take-back of a whole change at all of its points.
func pairsOf(at int) (first, step int) { return at, 5 + 5*at }

// takeBackStopped takes the one change of h back that did not finish, first in a process that ends at the point back. It
// reports false when that process ended with its work done.
func takeBackStopped(t *testing.T, h cutHost, back int) bool {
	t.Helper()
	e := newest(t, h.r)
	if e.Action != h.action || e.Result != ResultPending || !e.RevertOpen() {
		t.Fatalf("entry %+v", e)
	}
	if _, err := h.r.Confirm(e.ID, loginAt(e.Time.Add(time.Hour))); !errors.Is(err, ErrUnfinished) {
		t.Fatalf("confirmed: %v", err)
	}
	if _, err := h.r.RevertDue(t.Context(), e.ID); !errors.Is(err, ErrRevertNotDue) {
		t.Fatalf("before the deadline: %v", err)
	}
	clock := e.RevertAt
	h.r.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	stopped := stopAt(h.r, back, func() { takeBackNow(t, h.r, e.ID) })
	if stopped {
		takeBackNow(t, h.r, e.ID)
	}
	if e, err := h.r.Journal.Get(e.ID); err != nil || e.RevertOpen() || e.Result != ResultUndone {
		t.Fatalf("entry %+v %v", e, err)
	}
	return stopped
}

func newest(t *testing.T, r *Runner) Entry {
	t.Helper()
	list, err := r.Journal.List()
	if err != nil || len(list) == 0 {
		t.Fatalf("%v %v", list, err)
	}
	return list[0]
}

func takeBackNow(t *testing.T, r *Runner, id string) Result {
	t.Helper()
	res, err := r.RevertDue(t.Context(), id)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("take-back: %s: %s %v; commands %q", res.Entry.Result, res.Entry.Error, err, res.Entry.Commands)
	}
	return res
}

// TestTakeBackThatStoppedIsRepeated ends the process of the take-back of a change that stands at each of its points.
func TestTakeBackThatStoppedIsRepeated(t *testing.T) {
	hostsInMemory(t)
	for name, build := range cutHosts() {
		t.Run(name, func(t *testing.T) {
			for back, again := 0, true; again; back++ {
				h := build(t)
				before := h.state(t)
				h.apply(t)
				e := newest(t, h.r)
				clock := e.RevertAt
				h.r.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
				if again = stopAt(h.r, back, func() { takeBackNow(t, h.r, e.ID) }); again {
					takeBackNow(t, h.r, e.ID)
				}
				if after := h.state(t); after != before {
					t.Fatalf("stopped at %d:\n%s", back, changedLines(before, after))
				}
			}
		})
	}
}

// What somebody else wrote between the end of the process and the deadline stays, and the rest goes back.
func TestTakeBackLeavesWhatOthersWroteSince(t *testing.T) {
	const mine = "# written by hand\n"
	for name, c := range map[string]struct {
		build func(t *testing.T) cutHost
		file  string // below the root of the host
		add   string
	}{
		"port drop-in":     {func(t *testing.T) cutHost { return portCutHost(t, false, false, false, false) }, SSHPortDropIn, mine},
		"socket drop-in":   {func(t *testing.T) cutHost { return portCutHost(t, true, false, false, false) }, SSHSocketDropIn, mine},
		"hardening":        {hardenCutHost, SSHDropIn, mine},
		"rules of ufw":     {func(t *testing.T) cutHost { return enableCutHost(t, true) }, "/etc/ufw/user.rules", ufwLine("allow", "tcp", "443", "by hand")},
		"defaults of ufw":  {func(t *testing.T) cutHost { return enableCutHost(t, true) }, "/etc/default/ufw", "IPV6=no\n"},
		"zone":             {func(t *testing.T) cutHost { return enableRHELCutHost(t, true, "") }, "/" + zoneFile, "<!-- x --><port port=\"1\"/>"},
		"list":             {closeCutHost, hostfirewall.PortsFile, "\n\n"},
		"VPN state":        {vpnSetupCutHost, vpnhub.StatePath, "{}"},
		"VPN forwarding":   {vpnSetupCutHost, vpnhub.SysctlPath, mine},
		"restored drop-in": {func(t *testing.T) cutHost { return restoreSSHCutHost(t, "") }, SSHRestoredDropIn, mine},
	} {
		t.Run(name, func(t *testing.T) {
			// The last point has every file written.
			at := 0
			for ; ; at++ {
				probe := c.build(t)
				if !stopAt(probe.r, at, func() { probe.apply(t) }) {
					break
				}
			}
			h := c.build(t)
			if !stopAt(h.r, at-1, func() { h.apply(t) }) {
				t.Fatal("not stopped")
			}
			data, err := os.ReadFile(filepath.Join(h.root, c.file))
			if err != nil {
				t.Fatal(err)
			}
			want := string(data) + c.add
			if strings.HasSuffix(c.file, ".xml") {
				want = strings.Replace(string(data), "</zone>", c.add+"</zone>", 1)
			}
			if err := os.WriteFile(filepath.Join(h.root, c.file), []byte(want), 0o600); err != nil {
				t.Fatal(err)
			}
			e := newest(t, h.r)
			h.r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
			takeBackNow(t, h.r, e.ID)
			if got, err := os.ReadFile(filepath.Join(h.root, c.file)); err != nil || string(got) != want {
				t.Errorf("%v, got\n%s\nwant\n%s", err, got, want)
			}
		})
	}
}

// A port that somebody else opened since, which the change did not get to, stays open.
func TestTakeBackLeavesAnOpeningOfOthers(t *testing.T) {
	h := restoreFirewallCutHost(t, fwUFW, "")
	if !stopAt(h.r, 1, func() { h.apply(t) }) {
		t.Fatal("not stopped")
	}
	rules := filepath.Join(h.root, "etc/ufw/user.rules")
	data, err := os.ReadFile(rules)
	if err != nil || !strings.Contains(string(data), "6000:6010") {
		t.Fatalf("the first port is not open: %s %v", data, err)
	}
	other := ufwLine("allow", "tcp", "8080", "by hand")
	if err := os.WriteFile(rules, append(data, other...), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newest(t, h.r)
	h.r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
	takeBackNow(t, h.r, e.ID)
	if data, _ := os.ReadFile(rules); !strings.Contains(string(data), other) || strings.Contains(string(data), "6000:6010") {
		t.Errorf("rules after the take-back:\n%s", data)
	}
}

// TestKeysAreBackAfterAStopWithinTheirStep ends the process while it exchanges or returns the SSH keys.
func TestKeysAreBackAfterAStopWithinTheirStep(t *testing.T) {
	old := restoreLabels
	t.Cleanup(func() { restoreLabels = old })
	steps := func(at int) { restoreLabels = &stoppingLabels{at: at} }
	at := 0
	for more := true; more; at++ {
		for back, again := 0, true; more && again; back++ {
			restoreLabels = old
			h := restoreSSHCutHost(t, "")
			before := h.state(t)
			steps(at)
			if more = stopAt(h.r, 99, func() { h.apply(t) }); !more {
				break
			}
			e := newest(t, h.r)
			clock := e.RevertAt
			h.r.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
			steps(back)
			if again = stopAt(h.r, 99, func() { takeBackNow(t, h.r, e.ID) }); again {
				restoreLabels = old
				takeBackNow(t, h.r, e.ID)
			}
			if after := h.state(t); after != before {
				t.Fatalf("stopped at %d and %d: before\n%s\nafter\n%s", at, back, before, after)
			}
		}
	}
	if at < 6 {
		t.Errorf("only %d points", at)
	}
}

// stoppingLabels ends the process before and after a key file is put in its place.
type stoppingLabels struct {
	noLabels
	at, passed int
}

func (l *stoppingLabels) pass() {
	if l.passed == l.at {
		panic(stopped{})
	}
	l.passed++
}

func (l *stoppingLabels) PlaceLabel(string) (string, error) { l.pass(); return "", nil }

func (l *stoppingLabels) SettleTree(context.Context, string, string) error { l.pass(); return nil }

func TestFileThatStoppedHalfwayIsKnown(t *testing.T) {
	for name, c := range map[string]struct {
		before, writes, now string
		want                bool
	}{
		"untouched":                 {"Port 22\n", "Port 22\nPort 2222\n", "Port 22\n", true},
		"written":                   {"Port 22\n", "Port 22\nPort 2222\n", "Port 22\nPort 2222\n", true},
		"half of a longer content":  {"Port 22\n", "Port 22\nPort 2222\n", "Port 22\nPort 2", true},
		"half over a longer one":    {"AAAABBBB", "CCCC", "CCAABBBB", true},
		"before its end is cut":     {"AAAABBBB", "CCCC", "CCCCBBBB", true},
		"half of the way back":      {"AAAABBBB", "CCCC", "AACC", true},
		"new and still empty":       {"", "CCCC", "", true},
		"a line added by hand":      {"Port 22\n", "Port 22\nPort 2222\n", "Port 22\nPort 2222\n# mine\n", false},
		"a line added to the first": {"Port 22\n", "Port 22\nPort 2222\n", "Port 22\n# mine\n", false},
		"something else":            {"AAAABBBB", "CCCC", "DDDD", false},
	} {
		st := fileState{Content: []byte(c.before), Writes: []byte(c.writes), Existed: c.before != ""}
		if got := st.halfWritten([]byte(c.now)); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
