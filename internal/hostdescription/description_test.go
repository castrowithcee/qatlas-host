package hostdescription

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

func missing(d Description) map[string]string {
	out := map[string]string{}
	for _, u := range d.Unavailable {
		out[u.Name] = u.Reason
	}
	return out
}

// text is the description as the file holds it; no secret of the fixture may be in it.
func (f *fixture) text(d Description) string {
	f.t.Helper()
	p := filepath.Join(f.t.TempDir(), "host.json")
	if err := d.Write(p); err != nil {
		f.t.Fatal(err)
	}
	if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o600 {
		f.t.Fatalf("the file is open to others: %v, %v", info.Mode(), err)
	}
	if left, _ := filepath.Glob(filepath.Dir(p) + "/.*"); len(left) != 0 {
		f.t.Fatalf("writing left %q", left)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, s := range f.secrets {
		if strings.Contains(string(data), s) {
			f.t.Errorf("the secret %q is in the description:\n%s", s, data)
		}
	}
	return string(data)
}

func TestTheDescriptionOfEachDistributionHoldsTheHostAndNoSecret(t *testing.T) {
	for name, tc := range map[string]struct {
		make     func(*testing.T) *fixture
		distro   Distribution
		manager  string
		packages []string
		sources  string
		version  string
		tool     string
		selinux  string
		rules    []firewall.Rule
	}{
		"debian": {func(t *testing.T) *fixture { return aptHost(t, debian) }, Distribution{ID: "debian", Name: "Debian GNU/Linux", Version: "12", Codename: "bookworm"},
			"apt", []string{"curl", "vim"}, aptSources, "0.16.4-2", "ufw", "disabled", ufwRules},
		"ubuntu": {func(t *testing.T) *fixture { return aptHost(t, ubuntu) }, Distribution{ID: "ubuntu", Like: "debian", Name: "Ubuntu", Version: "24.04", Codename: "noble"},
			"apt", []string{"curl", "vim"}, aptSources, "0.16.4-2", "ufw", "disabled", ufwRules},
		"rocky": {dnfHost, Distribution{ID: "rocky", Like: "rhel centos fedora", Name: "Rocky Linux", Version: "9.6"},
			"dnf", []string{"curl", "vim-enhanced"}, `[{"file":"/etc/yum.repos.d/demo.repo","id":"demo","hosts":["https://rpm.example.org"]}]`,
			"0.16.4-1.el9", "firewalld", "enforcing",
			[]firewall.Rule{{Action: "allow", Protocol: "tcp", Ports: []string{"8443"}}, {Action: "allow", Protocol: "tcp", Ports: []string{"22"}},
				{Action: "allow", Protocol: "tcp", Ports: []string{"9100"}, Limited: true}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := tc.make(t)
			d := f.host.Collect(context.Background())
			f.text(d)
			if got := missing(d); !reflect.DeepEqual(got, map[string]string{"software.docker_engines.rootless:alice.version": ReasonDenied}) {
				t.Errorf("unavailable %v", got)
			}
			if *d.System.Distribution != tc.distro || d.System.SELinux != tc.selinux || d.Software.PackageManager != tc.manager {
				t.Errorf("system %+v %+v", d.System, d.System.Distribution)
			}
			if !slices.Equal(d.Software.Packages, tc.packages) {
				t.Errorf("packages %q", d.Software.Packages)
			}
			if got, _ := json.Marshal(d.Software.Sources); string(got) != tc.sources {
				t.Errorf("sources %s", got)
			}
			if r := d.Software.Recipes; len(r) != 1 || r[0].Name != "restic" || r[0].Status != "installed" || r[0].Versions["restic"] != tc.version {
				t.Errorf("recipes %+v", r)
			}
			if fw := d.Network.Firewall; fw.Tool != tc.tool || fw.Rules.IPv4.Default != firewall.ActionBlock || !reflect.DeepEqual(fw.Rules.IPv4.Rules, tc.rules) {
				t.Errorf("firewall %+v %+v", fw, fw.Rules.IPv4)
			}
			checkShared(t, d)
		})
	}
}

const aptSources = `[{"file":"/etc/apt/sources.list","hosts":["https://apt.example.org"]},` +
	`{"file":"/etc/apt/sources.list.d/demo.sources","hosts":["https://mirror.example.net","https://packages.example.net"]}]`

var ufwRules = []firewall.Rule{{Action: "allow", Protocol: "tcp", Ports: []string{"22"}}, {Action: "allow", Protocol: "udp", Ports: []string{"6000-6010"}, Limited: true}}

// checkShared checks what every fixture has in common.
func checkShared(t *testing.T, d Description) {
	t.Helper()
	eq := func(name string, got, want any) {
		t.Helper()
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		if string(a) != string(b) {
			t.Errorf("%s: %s, want %s", name, a, b)
		}
	}
	s := d.System
	eq("system", []string{s.Hostname, s.Kernel, s.Virtualization, s.Timezone}, []string{"demo-host", "6.1.0-13-demo", "kvm", "Europe/Berlin"})
	eq("cpu", d.Hardware.CPU, CPU{Model: "Demo CPU 3000", Cores: 2, Features: []string{"fpu", "aes", "avx2"}})
	eq("memory", []uint64{*d.Hardware.MemoryBytes, *d.Hardware.SwapBytes}, []uint64{2048 << 10, 512 << 10})
	eq("gpu", []any{d.Hardware.GPUs[0].Name, d.Hardware.GPUs[0].MemoryBytes}, []any{"Demo GPU", 7})
	eq("filesystems", d.Hardware.Filesystems[1], Filesystem{Mount: "/", Type: "ext4", TotalBytes: 100, UsedBytes: 60, FreeBytes: 30})
	eq("engines", d.Software.Engines, []Engine{{ID: "system", Version: "27.5.1", Driver: "overlay2", DataRoot: "/var/lib/docker"}, {ID: "rootless:alice", DataRoot: "/data/docker"}})
	eq("units", d.Software.Units, []Unit{{Name: noSecretUnit, Boot: "static", Active: "inactive"}, {Name: "demo-backup.timer", Boot: "enabled", Active: "active"}})
	eq("cron", d.Software.CronFiles, []string{"/etc/cron.d/demo", "/var/spool/cron/crontabs/alice"})
	eq("ssh", d.Access.SSHPorts, []int{22, 2222})
	eq("groups", d.Access.Groups[1], Group{Name: "sudo", GID: 27, Members: []string{"alice"}, System: true})
	if a := d.Access.Accounts[1]; a.Name != "alice" || a.UID != 1000 || a.PrimaryGroup != "alice" || a.System {
		t.Errorf("account %+v", a)
	}
	eq("interfaces", d.Network.Interfaces, []Interface{{Name: "eth0", Addresses: []string{"192.0.2.10/24"}}})
	eq("port", d.Network.Ports[0], Port{Protocol: "tcp", Address: "0.0.0.0", Port: 22, Origin: "host", Account: "root", Reach: "open"})
	eq("qhost", d.Qhost, Qhost{Version: "1.2.3", Areas: map[string]bool{"deploy": true, "control": false}, DeployServices: []string{},
		Stations: []Station{{ID: "station-1", Role: "read"}}, ControlledHosts: []string{"other.example.org", "tower"}})
	// Hours of 50 and 100 percent of two cores.
	eq("load", []any{d.Needs.Host.CPUCores, d.Needs.Host.MemoryBytes}, []any{Values{1.5, 2}, Values{750, 1000}})
	st := d.Needs.Stacks[0]
	eq("stack", []any{st.Engine, st.Stack, st.CPUCores, st.MemoryBytes}, []any{"system", "shop", nil, Values{200, 200}})
	eq("volumes", d.Needs.Volumes, []Size{{Name: "shop_db", Bytes: 10, Files: 1}})
	if i := slices.IndexFunc(d.Needs.Paths, func(s Size) bool { return s.Name == "/var/lib/docker/volumes" }); i < 0 || d.Needs.Paths[i].Bytes != 15 {
		t.Errorf("paths %+v", d.Needs.Paths)
	}
}

func TestTheCopiesOfTheDatabasesStayAsTheyAre(t *testing.T) {
	f := aptHost(t, debian)
	state := func() map[string]string {
		out := map[string]string{}
		for _, dir := range []string{filepath.Dir(f.host.Metrics), f.host.Scratch} {
			_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, _ error) error {
				data, _ := os.ReadFile(p)
				out[p] = string(data)
				return nil
			})
		}
		return out
	}
	before := state()
	if d := f.host.Collect(context.Background()); d.Needs.Host == nil || len(d.Needs.Stacks) == 0 {
		t.Fatalf("the history was not read: %+v", d.Unavailable)
	}
	if after := state(); !reflect.DeepEqual(before, after) {
		t.Errorf("the folder of the copies changed")
	}
}

