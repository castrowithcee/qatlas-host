package uninstall

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/traefikfilter"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

var testPages = []string{"qhost.1", "qhost-stack.1", "qhost-stack-list.1"}

func TestTargetsAreTheFixedPaths(t *testing.T) {
	want := []string{
		"/usr/local/lib/systemd/system/qhost.service",
		"/usr/local/lib/systemd/system/qhost-deploy.service",
		"/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf",
		"/etc/systemd/system/qhost-deploy.service.d",
		"/etc/systemd/system/qhost.service.d/20-vault-machine-key.conf",
		"/etc/systemd/system/qhost.service.d",
		"/etc/apt/apt.conf.d/52qhost-unattended-upgrades",
		"/etc/systemd/system/apt-daily-upgrade.timer.d/50-qhost.conf",
		"/etc/systemd/system/apt-daily-upgrade.service.d/50-qhost.conf",
		"/etc/dnf/qhost-automatic.conf",
		"/etc/systemd/system/dnf-automatic.timer.d/50-qhost.conf",
		"/etc/systemd/system/dnf-automatic.service.d/50-qhost.conf",
		"/etc/systemd/system/apt-daily-upgrade.timer.d",
		"/etc/systemd/system/apt-daily-upgrade.service.d",
		"/etc/systemd/system/dnf-automatic.timer.d",
		"/etc/systemd/system/dnf-automatic.service.d",
		"/etc/systemd/system/qhost-backup.timer",
		"/etc/systemd/system/qhost-backup.service",
		"/etc/systemd/system/qhost-backup-check.timer",
		"/etc/systemd/system/qhost-backup-check.service", programcheck.TimerPath, programcheck.ServicePath, filecheck.TimerPath, filecheck.ServicePath,
		"/etc/tmpfiles.d/qhost-deploy.conf",
		"/run/qhost-deploy",
		"/usr/local/lib/systemd/system/qhost-hook.service",
		"/usr/local/lib/systemd/system/qhost-heavy-turn@.service",
		"/etc/tmpfiles.d/qhost-hook.conf",
		"/run/qhost-hook", deploysetup.StationRunners()[0].SocketPath, deploysetup.StationRunners()[0].TemplatePath,
		deploysetup.StationRunners()[1].SocketPath, deploysetup.StationRunners()[1].TemplatePath, deploysetup.BreakInReaction().SocketPath, deploysetup.BreakInReaction().TemplatePath,
		"/etc/qhost/station-permissions.json", "/etc/qhost/break-in-reaction.json",
		"/usr/local/lib/systemd/system/qhost-helper.socket",
		"/usr/local/lib/systemd/system/qhost-helper@.service",
		"/etc/tmpfiles.d/qhost-events.conf",
		"/var/spool/qhost-events/system",
		"/etc/tmpfiles.d/qhost-stations.conf",
		"/run/qhost-stations", "/etc/tmpfiles.d/qhost-traefik.conf", "/run/qhost-traefik",
		"/usr/local/bin/qhost-control-shell",
		"/etc/tmpfiles.d/qhost-control.conf",
		"/run/qhost-control",
		"/var/lib/qhost-control",
		"/etc/tmpfiles.d/qhost-control-propose.conf",
		"/run/qhost-control-propose",
		"/var/lib/qhost-control-propose",
		"/usr/local/share/man/man1/qhost.1",
		"/usr/local/share/man/man1/qhost-stack.1",
		"/usr/local/share/man/man1/qhost-stack-list.1",
		"/etc/systemd/system/qhost-firewall-containers.service",
		"/etc/qhost/firewall-containers.nft",
		"/usr/bin/qhost",
		"/usr/local/bin/qhost",
	}
	if got := Targets(false, testPages); !slices.Equal(got, want) {
		t.Errorf("targets = %q, want %q", got, want)
	}
	purge := append(slices.Clone(want), "/var/lib/qhost", "/var/lib/qhost-deploy", "/etc/qhost-deploy", "/var/lib/qhost-host", "/etc/qhost-hook", "/var/spool/qhost-events", "/etc/qhost/areas.json", "/var/lib/qhost-restore-pending",
		"/var/cache/qhost-backup", "/var/lib/qhost-backup", "/var/cache/qhost-backup-check", "/var/lib/qhost-backup-check", programcheck.StateDir, filecheck.StateDir)
	if got := Targets(true, testPages); !slices.Equal(got, purge) {
		t.Errorf("purge targets = %q, want %q", got, purge)
	}
}

func TestPagesThatAreNotManpagesOfTheProgramAreIgnored(t *testing.T) {
	got := Targets(false, []string{"../../etc/passwd", "qhost.1", "qhost-/x.1", "other.1", "qhost-a.1/..", "qhost.1"})
	if !slices.Contains(got, "/usr/local/share/man/man1/qhost.1") || len(got) != 58 {
		t.Fatalf("targets = %q", got)
	}
}

