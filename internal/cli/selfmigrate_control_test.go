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
				appendTo("/etc/group", control.StationGroup+":x:991:\n")
			case "useradd":
				appendTo("/etc/passwd", control.StationUser+":x:991:991::"+control.StationHome+":"+control.StationShell+"\n")
			case "systemd-tmpfiles":
				return os.MkdirAll(filepath.Join(root, control.StationEndpoint().Dir), 0o750)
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
	if err != nil || !slices.Equal(applied, []string{controlAccountName}) {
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
	for _, p := range []string{control.StationHome, control.StationShell, control.StationTmpfilesConf} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s stays after the rollback", p)
		}
	}
}
