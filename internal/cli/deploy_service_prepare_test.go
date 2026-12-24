package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// useOldDeployHost sets up a host that runs the deploy service in the setup of earlier releases below a temporary
// root. The runner removes the account like userdel would and records every command; chown records instead of
// changing owners.
func useOldDeployHost(t *testing.T, euid int) (root string, commands, chowns *[]string) {
	t.Helper()
	root = t.TempDir()
	commands, chowns = new([]string), new([]string)
	writeTestFile(t, filepath.Join(root, "etc/passwd"), "root:x:0:0::/root:/bin/bash\nqhost-deploy:x:996:996::/var/lib/qhost-deploy:/usr/sbin/nologin\n")
	writeTestFile(t, filepath.Join(root, "etc/group"), "root:x:0:\nqhost:x:997:\nqhost-deploy:x:996:\n")
	writeTestFile(t, filepath.Join(root, deploysetup.UnitPath()), string(packaging.DeployUnit))
	writeTestFile(t, filepath.Join(root, "etc/tmpfiles.d/qhost-deploy.conf"), "d /run/qhost-deploy 2750 qhost-deploy qhost -\n")
	writeTestFile(t, filepath.Join(root, "var/lib/qhost-deploy/runs/one.json"), "{}\n")
	outside := t.TempDir()
	writeTestFile(t, filepath.Join(outside, "foreign"), "")
	if err := os.Symlink(outside, filepath.Join(root, "var/lib/qhost-deploy/link")); err != nil {
		t.Fatal(err)
	}
	old := deploySetup
	deploySetup = deploySetupHost{euid: func() int { return euid }, host: deploysetup.Host{Root: root, WaitNoRun: noWaitDeploy,
		Chown: func(p string, _, _ int) error { *chowns = append(*chowns, p); return nil },
		Run: func(_ context.Context, name string, args ...string) error {
			line := name + " " + strings.Join(args, " ")
			*commands = append(*commands, line)
			if strings.HasPrefix(line, "systemd-tmpfiles") && strings.Contains(line, "fail") {
				return errors.New("failed")
			}
			if strings.HasPrefix(line, "systemd-tmpfiles --create ") && (strings.HasSuffix(line, "qhost-events.conf") || strings.HasSuffix(line, "qhost-stations.conf") || strings.HasSuffix(line, "qhost-traefik.conf")) {
				return makeRuleFolders(root, args[1])
			}
			if line == "userdel qhost-deploy" {
				writeTestFile(t, filepath.Join(root, "etc/passwd"), "root:x:0:0::/root:/bin/bash\n")
				writeTestFile(t, filepath.Join(root, "etc/group"), "root:x:0:\nqhost:x:997:\n")
			}
			return nil
		}}}
	t.Cleanup(func() { deploySetup = old })
	return root, commands, chowns
}