// The constants of the removal must name what the installer, the setup and the services use.
func TestConstantsMatchTheInstalledLayout(t *testing.T) {
	host := sysservice.ServicePaths("qhost", "")
	deploy := sysservice.ServicePaths("qhost", "qhost-deploy")
	for name, pair := range map[string][2]string{
		"binary":        {binaryPath, host.Program},
		"host unit":     {hostUnitPath, host.Unit},
		"deploy unit":   {deployUnitPath, deploy.Unit},
		"deploy unit2":  {deployUnitPath, deploysetup.UnitPath()},
		"host state":    {hostStateDir, host.State},
		"deploy state":  {deployStateDir, deploy.State},
		"host state 2":  {hostStateDir, hostservice.DefaultStateDir},
		"deploy st. 2":  {deployStateDir, service.DefaultStateDir},
		"deploy conf.":  {deployConfigDir, deploy.Config},
		"host window":   {deployConfigDir, filepath.Dir(window.HostFilePath)},
		"channel":       {channelDir, control.DeployEndpoint().Dir},
		"journal":       {journalDir, filepath.Dir(hostchange.DefaultJournalDir)},
		"vault drop-in": {vaultDropIn, hostvault.DropInPath},
		"host name":     {hostService, "qhost"},
		"deploy name":   {deployService, deploysetup.Service},
		"station name":  {control.StationUser, "qhost-control"},
		"station prog.": {control.StationProgram, host.Program},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s: %q, installed layout %q", name, pair[0], pair[1])
		}
	}
}

type fakeHost struct {
	root string
	ran  []string
	mu   sync.Mutex
}

func (f *fakeHost) host() Host {
	return Host{Root: f.root, JournalOwner: os.Getuid(), Run: func(_ context.Context, name string, args ...string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.ran = append(f.ran, name+" "+strings.Join(args, " "))
		switch name {
		case "userdel":
			f.dropAccount("etc/passwd", args[0])
		case "groupdel":
			f.dropAccount("etc/group", args[0])
		}
		return nil
	}}
}

// dropAccount deletes the line of an account from the user or group file, like userdel and groupdel.
func (f *fakeHost) dropAccount(file, name string) {
	full := filepath.Join(f.root, file)
	data, err := os.ReadFile(full)
	if err != nil {
		return
	}
	var keep []string
	for _, l := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(l, name+":") {
			keep = append(keep, l)
		}
	}
	_ = os.WriteFile(full, []byte(strings.Join(keep, "\n")), 0o644)
}

// dropStations deletes the accounts of the control stations.
func (f *fakeHost) dropStations() {
	for _, a := range control.StationAccounts() {
		f.dropAccount("etc/passwd", a.User)
		f.dropAccount("etc/group", a.User)
	}
}

// stationPaths are the paths of both accounts of the control stations.
func stationPaths() []string {
	out := []string{control.StationShell}
	for _, a := range control.StationAccounts() {
		out = append(out, a.Home(), a.KeysFile(), a.TmpfilesConf(), a.Endpoint().Dir)
	}
	return out
}

