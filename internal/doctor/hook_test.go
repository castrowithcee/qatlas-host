package doctor

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const hookPasswd = "root:x:0:0:root:/root:/bin/sh\nqhost-hook:x:980:980::/nonexistent:/usr/sbin/nologin\nalice:x:1001:1001::/home/alice:/bin/sh\n"
const hookGroups = "root:x:0:\nqhost:x:990:\nqhost-hook:x:980:\nalice:x:1001:\n"

// setUpHook turns the fixture into a host where 'hook-service setup' ran, with the instance of alice, and everything
// is as it makes it. The commands of the plan are recorded.
func (f *fixture) setUpHook() *calls {
	f.t.Helper()
	c := f.setUpInstance()
	f.write("/etc/passwd", []byte(hookPasswd), 0o644)
	f.write("/etc/group", []byte(hookGroups), 0o644)
	f.write(deploysetup.HookUnitPath(), packaging.HookUnit, 0o644)
	f.write(hookservice.DefaultConfigPath, []byte(`{"version":2,"listen":"127.0.0.1:8480","hooks":[]}`), 0o644)
	f.dir(deploysetup.HookConfigDir, 0o755)
	rule, dirs, err := f.hostForHook().HookFolders()
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(deploysetup.HookTmpfilesConf, rule, 0o644)
	for i, d := range dirs {
		mode := fs.FileMode(0o770)
		if i == 0 {
			mode = 0o755
		}
		f.dir(d, mode)
	}
	return c
}

func (f *fixture) hostForHook() deploysetup.Host { return deploysetup.Host{Root: f.root} }

func TestHealthyReceiver(t *testing.T) {
	f := newFixture(t)
	f.setUpHook()
	r := f.run()
	n := 0
	for _, x := range r.Findings {
		if x.Area == areaHook {
			n++
			if x.Severity != kit.SeverityOK {
				t.Errorf("%s is %s: %s %s", x.ID, x.Severity, x.Cause, x.Reason)
			}
		}
	}
	if _, ok := r.Find("hook-setup"); ok || n != 6 {
		t.Fatalf("%d findings of the receiver, %v", n, severities(r))
	}
}

func TestReceiverChecksFailForTheirOwnCause(t *testing.T) {
	cases := []struct {
		name, id string
		break_   func(f *fixture)
	}{
		{"unit differs", "hook-unit.content", func(f *fixture) { f.write(deploysetup.HookUnitPath(), []byte("[Service]\n"), 0o644) }},
		{"unit invalid", "hook-unit.valid", func(f *fixture) {
			f.write(deploysetup.HookUnitPath(), append([]byte("User=root\n"), packaging.HookUnit...), 0o644)
		}},
		{"not active", "hook-active.inactive", func(f *fixture) { f.state = "inactive" }},
		{"rule differs", "hook-rule", func(f *fixture) {
			f.write(deploysetup.HookTmpfilesConf, []byte("d /run/qhost-hook 0777 root root -\n"), 0o644)
		}},
		{"rule missing", "hook-rule", func(f *fixture) { _ = os.Remove(filepath.Join(f.root, deploysetup.HookTmpfilesConf)) }},
		{"settings directory mode", "hook-config-dir.dir", func(f *fixture) { f.dir(deploysetup.HookConfigDir, 0o775) }},
		{"marker folder missing", "hook-folders.alice", func(f *fixture) { _ = os.Remove(filepath.Join(f.root, hookservice.DefaultRunDir, "alice")) }},
		{"marker folder mode", "hook-folders.alice", func(f *fixture) { f.dir(filepath.Join(hookservice.DefaultRunDir, "alice"), 0o777) }},
		{"folder of the receiver missing", "hook-folders.qhost-hook", func(f *fixture) {
			_ = os.RemoveAll(filepath.Join(f.root, hookservice.DefaultRunDir))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.setUpHook()
			f.want(strings.SplitN(tc.id, ".", 2)[0], kit.SeverityOK)
			tc.break_(f)
			f.want(tc.id, kit.SeverityError)
		})
	}
}

func TestReceiverRuleRepairIsTheStepsOfThePlan(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHook()
	f.write(deploysetup.HookTmpfilesConf, []byte("d /run/qhost-hook 0777 root root -\n"), 0o644)
	_, rep := f.repair("hook-rule")
	if len(rep.Display) != 2 || !strings.HasPrefix(rep.Display[0], "write "+deploysetup.HookTmpfilesConf) ||
		rep.Display[1] != "systemd-tmpfiles --create "+deploysetup.HookTmpfilesConf {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*c, "\n"), "systemd-tmpfiles --create "+deploysetup.HookTmpfilesConf) {
		t.Errorf("commands %v", *c)
	}
	f.want("hook-rule", kit.SeverityOK)
}

func TestReceiverUnitRepairWritesTheUnitAndRestarts(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHook()
	f.write(deploysetup.HookUnitPath(), []byte("[Service]\n"), 0o644)
	_, rep := f.repair("hook-unit.content")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(*c, "\n")
	if !strings.Contains(got, "systemctl daemon-reload") || !strings.Contains(got, "systemctl restart qhost-hook") {
		t.Errorf("commands %v", *c)
	}
	f.want("hook-unit", kit.SeverityOK)
}

func TestReceiverMarkerFolderRepairCreatesTheFolders(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHook()
	_ = os.Remove(filepath.Join(f.root, hookservice.DefaultRunDir, "alice"))
	_, rep := f.repair("hook-folders.alice")
	if err := rep.Run(context.Background()); err != nil || !strings.Contains(strings.Join(*c, "\n"), "systemd-tmpfiles --create "+deploysetup.HookTmpfilesConf) {
		t.Errorf("commands %v, error %v", *c, err)
	}
}

func TestReceiverChecksNeedNoRoot(t *testing.T) {
	f := newFixture(t)
	f.setUpHook()
	f.root0 = false
	f.want("hook-unit", kit.SeverityOK)
	f.want("hook-folders", kit.SeverityOK)
}

func TestHelperUnitsAreCheckedAndRepairedByThePlanOfTheUpdate(t *testing.T) {
	f := newFixture(t)
	f.want("helper-unit", kit.SeverityOK)
	f.write(deploysetup.HelperSocketPath(), []byte("[Socket]\nSocketMode=0666\n"), 0o644)
	_ = os.Remove(filepath.Join(f.root, deploysetup.HelperTemplatePath()))
	f.want("helper-unit.content", kit.SeverityError)
	_, rep := f.repair("helper-unit.content")
	if len(rep.Display) < 3 || !strings.HasPrefix(rep.Display[0], "write "+deploysetup.HelperTemplatePath()) ||
		!strings.HasPrefix(rep.Display[1], "write "+deploysetup.HelperSocketPath()) || rep.Display[2] != "systemctl daemon-reload" {
		t.Fatalf("display %v", rep.Display)
	}
}
