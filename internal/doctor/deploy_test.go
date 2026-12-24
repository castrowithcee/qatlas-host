package doctor

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// channelInfo is the channel directory as the setup tests fake it: the fixture cannot give a path to root.
type channelInfo struct {
	mode     fs.FileMode
	uid, gid uint32
}

func (c channelInfo) Name() string       { return "qhost-deploy" }
func (c channelInfo) Size() int64        { return 0 }
func (c channelInfo) Mode() fs.FileMode  { return c.mode }
func (c channelInfo) ModTime() time.Time { return time.Time{} }
func (c channelInfo) IsDir() bool        { return c.mode.IsDir() }
func (c channelInfo) Sys() any           { return &syscall.Stat_t{Uid: c.uid, Gid: c.gid} }

const (
	deployRule = "d /run/qhost-deploy 2750 root qhost -\n"
	qhostGID   = 990
)

// setUpDeploy turns the fixture into a host where 'deploy-service setup' ran and everything is as it makes it.
func (f *fixture) setUpDeploy() {
	f.t.Helper()
	f.write(deploysetup.UnitPath(), packaging.DeployUnit, 0o644)
	f.write("/etc/tmpfiles.d/qhost-deploy.conf", []byte(deployRule), 0o644)
	f.write(deploysetup.ProxySocketTmpfilesConf, []byte("d /run/qhost-traefik 0700 root root -\n"), 0o644)
	f.dir("/run/qhost-traefik", 0o700)
	f.write("/etc/passwd", []byte("root:x:0:0:root:/root:/bin/sh\n"), 0o644)
	f.write("/etc/group", []byte("root:x:0:\nsudo:x:27:\nqhost:x:990:\n"), 0o644)
	f.dir(DeployConfigDir, 0o755)
	f.dir(DeployStateDir, 0o700)
	f.channel = channelInfo{mode: fs.ModeDir | fs.ModeSetgid | 0o750, uid: 0, gid: qhostGID}
	f.env.Deploy = deploysetup.Host{Lstat: func(string) (os.FileInfo, error) { return f.channel, nil }}
	f.setUpEvents()
}

func (f *fixture) stored(name, content string) {
	f.t.Helper()
	f.write(filepath.Join(DeployStateDir, name), []byte(content), 0o644)
}

func TestHealthyDeployService(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.answerLimits(control.ContainerLimitsResult{}) // the limits of the containers come from the service
	r := f.run()
	for _, x := range r.Findings {
		if x.Severity != kit.SeverityOK && !notSetUp[x.ID] {
			t.Errorf("%s is %s: %s %s", x.ID, x.Severity, x.Cause, x.Reason)
		}
	}
	if _, ok := r.Find("deploy-setup"); ok || len(r.Findings) != 42 {
		t.Fatalf("findings %v", severities(r))
	}
}

func TestDeployServiceNotSetUpHasNoError(t *testing.T) {
	f := newFixture(t)
	got := f.want("deploy-setup", kit.SeverityInfo)
	if !strings.Contains(got.Cause, "not set up") {
		t.Errorf("cause %q", got.Cause)
	}
	// Even a stored file with an unknown number is not looked at without the setup.
	f.stored("sources.json", `{"version":99}`)
	r := f.run()
	if _, ok := r.Find("deploy-stored"); ok || r.HasError() {
		t.Fatalf("findings %v", severities(r))
	}
}

func TestDeployUnit(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.write(deploysetup.UnitPath(), append([]byte("User=qhost-deploy\n"), packaging.DeployUnit...), 0o644)
	f.want("deploy-unit.content", kit.SeverityError)
	f.want("deploy-unit.valid", kit.SeverityError)

	f = newFixture(t)
	f.setUpDeploy()
	f.state = "failed"
	f.want("deploy-active.failed", kit.SeverityError)
}