// newHost builds an installed host below a temporary root, with a stack folder and bystander files that must
// survive every removal. It returns the host, the stack folder as a host path and the bystander host paths.
func newHost(t *testing.T) (*fakeHost, string, []string) {
	t.Helper()
	f := &fakeHost{root: t.TempDir()}
	write := func(p, content string) {
		full := filepath.Join(f.root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range Targets(true, testPages) {
		if isDirectoryTarget(p) {
			continue
		}
		write(p, "invented")
	}
	write("/etc/os-release", "ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n")
	linkProgram(t, f.root, sudolink.Target)
	write("/run/qhost-deploy/control.sock", "invented")
	write("/run/qhost-control/control.sock", "invented")
	write("/run/qhost-control-propose/control.sock", "invented")
	writeStation(t, f.root, write)
	write("/run/qhost-hook/system/marker", "invented")
	write("/var/spool/qhost-events/system/1.json", "invented")
	write(deploysetup.StationsDir+"/read/system/control.sock", "invented")
	write("/etc/qhost-hook/config.json", "{}")
	write("/etc/qhost-deploy/window.json", "{}")
	write("/var/lib/qhost/state.json", "invented")
	write("/var/lib/qhost/notify-channels.json", "invented")
	write("/var/lib/qhost/credentials/notify.ops", "invented")
	write("/var/lib/qhost/credentials/notify.ops.key", "invented")
	write("/var/lib/qhost-deploy/secrets", "invented")
	write("/var/lib/qhost-host/journal/1.json", "invented")
	write("/var/lib/qhost-restore-pending", "")
	closeJournal(t, f.root)
	write("/var/lib/qhost-host/vault/machine-key", "invented")
	write("/var/lib/qhost/vault/document", "invented")
	write("/etc/passwd", "root:x:0:0::/root:/bin/sh\nqhost:x:997:997::/var/lib/qhost:/usr/sbin/nologin\nqhost-deploy:x:996:996::/x:/usr/sbin/nologin\nqhost-hook:x:995:995::/nonexistent:/usr/sbin/nologin\nqhost-control:x:994:994::/var/lib/qhost-control:/usr/local/bin/qhost-control-shell\nqhost-control-propose:x:993:993::/var/lib/qhost-control-propose:/usr/local/bin/qhost-control-shell\n")
	write("/proc/stat", "invented")
	write("/etc/group", "root:x:0:\nqhost:x:997:alice\nqhost-deploy:x:996:\nqhost-hook:x:995:\nqhost-control:x:994:\nqhost-control-propose:x:993:\ndocker:x:998:qhost-deploy\n")
	stack := "/srv/stacks"
	bystanders := []string{stack + "/app/compose.yaml", stack + "/app/data/db", "/etc/qhost/keep", "/usr/local/bin/other",
		"/usr/local/share/man/man1/other.1", "/etc/systemd/system/other.service"}
	for _, p := range bystanders {
		write(p, "invented")
	}
	return f, stack, bystanders
}

// linkProgram replaces what lies at the path of the link for sudo with a link to target.
func linkProgram(t *testing.T, root, target string) {
	t.Helper()
	p := filepath.Join(root, sudolink.Path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p)
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

// A link of someone else stays, and so does any link on Debian, where qhost makes none.
func TestUninstallLeavesALinkForSudoThatIsNotItsOwn(t *testing.T) {
	for name, c := range map[string]struct{ release, target string }{
		"foreign link": {"ID=rocky\nID_LIKE=\"rhel centos fedora\"\n", "/opt/other/qhost"}, "Debian": {"ID=debian\n", sudolink.Target},
	} {
		t.Run(name, func(t *testing.T) {
			f, _, _ := newHost(t)
			if err := os.WriteFile(filepath.Join(f.root, "etc/os-release"), []byte(c.release), 0o644); err != nil {
				t.Fatal(err)
			}
			linkProgram(t, f.root, c.target)
			apply(t, f, false)
			if !exists(f.root, sudolink.Path) || exists(f.root, binaryPath) {
				t.Errorf("link kept %v, program kept %v", exists(f.root, sudolink.Path), exists(f.root, binaryPath))
			}
		})
	}
}

// isDirectoryTarget reports whether the target is a directory or a socket path that newHost fills by hand.
func isDirectoryTarget(p string) bool {
	return filepath.Ext(p) == ".d" || strings.HasPrefix(p, "/var/lib") || strings.HasPrefix(p, "/var/cache") || p == channelDir || strings.HasPrefix(p, "/run/qhost-control") || p == control.StationShell || p == sudolink.Path || p == deploysetup.HookRunDir || p == deploysetup.StationsDir || p == traefikfilter.Dir || p == deploysetup.HookConfigDir || p == deployConfigDir || strings.HasPrefix(p, deploysetup.EventsDir) && filepath.Ext(p) == ""
}

func tree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out = append(out, "/"+filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator))))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func exists(root, p string) bool {
	_, err := os.Lstat(filepath.Join(root, p))
	return err == nil
}

func apply(t *testing.T, f *fakeHost, purge bool, keep ...string) Plan {
	t.Helper()
	plan, err := f.host().Plan(purge, testPages, keep)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	return plan
}

// Everything that vanishes must be one of the fixed targets or lie below a fixed directory target.
func assertOnlyTargetsVanished(t *testing.T, before, after []string, purge bool) {
	t.Helper()
	targets := Targets(purge, testPages)
	dirs := []string{channelDir, deploysetup.HookRunDir, deploysetup.SystemEventsDir(), deploysetup.StationsDir, traefikfilter.Dir}
	for _, a := range control.StationAccounts() {
		dirs = append(dirs, stationDirs(a)...)
	}
	if purge {
		dirs = append(dirs, hostStateDir, deployStateDir, deployConfigDir, journalDir, deploysetup.HookConfigDir, deploysetup.EventsDir)
		dirs = append(dirs, backupDirs()...)
	}
	kept := map[string]bool{}
	for _, p := range after {
		kept[p] = true
	}
	for _, p := range before {
		if kept[p] {
			continue
		}
		ok := slices.Contains(targets, p)
		for _, d := range dirs {
			ok = ok || strings.HasPrefix(p, d+"/")
		}
		// Directories that held only targets are not deleted by name; they must be a parent of a target.
		if !ok {
			t.Errorf("%s vanished but is not a fixed target", p)
		}
	}
}

func assertDropInDirsGone(t *testing.T, f *fakeHost) {
	t.Helper()
	for _, d := range []string{dropInDir, vaultDropInDir} {
		if exists(f.root, d) {
			t.Errorf("the empty drop-in directory %s stays", d)
		}
	}
}