func TestDeployServicePrepareMovesTheOldSetupWithoutTouchingItsOwnUnitAndARepeatOnlyReportsDone(t *testing.T) {
	root, commands, chowns := useOldDeployHost(t, 0)
	code, _, stderr := run(t, "deploy-service", "prepare")
	if code != 0 || !strings.Contains(stderr, "transition deploy-service-as-root: applied\n") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, c := range *commands {
		if strings.HasPrefix(c, "systemctl") {
			t.Fatalf("the start step ran %q", c)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(root, "etc/tmpfiles.d/qhost-deploy.conf")); string(got) != "d /run/qhost-deploy 2750 root qhost -\n" {
		t.Fatalf("rule %q", got)
	}
	// The drop folder of the system instance exists before the service starts, without any systemctl call.
	if info, err := os.Stat(filepath.Join(root, "var/spool/qhost-events/system")); err != nil || !info.IsDir() {
		t.Fatalf("drop folder: %v %v", info, err)
	}
	// The account goes only after the service has started as root, which the start step cannot see.
	if got, _ := os.ReadFile(filepath.Join(root, "etc/passwd")); slices.Contains(*commands, "userdel qhost-deploy") ||
		!strings.Contains(string(got), "qhost-deploy:x:996:996:") {
		t.Fatalf("the start step removed the account: %v", *commands)
	}
	for _, c := range *chowns {
		if strings.Contains(c, "foreign") {
			t.Fatalf("a link was followed: %v", *chowns)
		}
	}
	n := len(*commands)
	code, _, stderr = run(t, "deploy-service", "prepare")
	if code != 0 || stderr != "transition deploy-service-as-root: already recorded\ntransition deploy-orphan-ids: already recorded\ntransition stack-git-root-only: already recorded\n" || len(*commands) != n {
		t.Fatalf("repeat: code %d, stderr %q, commands %v", code, stderr, (*commands)[n:])
	}
}

func TestDeployServicePrepareNeedsRootAndAFailureStopsTheStart(t *testing.T) {
	_, commands, _ := useOldDeployHost(t, 1000)
	if code, _, stderr := run(t, "deploy-service", "prepare"); code == 0 || !strings.Contains(stderr, "root") || len(*commands) != 0 {
		t.Fatalf("not root: code %d, stderr %q, commands %v", code, stderr, *commands)
	}
	deploySetup.euid = func() int { return 0 }
	deploySetup.host.Run = func(context.Context, string, ...string) error { return errors.New("exit status 1") }
	// The undo applies the restored rule again, which fails too: what is left is named.
	code, _, stderr := run(t, "deploy-service", "prepare")
	if code == 0 || !strings.Contains(stderr, "transition deploy-service-as-root") || !strings.Contains(stderr, "not taken back: deploy-service-as-root") ||
		!strings.Contains(stderr, "the deploy service does not start") || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Fatalf("failure: code %d, stderr %q", code, stderr)
	}
}

// useInventedFailureAtStart lets the start step run first and then a transition that fails.
func useInventedFailureAtStart(t *testing.T, first ...transition) {
	t.Helper()
	old := deployServiceTransitions
	t.Cleanup(func() { deployServiceTransitions = old })
	deployServiceTransitions = append(first, transition{name: "invented-failure",
		done:  func(context.Context, string) (bool, error) { return false, nil },
		apply: func(context.Context, string) error { return errors.New("invented failure") }})
}

func TestDeployServicePrepareTakesTheWholeRunBackWhenALaterTransitionFailsAndDoesNotStart(t *testing.T) {
	root, commands, _ := useOldDeployHost(t, 0)
	rule := filepath.Join(root, "etc/tmpfiles.d/qhost-deploy.conf")
	before, _ := os.ReadFile(rule)
	accounts := func() string {
		passwd, _ := os.ReadFile(filepath.Join(root, "etc/passwd"))
		group, _ := os.ReadFile(filepath.Join(root, "etc/group"))
		return string(passwd) + string(group)
	}
	wantAccounts := accounts()
	useInventedFailureAtStart(t, deployRootTransition)
	code, _, stderr := run(t, "deploy-service", "prepare")
	if code == 0 || !strings.Contains(stderr, "transition invented-failure failed: apply: invented failure") ||
		!strings.Contains(stderr, "transition deploy-service-as-root: taken back\n") || !strings.Contains(stderr, "the run was taken back") ||
		!strings.Contains(stderr, "the deploy service does not start") || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(rule); string(got) != string(before) {
		t.Fatalf("rule %q, before %q", got, before)
	}
	tmpfiles := "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-deploy.conf"
	if want := []string{tmpfiles, tmpfiles}; !slices.Equal(*commands, want) {
		t.Fatalf("commands %v, want the move and the undo %v", *commands, want)
	}
	if accounts() != wantAccounts || !strings.Contains(wantAccounts, "qhost-deploy:x:996:996:") || !strings.Contains(wantAccounts, "qhost-deploy:x:996:\n") {
		t.Fatalf("accounts %q, before %q", accounts(), wantAccounts)
	}
	if _, err := os.Lstat(filepath.Join(root, transitionLog)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the log of a run that was taken back stays: %v", err)
	}
	// A later start without the failure goes forward.
	deployServiceTransitions = []transition{deployRootTransition}
	if code, _, stderr := run(t, "deploy-service", "prepare"); code != 0 || !strings.Contains(stderr, "transition deploy-service-as-root: applied\n") {
		t.Fatalf("next start: code %d, stderr %q", code, stderr)
	}
}

