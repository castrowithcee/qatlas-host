package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlsetup"
)

// useControlHost replaces the account setup of the control stations with one below root whose tools only change
// the account files and make the directory of the channel. It returns the commands it was given.
func useControlHost(t *testing.T, root string) *[]string {
	t.Helper()
	for _, d := range []string{"/var/lib", "/usr/local/bin", "/etc"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rootAccount := "root:x:0:0::/root:/bin/sh\n"
	groups := "root:x:0:\nqhost:x:990:\n"
	for p, content := range map[string]string{filepath.Join("/etc", "passwd"): rootAccount, filepath.Join("/etc", "group"): groups} {
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			writeTestFile(t, filepath.Join(root, p), content)
		}
	}
	var commands []string
	number := func(name string) string {
		return map[string]string{control.StationUser: "991", control.StationProposeUser: "992"}[name]
	}
	old := controlSetup
	t.Cleanup(func() { controlSetup = old })
	controlSetup = controlsetup.Host{Owner: os.Getuid(), Group: os.Getgid(),
		Run: func(_ context.Context, name string, args ...string) error {
			commands = append(commands, name+" "+strings.Join(args, " "))
			appendTo := func(p, line string) {
				data, _ := os.ReadFile(filepath.Join(root, p))
				writeTestFile(t, filepath.Join(root, p), string(data)+line)
			}
			switch name {
			case "groupadd":
				appendTo("/etc/group", args[len(args)-1]+":x:"+number(args[len(args)-1])+":\n")
			case "useradd":
				name := args[len(args)-1]
				appendTo("/etc/passwd", name+":x:"+number(name)+":"+number(name)+"::/var/lib/"+name+":"+control.StationShell+"\n")
			case "systemd-tmpfiles":
				dir := strings.TrimSuffix(filepath.Base(args[len(args)-1]), ".conf")
				return os.MkdirAll(filepath.Join(root, "/run", dir), 0o750)
			}
			return nil
		}}
	return &commands
}

func TestTheControlStationAccountIsSetUpOnceAndThenRecorded(t *testing.T) {
	root := t.TempDir()
	commands := useControlHost(t, root)
	var report strings.Builder
	applied, err := runTransitions(context.Background(), root, []transition{controlAccountTransition}, &report)
	if err != nil || !slices.Equal(applied, []string{controlAccountTransition.name}) {
		t.Fatalf("applied %v, %v", applied, err)
	}
	for _, want := range []string{"groupadd --system qhost-control", "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-control.conf"} {
		if !slices.Contains(*commands, want) {
			t.Errorf("commands = %q lack %q", *commands, want)
		}
	}
	if !strings.Contains(report.String(), "the host service takes the channel at its next start") {
		t.Errorf("report = %q", report.String())
	}
	*commands = nil
	if applied, err := runTransitions(context.Background(), root, []transition{controlAccountTransition}, io.Discard); err != nil || len(applied) != 0 || len(*commands) != 0 {
		t.Fatalf("second run: %v, %q, %v", applied, *commands, err)
	}
}

func TestAnUnexpectedControlStationAccountStopsTheStepAndLeavesTheHostAsItWas(t *testing.T) {
	root := t.TempDir()
	useControlHost(t, root)
	writeTestFile(t, filepath.Join(root, "etc/passwd"), "root:x:0:0::/root:/bin/sh\nqhost-control:x:1001:1001::/home/x:/bin/bash\n")
	writeTestFile(t, filepath.Join(root, "etc/group"), "root:x:0:\nqhost-control:x:1001:\n")
	if _, err := runTransitions(context.Background(), root, []transition{controlAccountTransition}, io.Discard); err == nil {
		t.Fatal("took over an account that is not its own")
	}
	if _, err := os.Lstat(filepath.Join(root, control.StationHome)); err == nil {
		t.Error("the home was made")
	}
}