func TestUninstallRemovesServicesAndKeepsStateAndStacks(t *testing.T) {
	f, _, bystanders := newHost(t)
	before := tree(t, f.root)
	plan := apply(t, f, false)
	after := tree(t, f.root)
	assertOnlyTargetsVanished(t, before, after, false)

	for _, p := range Targets(false, testPages) {
		if filepath.Ext(p) != ".d" && exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	assertDropInDirsGone(t, f)
	for _, p := range append(bystanders, "/var/lib/qhost/state.json", "/var/lib/qhost/notify-channels.json", "/var/lib/qhost/credentials/notify.ops", "/var/lib/qhost-deploy/secrets",
		"/var/lib/qhost-host/journal/1.json", "/var/lib/qhost-host/vault/machine-key", "/var/lib/qhost/vault/document", "/etc/qhost/areas.json", "/etc/passwd", "/etc/group") {
		if !exists(f.root, p) {
			t.Errorf("%s was removed", p)
		}
	}
	want := []string{"systemctl stop qhost-heavy-turn@*.service", "systemctl disable --now qhost-station-runner.socket", "systemctl disable --now qhost-station-runner-net.socket", "systemctl disable --now qhost-break-in-reaction.socket", "systemctl disable --now qhost-helper.socket", "systemctl disable --now qhost-hook", "systemctl disable --now qhost-deploy", "systemctl disable --now qhost", "systemctl disable --now -- qhost-backup.timer", "systemctl stop -- qhost-backup.service", "systemctl disable --now -- qhost-backup-check.timer", "systemctl stop -- qhost-backup-check.service",
		"systemctl disable --now -- qhost-program-check.timer", "systemctl stop -- qhost-program-check.service",
		"systemctl disable --now -- qhost-file-check.timer", "systemctl stop -- qhost-file-check.service",
		"systemctl disable --now qhost-firewall-containers.service", "nft list table inet qhost", "nft delete table inet qhost",
		"systemctl daemon-reload", "systemctl try-restart -- apt-daily-upgrade.timer", "systemctl try-restart -- dnf-automatic.timer",
		"loginctl terminate-user qhost-control", "userdel qhost-control", "loginctl terminate-user qhost-control-propose", "userdel qhost-control-propose", "userdel qhost-deploy", "groupdel qhost-control", "groupdel qhost-control-propose", "groupdel qhost-deploy"}
	if !slices.Equal(f.ran, want) {
		t.Errorf("commands = %q, want %q", f.ran, want)
	}
	for _, p := range []string{"/etc/qhost-hook/config.json", "/etc/passwd"} {
		if !exists(f.root, p) {
			t.Errorf("%s was removed without --purge", p)
		}
	}
	if !strings.Contains(plan.Sentence(), "qhost-hook is stopped and disabled") || !strings.Contains(plan.Sentence(), "/run/qhost-hook") ||
		!strings.Contains(plan.Sentence(), "configuration, the user and the group qhost-hook stay") {
		t.Errorf("the sentence does not name the receiver: %q", plan.Sentence())
	}
	assertOnlyDeployAccountRemoved(t, plan)
	assertDeployAccountNamed(t, plan)
	again, err := f.host().Plan(false, testPages, nil)
	if err != nil || !again.Empty() {
		t.Fatalf("repeated plan: %v, %q", err, again.Commands())
	}
}

func TestPurgeRemovesStateJournalUsersAndGroup(t *testing.T) {
	f, _, bystanders := newHost(t)
	before := tree(t, f.root)
	apply(t, f, true)
	assertOnlyTargetsVanished(t, before, tree(t, f.root), true)
	// The channels of the host, their settings and credentials, lie in the state directory, which goes whole.
	for _, p := range []string{"/var/lib/qhost", "/var/lib/qhost/notify-channels.json", "/var/lib/qhost/credentials/notify.ops",
		"/var/lib/qhost/credentials/notify.ops.key", "/var/lib/qhost/vault/document", "/var/lib/qhost-deploy", "/var/lib/qhost-host", "/var/lib/qhost-host/vault/machine-key", "/etc/qhost-hook", "/run/qhost-hook", "/etc/qhost-deploy", "/var/spool/qhost-events", "/etc/qhost/areas.json", "/var/lib/qhost-restore-pending"} {
		if exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	for _, p := range bystanders {
		if !exists(f.root, p) {
			t.Errorf("%s was removed", p)
		}
	}
	want := []string{"systemctl stop qhost-heavy-turn@*.service", "systemctl disable --now qhost-station-runner.socket", "systemctl disable --now qhost-station-runner-net.socket", "systemctl disable --now qhost-break-in-reaction.socket", "systemctl disable --now qhost-helper.socket", "systemctl disable --now qhost-hook", "systemctl disable --now qhost-deploy", "systemctl disable --now qhost", "systemctl disable --now -- qhost-backup.timer", "systemctl stop -- qhost-backup.service", "systemctl disable --now -- qhost-backup-check.timer", "systemctl stop -- qhost-backup-check.service",
		"systemctl disable --now -- qhost-program-check.timer", "systemctl stop -- qhost-program-check.service",
		"systemctl disable --now -- qhost-file-check.timer", "systemctl stop -- qhost-file-check.service",
		"systemctl disable --now qhost-firewall-containers.service", "nft list table inet qhost", "nft delete table inet qhost",
		"systemctl daemon-reload", "systemctl try-restart -- apt-daily-upgrade.timer", "systemctl try-restart -- dnf-automatic.timer",
		"loginctl terminate-user qhost-control", "userdel qhost-control", "loginctl terminate-user qhost-control-propose", "userdel qhost-control-propose", "userdel qhost-hook", "userdel qhost-deploy", "userdel qhost",
		"groupdel qhost-control", "groupdel qhost-control-propose", "groupdel qhost-hook", "groupdel qhost-deploy", "groupdel qhost"}
	if !slices.Equal(f.ran, want) {
		t.Errorf("commands = %q, want %q", f.ran, want)
	}
}

func TestPurgeSkipsGroupThatUserdelRemoved(t *testing.T) {
	f, _, _ := newHost(t)
	plan, err := Host{Root: f.root, Run: func(_ context.Context, name string, args ...string) error {
		f.ran = append(f.ran, name+" "+strings.Join(args, " "))
		if name == "userdel" {
			return os.WriteFile(filepath.Join(f.root, "etc/group"), []byte("root:x:0:\n"), 0o644)
		}
		return nil
	}}.Plan(true, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.ran {
		if strings.HasPrefix(c, "groupdel") {
			t.Errorf("ran %q although the group was gone", c)
		}
	}
}

func TestUninstallWithoutDeployServiceTouchesOnlyTheHostService(t *testing.T) {
	f, _, _ := newHost(t)
	for _, p := range []string{deployUnitPath, tmpfilesPath, dropInFile, deploysetup.HookUnitPath(), deploysetup.HookTmpfilesConf} {
		if err := os.Remove(filepath.Join(f.root, p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{deploysetup.HookRunDir, deploysetup.HookConfigDir} {
		if err := os.RemoveAll(filepath.Join(f.root, p)); err != nil {
			t.Fatal(err)
		}
	}
	f.dropAccount("etc/passwd", "qhost-deploy")
	f.dropAccount("etc/group", "qhost-deploy")
	plan := apply(t, f, false)
	if strings.Contains(plan.Sentence(), "qhost-hook") {
		t.Errorf("the sentence names a receiver that is not there: %q", plan.Sentence())
	}
	if strings.Contains(plan.Sentence(), "qhost-deploy of an earlier setup") {
		t.Errorf("the sentence names an account that is not there: %q", plan.Sentence())
	}
	want := []string{"systemctl stop qhost-heavy-turn@*.service", "systemctl disable --now qhost-station-runner.socket", "systemctl disable --now qhost-station-runner-net.socket", "systemctl disable --now qhost-break-in-reaction.socket", "systemctl disable --now qhost-helper.socket", "systemctl disable --now qhost", "systemctl disable --now -- qhost-backup.timer", "systemctl stop -- qhost-backup.service", "systemctl disable --now -- qhost-backup-check.timer", "systemctl stop -- qhost-backup-check.service",
		"systemctl disable --now -- qhost-program-check.timer", "systemctl stop -- qhost-program-check.service",
		"systemctl disable --now -- qhost-file-check.timer", "systemctl stop -- qhost-file-check.service",
		"systemctl disable --now qhost-firewall-containers.service", "nft list table inet qhost", "nft delete table inet qhost",
		"systemctl daemon-reload", "systemctl try-restart -- apt-daily-upgrade.timer", "systemctl try-restart -- dnf-automatic.timer", "loginctl terminate-user qhost-control", "userdel qhost-control", "loginctl terminate-user qhost-control-propose", "userdel qhost-control-propose", "groupdel qhost-control", "groupdel qhost-control-propose"}
	if !slices.Equal(f.ran, want) {
		t.Errorf("commands = %q, want %q", f.ran, want)
	}
}

func TestPlanRefusesDeletionThatReachesAStackFolder(t *testing.T) {
	for _, keep := range []string{"/var/lib/qhost-deploy", "/var/lib/qhost-deploy/stacks", "/var/lib", "/run/qhost-deploy/x", "/var/lib/qhost-host/journal"} {
		f, _, _ := newHost(t)
		before := tree(t, f.root)
		if _, err := f.host().Plan(true, testPages, []string{keep}); err == nil || !strings.Contains(err.Error(), "stack folder") {
			t.Errorf("keep %s: error %v", keep, err)
		}
		if got := tree(t, f.root); !slices.Equal(got, before) || len(f.ran) != 0 {
			t.Errorf("keep %s changed the host", keep)
		}
	}
	f, _, _ := newHost(t)
	if _, err := f.host().Plan(false, testPages, []string{"/var/lib/qhost-deploy"}); err != nil {
		t.Errorf("without purge the state is not touched: %v", err)
	}
}

func TestPlanRefusesSymbolicLinksAndChangesNothing(t *testing.T) {
	for _, link := range []string{binaryPath, hostUnitPath, "/var/lib/qhost", "/usr/local/share/man/man1/qhost.1", channelDir} {
		f, _, _ := newHost(t)
		outside := filepath.Join(t.TempDir(), "outside")
		if err := os.MkdirAll(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "file"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		full := filepath.Join(f.root, link)
		if err := os.RemoveAll(full); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, full); err != nil {
			t.Fatal(err)
		}
		_, err := f.host().Plan(true, testPages, nil)
		if err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Errorf("%s: error %v", link, err)
		}
		if !exists(outside, "file") {
			t.Errorf("%s: the target of the link was touched", link)
		}
	}
}

func TestPlanRefusesSymbolicLinkParent(t *testing.T) {
	f, _, _ := newHost(t)
	outside := t.TempDir()
	dir := filepath.Join(f.root, "usr/local/lib/systemd/system")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := f.host().Plan(false, testPages, nil); err == nil {
		t.Fatal("a unit directory that is a symbolic link was accepted")
	}
}

func TestFailedDisableRemovesNothing(t *testing.T) {
	f, _, _ := newHost(t)
	before := tree(t, f.root)
	plan, err := Host{Root: f.root, Run: func(context.Context, string, ...string) error { return os.ErrPermission }}.Plan(true, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(context.Background()); err == nil {
		t.Fatal("a failing systemctl was ignored")
	}
	if got := tree(t, f.root); !slices.Equal(got, before) {
		t.Error("files were removed after the services could not be stopped")
	}
}

func TestTargetsIncludeTheInstancesPaths(t *testing.T) {
	inst, err := deploysetup.NewInstance("alice")
	if err != nil {
		t.Fatal(err)
	}
	got := Targets(true, nil, inst)
	for _, want := range []string{inst.DropInDir(), inst.TmpfilesConf(), inst.ChannelDir(), deploysetup.TemplatePath(), inst.StateDir(), inst.ConfigDir()} {
		if !slices.Contains(got, want) {
			t.Errorf("targets lack %s: %q", want, got)
		}
	}
	if slices.Contains(Targets(false, nil, inst), inst.StateDir()) {
		t.Error("the state is a target without purge")
	}
}

func TestPurgeNamesTheReceiverConfigurationUserAndGroup(t *testing.T) {
	f, _, _ := newHost(t)
	plan, err := f.host().Plan(true, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	commands := strings.Join(plan.Commands(), "\n")
	for _, want := range []string{"systemctl disable --now qhost-hook", "rm " + deploysetup.HookUnitPath(), "rm " + deploysetup.HookTmpfilesConf,
		"rm -r /run/qhost-hook", "rm -r /etc/qhost-hook", "userdel qhost-hook", "groupdel qhost-hook"} {
		if !strings.Contains(commands, want) {
			t.Errorf("the plan lacks %q: %s", want, commands)
		}
	}
	if !strings.Contains(plan.Sentence(), "/etc/qhost-hook with the hooks, the system user and the group qhost-hook are deleted too") {
		t.Errorf("sentence = %q", plan.Sentence())
	}
}

func TestPurgeSkipsAReceiverUserAndGroupThatDoNotExist(t *testing.T) {
	f, _, _ := newHost(t)
	write := func(p, content string) {
		if err := os.WriteFile(filepath.Join(f.root, p), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("etc/passwd", "root:x:0:0::/root:/bin/sh\nqhost:x:997:997::/x:/bin/sh\nqhost-deploy:x:996:996::/x:/bin/sh\n")
	write("etc/group", "root:x:0:\nqhost:x:997:\nqhost-deploy:x:996:\n")
	apply(t, f, true)
	for _, c := range f.ran {
		if strings.Contains(c, "del qhost-hook") {
			t.Errorf("ran %q although the account does not exist", c)
		}
	}
}

func TestRemovalWithoutPurgeKeepsTheConfigurationOfTheDeployServices(t *testing.T) {
	f, _, _ := newHost(t)
	apply(t, f, false)
	if !exists(f.root, "/etc/qhost-deploy/window.json") {
		t.Error("the host window file was removed without --purge")
	}
}

func TestUninstallWithoutAnAccountOfTheDeployServiceRemovesNone(t *testing.T) {
	f, _, _ := newHost(t)
	f.dropAccount("etc/passwd", "qhost-deploy")
	f.dropAccount("etc/group", "qhost-deploy")
	f.dropStations()
	plan, err := f.host().Plan(false, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Commands() {
		if strings.HasPrefix(c, "userdel") || strings.HasPrefix(c, "groupdel") {
			t.Errorf("plan runs %q although no account exists", c)
		}
	}
}

// Without --purge the users and groups of the receiver and the host service stay.
// assertDeployAccountNamed checks that the sentence of a plan without purge names the removal of qhost-deploy
// without contradicting what stays.
func assertDeployAccountNamed(t *testing.T, plan Plan) {
	t.Helper()
	if s := plan.Sentence(); !strings.Contains(s, "The system user and group qhost-deploy of an earlier setup are deleted too") ||
		!strings.Contains(s, "the user qhost and the group qhost stay") {
		t.Errorf("the sentence does not name the removal of qhost-deploy: %q", s)
	}
}

func assertOnlyDeployAccountRemoved(t *testing.T, plan Plan) {
	t.Helper()
	for _, c := range plan.Commands() {
		if (strings.HasPrefix(c, "userdel ") || strings.HasPrefix(c, "groupdel ")) && !strings.Contains(c, "qhost-deploy") && !strings.Contains(c, "qhost-control") {
			t.Errorf("plan without purge runs %q", c)
		}
	}
	if strings.Contains(plan.Sentence(), "cannot be restored") {
		t.Errorf("plan without purge: %q", plan.Sentence())
	}
}

// The drop folder of the system instance goes with it, the root folder stays unless the removal purges, and the
// rule that would make them again goes in both cases.
func TestRemovalDeletesTheSystemDropFolderAndKeepsTheRootWithoutPurge(t *testing.T) {
	f, _, _ := newHost(t)
	apply(t, f, false)
	for _, p := range []string{"/var/spool/qhost-events/system", "/etc/tmpfiles.d/qhost-events.conf"} {
		if exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	if !exists(f.root, "/var/spool/qhost-events") {
		t.Error("the root folder was removed without --purge")
	}
}

func TestPurgeDeletesTheRootDropFolderWithWhatIsLeftInIt(t *testing.T) {
	f, _, _ := newHost(t)
	if err := os.MkdirAll(filepath.Join(f.root, "var/spool/qhost-events/gone-user"), 0o755); err != nil {
		t.Fatal(err)
	}
	apply(t, f, true)
	if exists(f.root, "/var/spool/qhost-events") {
		t.Error("the root folder stays after --purge")
	}
}

func TestRemovalDeletesTheDropFolderOfAnInstance(t *testing.T) {
	f, _, _ := newHost(t)
	inst, err := deploysetup.NewInstance("alice")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{inst.TmpfilesConf(), inst.EventsDir() + "/1.json"} {
		full := filepath.Join(f.root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("invented"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	apply(t, f, false)
	if exists(f.root, inst.EventsDir()) {
		t.Error("the drop folder of the instance stays")
	}
	if !slices.Contains(Targets(false, nil, inst), inst.EventsDir()) {
		t.Error("the drop folder of the instance is not a target")
	}
}

func TestPlanRefusesADropFolderThatIsAStackFolder(t *testing.T) {
	f, _, _ := newHost(t)
	if _, err := f.host().Plan(false, testPages, []string{"/var/spool/qhost-events/system"}); err == nil {
		t.Fatal("the plan deletes a bound folder")
	}
}

func TestUninstallRemovesTheControlStationAccountAndItsFilesAlways(t *testing.T) {
	f, _, _ := newHost(t)
	plan := apply(t, f, false)
	for _, p := range stationPaths() {
		if _, err := os.Lstat(filepath.Join(f.root, p)); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
	if strings.Contains(f.passwd(t), "qhost-control") {
		t.Errorf("passwd = %q", f.passwd(t))
	}
	if s := plan.Sentence(); !strings.Contains(s, "qhost-control and qhost-control-propose of the control stations are deleted") || !strings.Contains(s, "lose their access") {
		t.Errorf("the sentence does not name the control stations: %q", s)
	}
	// The rule goes before the directory, so that nothing makes it again at boot.
	cmds := plan.Commands()
	if rule := slices.Index(cmds, "rm "+deploysetup.StationsTmpfilesConf); rule < 0 || rule > slices.Index(cmds, "rm -r "+deploysetup.StationsDir) {
		t.Errorf("commands = %q", cmds)
	}
	for _, a := range control.StationAccounts() {
		if slices.Index(cmds, "rm "+a.TmpfilesConf()) > slices.Index(cmds, "rm -r "+a.Endpoint().Dir) {
			t.Errorf("commands = %q", cmds)
		}
	}
}

func TestUninstallWithoutControlStationsNamesNone(t *testing.T) {
	f, _, _ := newHost(t)
	for _, p := range stationPaths() {
		_ = os.RemoveAll(filepath.Join(f.root, p))
	}
	f.dropStations()
	plan := apply(t, f, false)
	if plan.Stations || strings.Contains(plan.Sentence(), "control stations") {
		t.Errorf("the sentence names control stations that are not there: %q", plan.Sentence())
	}
}

func TestUninstallLeavesAShellEntryThatIsNoLinkAndSaysSo(t *testing.T) {
	f, _, _ := newHost(t)
	p := filepath.Join(f.root, control.StationShell)
	_ = os.Remove(p)
	if err := os.WriteFile(p, []byte("not ours"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := f.host().Plan(false, testPages, nil); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("err = %v", err)
	}
}

func (f *fakeHost) passwd(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, "etc/passwd"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// writeStation puts the files of the control stations that are no target written as files: their keys and the link
// of their login shell.
func writeStation(t *testing.T, root string, write func(p, content string)) {
	t.Helper()
	for _, a := range control.StationAccounts() {
		write(a.KeysFile(), "invented")
	}
	if err := os.Symlink(control.StationProgram, filepath.Join(root, control.StationShell)); err != nil {
		t.Fatal(err)
	}
}

func TestUninstallRemovesTheFilesOfTheAutomaticUpdatesAndKeepsTheRest(t *testing.T) {
	f, _, _ := newHost(t)
	write := func(p string) {
		full := filepath.Join(f.root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("invented"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	system := []string{"/etc/apt/apt.conf.d/20auto-upgrades", "/etc/apt/apt.conf.d/50unattended-upgrades",
		"/etc/systemd/system/apt-daily-upgrade.service.d/10-other.conf"}
	for _, p := range system {
		write(p)
	}
	apply(t, f, false)
	for _, p := range []string{"/etc/apt/apt.conf.d/52qhost-unattended-upgrades", "/etc/systemd/system/apt-daily-upgrade.timer.d/50-qhost.conf",
		"/etc/systemd/system/apt-daily-upgrade.service.d/50-qhost.conf", "/etc/systemd/system/apt-daily-upgrade.timer.d"} {
		if exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	for _, p := range system {
		if !exists(f.root, p) {
			t.Errorf("%s was removed", p)
		}
	}
	if n := strings.Count(strings.Join(f.ran, "\n"), "systemctl daemon-reload"); n != 1 {
		t.Errorf("daemon-reload ran %d times, want once after the removal", n)
	}
	// The timer takes its own time again: restarted while it runs, after systemd read the units again.
	reload := slices.Index(f.ran, "systemctl daemon-reload")
	restart := slices.Index(f.ran, "systemctl try-restart -- apt-daily-upgrade.timer")
	if restart < 0 || restart < reload {
		t.Errorf("the timer is not restarted after daemon-reload: %q", f.ran)
	}
}

func TestUninstallRemovesTheFilesOfDnfAutomaticAndKeepsThePackageSettings(t *testing.T) {
	f, _, _ := newHost(t)
	write := func(p string) {
		full := filepath.Join(f.root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("invented"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("/etc/dnf/automatic.conf")
	for _, p := range pkgmgr.AutoPathsOf("dnf") {
		write(p)
	}
	apply(t, f, false)
	for _, p := range append(pkgmgr.AutoPathsOf("dnf"), "/etc/systemd/system/dnf-automatic.timer.d") {
		if exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	if !exists(f.root, "/etc/dnf/automatic.conf") || !exists(f.root, "/etc/dnf") {
		t.Error("the settings of the package or the folder /etc/dnf was removed")
	}
	if !slices.Contains(f.ran, "systemctl try-restart -- dnf-automatic.timer") {
		t.Errorf("the timer is not restarted: %q", f.ran)
	}
}

func TestUninstallWithoutAutomaticUpdatesNamesNone(t *testing.T) {
	f, _, _ := newHost(t)
	for _, p := range pkgmgr.AutoPaths() {
		if err := os.Remove(filepath.Join(f.root, p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range autoDirs() {
		if err := os.Remove(filepath.Join(f.root, d)); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := f.host().Plan(false, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Commands() {
		if strings.Contains(c, "apt") {
			t.Errorf("the plan names %q without automatic updates on the host", c)
		}
	}
}

// closeJournal gives the journal folder below root the mode the journal demands, which the plain write left open.
func closeJournal(t *testing.T, root string) {
	t.Helper()
	if err := os.Chmod(filepath.Join(root, hostchange.DefaultJournalDir), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestUninstallStopsAndRemovesTheRegularBackupAndKeepsItsSettings(t *testing.T) {
	f, _, _ := newHost(t)
	settings := filepath.Join(f.root, backuprun.SettingsPath)
	if err := os.WriteFile(settings, []byte("{}"), 0o640); err != nil {
		t.Fatal(err)
	}
	apply(t, f, true)
	for _, p := range []string{backuprun.TimerPath, backuprun.ServicePath, backuprun.CheckTimerPath, backuprun.CheckServicePath} {
		if exists(f.root, p) {
			t.Errorf("%s was not removed", p)
		}
	}
	if !exists(f.root, backuprun.SettingsPath) {
		t.Error("the settings of the regular backup were removed")
	}
	disable := slices.Index(f.ran, "systemctl disable --now -- qhost-backup.timer")
	stop := slices.Index(f.ran, "systemctl stop -- qhost-backup.service")
	if disable < 0 || stop < disable || slices.Index(f.ran, "systemctl daemon-reload") < stop {
		t.Errorf("the timer and the service are not stopped before the reload: %q", f.ran)
	}
}

func TestUninstallWithoutTheRegularBackupNamesNone(t *testing.T) {
	f, _, _ := newHost(t)
	for _, p := range backupUnits() {
		if err := os.Remove(filepath.Join(f.root, p)); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := f.host().Plan(false, testPages, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Commands() {
		if strings.Contains(c, "qhost-backup") {
			t.Errorf("the plan names %q without the regular backup on the host", c)
		}
	}
}

func TestPurgeDeletesTheFoldersOfTheBackupAndRemovalWithoutPurgeKeepsThem(t *testing.T) {
	for _, purge := range []bool{false, true} {
		f, _, _ := newHost(t)
		for _, d := range backupDirs() {
			if err := os.MkdirAll(filepath.Join(f.root, d), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(f.root, d, "derived"), []byte("invented"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		plan, err := f.host().Plan(purge, testPages, nil)
		if err != nil {
			t.Fatal(err)
		}
		sentence := plan.Sentence()
		for _, d := range backupDirs() {
			if !exists(f.root, d+"/derived") {
				t.Fatalf("%s is not set up", d)
			}
			if !strings.Contains(sentence, d) {
				t.Errorf("purge=%v: the sentence does not name %s", purge, d)
			}
			if got := slices.Contains(plan.Commands(), "rm -r "+d); got != purge {
				t.Errorf("purge=%v: plan has rm -r %s = %v", purge, d, got)
			}
		}
		if err := plan.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
		for _, d := range backupDirs() {
			if exists(f.root, d) == purge {
				t.Errorf("purge=%v: %s exists = %v", purge, d, !purge)
			}
		}
	}
}

func TestUnderSELinuxTheRemovalTakesTheRuleOfTheSocket(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"sys/fs/selinux/enforce":                                  "1",
		"etc/selinux/targeted/contexts/files/file_contexts.local": "/run/qhost-traefik(/.*)?    system_u:object_r:container_file_t:s0\n",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var plan Plan
	Host{Root: root}.planSELinux(&plan)
	want := []string{"semanage fcontext --delete '/run/qhost-traefik(/.*)?'"}
	if got := plan.Commands(); !slices.Equal(got, want) || plan.seLinuxSentence() == "" {
		t.Fatalf("plan %q", got)
	}
}