func TestDeployServiceStartedRemovesTheOldAccountWhenTheServiceRunsAsRoot(t *testing.T) {
	root, commands, _ := useOldDeployHost(t, 0)
	if code, _, stderr := run(t, "deploy-service", "prepare"); code != 0 {
		t.Fatalf("prepare: code %d, stderr %q", code, stderr)
	}
	writeTestFile(t, filepath.Join(root, "proc/4242/status"), "Name:\tqhost\nUid:\t0\t0\t0\t0\n")
	t.Setenv("MAINPID", "4242")
	n := len(*commands)
	code, _, stderr := run(t, "deploy-service", "started")
	if code != 0 || !slices.Equal((*commands)[n:], []string{"userdel qhost-deploy"}) {
		t.Fatalf("code %d, stderr %q, commands %v", code, stderr, (*commands)[n:])
	}
	if got, _ := os.ReadFile(filepath.Join(root, "etc/passwd")); strings.Contains(string(got), "qhost-deploy") {
		t.Fatalf("passwd %q", got)
	}
	if code, _, _ := run(t, "deploy-service", "started"); code != 0 || len(*commands) != n+1 {
		t.Fatalf("repeat: code %d, commands %v", code, (*commands)[n:])
	}
	deploySetup.euid = func() int { return 1000 }
	if code, _, _ := run(t, "deploy-service", "started"); code == 0 {
		t.Fatal("ran without root")
	}
}

func TestDeployServicePrepareRefusesAfterATakenBackUpdateUntilMigrateGoesForward(t *testing.T) {
	root, commands, _ := useOldDeployHost(t, 0)
	useInventedTransitions(t, invented("invented-failure", failing))
	selfUpdate.root = root
	if code, _, stderr := run(t, "update", "migrate"); code != selfupdate.ExitTransitionReverted {
		t.Fatalf("migrate: code %d, stderr %q", code, stderr)
	}
	code, _, stderr := run(t, "deploy-service", "prepare")
	if code == 0 || !strings.Contains(stderr, "took its transitions back, so the deploy service does not start") ||
		!strings.Contains(stderr, "sudo qhost doctor") || len(*commands) != 0 {
		t.Fatalf("prepare: code %d, stderr %q, commands %v", code, stderr, *commands)
	}
	// A program of another version, as the kit puts back, does not see the mark.
	oldVersion := version
	t.Cleanup(func() { version = oldVersion })
	version = "v9.9.9"
	if code, _, stderr := run(t, "deploy-service", "prepare"); code != 0 {
		t.Fatalf("another version: code %d, stderr %q", code, stderr)
	}
	version = oldVersion
	transitions = nil
	if code, _, stderr := run(t, "update", "migrate"); code != 0 {
		t.Fatalf("migrate forward: code %d, stderr %q", code, stderr)
	}
	if code, _, stderr := run(t, "deploy-service", "prepare"); code != 0 || strings.Contains(stderr, "took its transitions back") {
		t.Fatalf("after migrate: code %d, stderr %q", code, stderr)
	}
}

func TestDeployServicePrepareRemovesTheChannelFilesOfAnEarlierRelease(t *testing.T) {
	root, _, _ := useOldDeployHost(t, 0)
	deploySetup.host.Foreign = func(uint32) bool { return true }
	dir := filepath.Join(root, "run/qhost-deploy")
	lock := filepath.Join(dir, "control.sock.lock")
	writeTestFile(t, lock, "")
	if err := os.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, "deploy-service", "prepare")
	if _, err := os.Lstat(lock); code != 0 || !os.IsNotExist(err) {
		t.Fatalf("code %d, lock error %v, stderr %q", code, err, stderr)
	}
}