func TestDeployChannelRuleAndDirectories(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.write("/etc/tmpfiles.d/qhost-deploy.conf", []byte("d /run/qhost-deploy 2750 qhost-deploy qhost -\n"), 0o644)
	f.want("deploy-rule", kit.SeverityError)

	f = newFixture(t)
	f.setUpDeploy()
	f.channel.gid = 12
	f.want("deploy-channel", kit.SeverityError)
	f.channel = channelInfo{mode: fs.ModeDir | 0o750, gid: qhostGID}
	f.want("deploy-channel", kit.SeverityError)

	f = newFixture(t)
	f.setUpDeploy()
	f.dir(DeployStateDir, 0o755)
	if got := f.want("deploy-state-dir.dir", kit.SeverityError); !strings.Contains(got.Cause, "mode is 0755") {
		t.Errorf("cause %q", got.Cause)
	}

	f = newFixture(t)
	f.setUpDeploy()
	f.dir(DeployConfigDir, 0o775)
	f.want("deploy-config-dir.dir", kit.SeverityError)
}

func TestChannelFilesOfAnotherUserAreAnErrorWithARepair(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.write("/etc/group", []byte("root:x:0:\ndocker:x:998:\nqhost:x:990:\n"), 0o644)
	f.channel.uid = uint32(os.Geteuid())
	f.env.Deploy.Foreign = func(uint32) bool { return true }
	f.dir("/run/qhost-deploy", 0o750)
	f.write("/run/qhost-deploy/control.sock.lock", nil, 0o600)
	got := f.want("deploy-channel-files", kit.SeverityError)
	if got.Repair == nil || !strings.Contains(got.Cause, "no process holds its lock") {
		t.Fatalf("finding %+v", got)
	}
}

func TestWrongGroupOfTheSettingsDirectoryIsAnError(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.env.LookupGroup = func(string) (uint32, error) { return uint32(os.Getgid()) + 1, nil }
	got := f.want("deploy-config-dir.dir", kit.SeverityError)
	if got.Subject != DeployConfigDir || !strings.Contains(got.Cause, "group is gid") {
		t.Errorf("finding %+v", got)
	}
}

func TestOwnerAndGroupWithoutAnAccountAreErrors(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.dir("/var/lib/qhost-other", 0o700)
	f.want("qhost-owners", kit.SeverityOK)

	f.env.UserIDExists = func(uint32) (bool, error) { return false, nil }
	f.env.GroupIDExists = func(uint32) (bool, error) { return false, nil }
	r := f.run()
	for _, id := range []string{"qhost-owners.etc-qhost-deploy", "qhost-owners.var-lib-qhost-deploy", "qhost-owners.var-lib-qhost-other"} {
		got, ok := r.Find(id)
		if !ok || got.Severity != kit.SeverityError || !strings.Contains(got.Cause, "owner uid") || !strings.Contains(got.Cause, "group gid") {
			t.Errorf("%s: %+v (found %v); report %v", id, got, ok, severities(r))
		}
	}
	if _, ok := r.Find("qhost-owners.var-lib-qhost"); ok {
		t.Error("the host service path, which has no dash after qhost, is reported")
	}

	// Only the group has no account.
	f.env.UserIDExists = func(id uint32) (bool, error) { return true, nil }
	got := f.want("qhost-owners.etc-qhost-deploy", kit.SeverityError)
	if strings.Contains(got.Cause, "owner uid") || !strings.Contains(got.Cause, "group gid") {
		t.Errorf("cause %q", got.Cause)
	}
}

func TestOwnersDoNotFollowALink(t *testing.T) {
	f := newFixture(t)
	f.dir("/elsewhere", 0o755)
	f.dir("/etc", 0o755)
	if err := os.Symlink(filepath.Join(f.root, "elsewhere"), filepath.Join(f.root, "etc", "qhost-link")); err != nil {
		t.Fatal(err)
	}
	f.env.UserIDExists = func(uint32) (bool, error) { return false, nil }
	// The link itself belongs to the test user, who has no account here; its target is not looked at.
	got := f.want("qhost-owners.etc-qhost-link", kit.SeverityError)
	if got.Subject != "/etc/qhost-link" {
		t.Errorf("subject %q", got.Subject)
	}
}

func TestAccountsOfEarlierSetupsRemain(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.write("/etc/passwd", []byte("root:x:0:0:root:/root:/bin/sh\nqhost-deploy:x:999:990::/nonexistent:/usr/sbin/nologin\n"), 0o644)
	got := f.want("deploy-remains", kit.SeverityWarning)
	if !strings.Contains(got.NextStep, "update migrate") {
		t.Errorf("next step %q", got.NextStep)
	}
}