// The host service writes while the copies are made, so the newest rows are in the log beside a copy only.
func TestTheLogBesideACopyIsRead(t *testing.T) {
	f := aptHost(t, debian)
	live := filepath.Join(t.TempDir(), "live.db")
	st, err := usagehistory.Open(live, usagehistory.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	m := usagehistory.Measurement{Time: now.Add(-time.Minute)}
	m.Memory = &usage.Memory{UsedBytes: 4242}
	if err := st.Write(context.Background(), []usagehistory.Measurement{m}); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal"} {
		data, err := os.ReadFile(live + suffix)
		if err != nil || len(data) == 0 {
			t.Fatalf("live database%s: %d bytes, %v", suffix, len(data), err)
		}
		if err := os.WriteFile(f.host.Metrics+suffix, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if d := f.host.Collect(context.Background()); d.Needs.Host == nil || d.Needs.Host.MemoryBytes.Peak != 4242 {
		t.Fatalf("load %+v, unavailable %+v", d.Needs.Host, d.Unavailable)
	}
}

func TestWhatCannotBeReadIsNamedAndTheRestStays(t *testing.T) {
	f := aptHost(t, debian)
	hang := make(chan struct{})
	t.Cleanup(func() { close(hang) })
	f.host.Limits.Value = 300 * time.Millisecond
	f.host.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "systemctl":
			<-hang // a program that does not end with its context
		case "apt-mark":
			return nil, &fs.PathError{Op: "open", Path: f.secrets[0], Err: fs.ErrPermission}
		case "docker":
			panic(f.secrets[0])
		}
		return f.run(ctx, name, args...)
	}
	f.host.GPUs = func(context.Context) ([]usage.GPU, error) { return nil, errors.New(f.secrets[0]) }
	for _, p := range []string{"etc/group", "proc/cpuinfo"} {
		if err := os.Remove(filepath.Join(f.root, p)); err != nil {
			t.Fatal(err)
		}
	}
	f.host.Metrics = filepath.Join(t.TempDir(), "missing.db")
	f.write("etc/qhost/recipes.json", "{"+f.secrets[0])
	d := f.host.Collect(context.Background())
	f.text(d)
	got := missing(d)
	for name, want := range map[string]string{
		"software.own_units": ReasonTimeout, "network.firewall": ReasonTimeout, "network.open_ports": ReasonTimeout,
		"software.chosen_packages": ReasonDenied, "software.docker_engines.system": ReasonFailed, "software.recipes": ReasonFailed,
		"hardware.gpus": ReasonFailed, "hardware.cpu": ReasonNotFound, "access.accounts": ReasonNotFound, "access.groups": ReasonNotFound,
		"needs.host": ReasonNotFound,
	} {
		if got[name] != want {
			t.Errorf("%s is %q, want %q", name, got[name], want)
		}
	}
	if d.System.Hostname != "demo-host" || *d.Hardware.MemoryBytes != 2048<<10 || len(d.Software.Sources) != 2 || len(d.Needs.Paths) == 0 || len(d.Needs.Stacks) != 1 ||
		!slices.Equal(d.Access.SSHPorts, []int{22, 2222}) {
		t.Errorf("the rest is missing: %+v", d)
	}
}