func TestAFailedControlStationStepIsTakenBackWithItsAccount(t *testing.T) {
	root := t.TempDir()
	commands := useControlHost(t, root)
	run := controlSetup.Run
	controlSetup.Run = func(ctx context.Context, name string, args ...string) error {
		if name == "systemd-tmpfiles" {
			*commands = append(*commands, "systemd-tmpfiles failed")
			return os.ErrPermission
		}
		return run(ctx, name, args...)
	}
	if _, err := runTransitions(context.Background(), root, []transition{controlAccountTransition}, io.Discard); err == nil {
		t.Fatal("applied")
	}
	for _, want := range []string{"userdel qhost-control", "groupdel qhost-control"} {
		if !slices.Contains(*commands, want) {
			t.Errorf("commands = %q lack %q", *commands, want)
		}
	}
	for _, p := range []string{control.StationHome, control.StationShell, "/etc/tmpfiles.d/qhost-control.conf"} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s stays after the rollback", p)
		}
	}
}

func TestAHostOfAnEarlierReleaseGetsTheAccountOfTheRoleProposeAndKeepsItsStations(t *testing.T) {
	root := t.TempDir()
	commands := useControlHost(t, root)
	steps := []transition{controlAccountTransition, controlProposeAccountTransition}
	if _, err := runTransitions(context.Background(), root, steps[:1], io.Discard); err != nil {
		t.Fatal(err)
	}
	stations := `restrict,command="/usr/local/bin/qhost control serve office" ssh-ed25519 AAAAexample role=read` + "\n"
	writeTestFile(t, filepath.Join(root, control.StationKeysFile), stations)
	*commands = nil
	applied, err := runTransitions(context.Background(), root, steps, io.Discard)
	if err != nil || !slices.Equal(applied, []string{"control-propose-account"}) {
		t.Fatalf("applied %v, %v", applied, err)
	}
	if slices.ContainsFunc(*commands, func(c string) bool { return !strings.Contains(c, control.StationProposeUser) }) || len(*commands) != 3 {
		t.Errorf("commands = %q", *commands)
	}
	if got, _ := os.ReadFile(filepath.Join(root, control.StationKeysFile)); string(got) != stations {
		t.Errorf("the stations changed: %q", got)
	}
	if got, err := os.ReadFile(filepath.Join(root, "/var/lib/qhost-control-propose/.ssh/authorized_keys")); err != nil || len(got) != 0 {
		t.Errorf("key file of the new account: %q, %v", got, err)
	}
}

func TestAFailedStepOfTheRoleProposeIsTakenBackAndLeavesTheOtherAccount(t *testing.T) {
	root := t.TempDir()
	commands := useControlHost(t, root)
	if _, err := runTransitions(context.Background(), root, []transition{controlAccountTransition}, io.Discard); err != nil {
		t.Fatal(err)
	}
	run := controlSetup.Run
	controlSetup.Run = func(ctx context.Context, name string, args ...string) error {
		if name == "systemd-tmpfiles" {
			return os.ErrPermission
		}
		return run(ctx, name, args...)
	}
	*commands = nil
	if _, err := runTransitions(context.Background(), root, []transition{controlAccountTransition, controlProposeAccountTransition}, io.Discard); err == nil {
		t.Fatal("applied")
	}
	if want := []string{"userdel qhost-control-propose", "groupdel qhost-control-propose"}; len(*commands) != 4 || !slices.Equal((*commands)[2:], want) {
		t.Errorf("commands = %q", *commands)
	}
	for p, there := range map[string]bool{"/var/lib/qhost-control-propose": false, "/etc/tmpfiles.d/qhost-control-propose.conf": false,
		control.StationKeysFile: true, control.StationShell: true, "/etc/tmpfiles.d/qhost-control.conf": true} {
		if _, err := os.Lstat(filepath.Join(root, p)); (err == nil) != there {
			t.Errorf("%s: %v, want it there: %v", p, err, there)
		}
	}
}