func TestEveryRefusalOfTheStoredStateIsAFinding(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.want("deploy-stored", kit.SeverityOK)

	f.stored("sources.json", `{"version":99,"sources":[]}`)
	f.stored("grants.json", `{"schema":7,"grants":[]}`)
	f.stored("stacks-repo.json", `{"version":0}`)
	f.stored("runtime.db", strings.Repeat("not a database ", 20))
	f.write(hookservice.DefaultConfigPath, []byte(`{"version":5}`), 0o644)
	r := f.run()
	want := map[string][]string{
		"/var/lib/qhost-deploy/sources.json":     {"format number 99", "reads 2"},
		"/var/lib/qhost-deploy/grants.json":      {"format number 7", "reads 2"},
		"/var/lib/qhost-deploy/stacks-repo.json": {"no format number", "reads 1"},
		"/etc/qhost-hook/config.json":            {"format number 5", "reads 2"},
		"/var/lib/qhost-deploy/runtime.db":       {"no format number", "reads 1363694129"},
	}
	n := 0
	for _, x := range r.Findings {
		if x.Check != "deploy-stored" {
			continue
		}
		n++
		parts, ok := want[x.Subject]
		if !ok || x.Severity != kit.SeverityError {
			t.Errorf("unexpected finding %+v", x)
			continue
		}
		cause := strings.ReplaceAll(x.Cause, "this version ", "")
		for _, p := range parts {
			if !strings.Contains(cause, p) {
				t.Errorf("%s: cause %q lacks %q", x.Subject, x.Cause, p)
			}
		}
		if strings.Contains(x.Subject, f.root) || strings.Contains(x.Cause, f.root) {
			t.Errorf("finding shows the test root: %+v", x)
		}
	}
	if n != len(want) {
		t.Fatalf("%d findings of the stored state, want %d: %v", n, len(want), severities(r))
	}
}

func TestStoredStateChecksAreReadOnlyAndNeedRoot(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":99}`)
	f.root0 = false
	got := f.want("deploy-stored", kit.SeverityUnchecked)
	if !strings.Contains(got.Reason, "sudo qhost doctor") {
		t.Errorf("reason %q", got.Reason)
	}
	f.root0 = true
	f.run()
	data, err := os.ReadFile(filepath.Join(f.root, DeployStateDir, "sources.json"))
	if err != nil || string(data) != `{"version":99}` {
		t.Fatalf("the file changed: %q %v", data, err)
	}
	entries, _ := os.ReadDir(filepath.Join(f.root, DeployStateDir))
	if len(entries) != 1 {
		t.Errorf("the state directory has %d entries", len(entries))
	}
}

func TestTransitionOnlyInTheStartStepNamesTheRestart(t *testing.T) {
	f := newFixture(t)
	f.env.Transitions = append(f.env.Transitions,
		Transition{Name: "start-step", StartOnly: true, Done: func(context.Context, string) (bool, error) { return false, nil }})
	got := f.want("transitions.start-step", kit.SeverityError)
	if !strings.Contains(got.NextStep, "sudo systemctl restart qhost-deploy") {
		t.Errorf("next step %q", got.NextStep)
	}
}

func TestDeployServiceProgram(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.env.Services = append(f.env.Services, Service{Name: "deploy", Version: func(context.Context) (string, error) { return "v1.1.0", nil }})
	if got := f.want("binary-version.deploy", kit.SeverityWarning); !strings.Contains(got.Cause, "v1.1.0") {
		t.Errorf("cause %q", got.Cause)
	}
	f.want("binary-replaced-deploy", kit.SeverityOK)

	f.write("/other", []byte("other"), 0o755)
	if err := os.Remove(f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "/other"), f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	f.want("binary-replaced-deploy", kit.SeverityWarning)

	f = newFixture(t)
	if _, ok := f.run().Find("binary-replaced-deploy"); ok {
		t.Error("a deploy service that is not set up is checked")
	}
}