func TestTheWholeDescriptionEndsInTime(t *testing.T) {
	f := aptHost(t, debian)
	f.host.Limits.Total = 50 * time.Millisecond
	hang := make(chan struct{})
	t.Cleanup(func() { close(hang) })
	f.host.Run = func(context.Context, string, ...string) ([]byte, error) { <-hang; return nil, nil }
	d := f.host.Collect(context.Background())
	if f.text(d); d.Qhost.Version == "" || len(d.Unavailable) == 0 || missing(d)["needs.paths"] != ReasonTimeout {
		t.Errorf("unavailable %+v", d.Unavailable)
	}
}

func TestTheSSHPortsComeFromTheSocketWhereTheServerDoesNotAnswer(t *testing.T) {
	f := aptHost(t, ubuntu)
	delete(f.out, "sshd -T")
	f.out["systemctl show ssh.socket --property=Listen"] = "Listen=0.0.0.0:2200 (Stream)\nListen=[::]:2200 (Stream)\n"
	if got, err := f.host.sshPorts(context.Background()); err != nil || !slices.Equal(got, []int{2200}) {
		t.Errorf("ports %v, %v", got, err)
	}
	f.out["systemctl show ssh.socket --property=Listen"] = "\n"
	if got, err := f.host.sshPorts(context.Background()); err == nil {
		t.Errorf("ports %v without a socket", got)
	}
}

func TestSizesLeaveOutWhatTheBackupLeavesOutAndCountNothingTwice(t *testing.T) {
	f := aptHost(t, debian)
	f.write("opt/app/a", "12345")
	if err := os.Link(filepath.Join(f.root, "opt/app/a"), filepath.Join(f.root, "opt/app/b")); err != nil {
		t.Fatal(err)
	}
	f.write("opt/scratch/x", "123")
	f.write("usr/local/bin/qhost", "program")
	f.write("usr/local/bin/tool", "1234")
	f.host.Settings.Include, f.host.Settings.Exclude = []string{"/opt/app", "/data*"}, []string{"/opt/scratch"}
	f.write("data1/x", "1")
	d := f.host.Collect(context.Background())
	sizes := map[string]int64{}
	for _, s := range d.Needs.Paths {
		sizes[s.Name] = s.Bytes
	}
	if _, nested := sizes["/opt/app"]; nested || sizes["/opt"] != 5 || sizes["/usr/local"] != 4 || sizes["/data1"] != 1 {
		t.Errorf("sizes %v", sizes)
	}
}

func TestTheOriginIDTellsHostsApartWithoutTheMachineID(t *testing.T) {
	a, b := OriginID("0123"), OriginID("0124")
	if a == b || a != OriginID("0123\n") || strings.Contains(a, "0123") || len(a) != 32 {
		t.Errorf("ids %q %q", a, b)
	}
}
