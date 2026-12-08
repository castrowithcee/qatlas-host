package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// useStackSELinux fakes SELinux for stack folders, which are real paths: the mode file lies below a root of its own
// and the folder dir is mirrored there, so the check finds it; every label has the type typ.
func useStackSELinux(t *testing.T, enforce, typ string, dirs ...string) *[]string {
	t.Helper()
	root := t.TempDir()
	if enforce != "" {
		writeTestFile(t, filepath.Join(root, "sys/fs/selinux/enforce"), enforce)
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var commands []string
	old := selinuxSetup
	t.Cleanup(func() { selinuxSetup = old })
	selinuxSetup = selinux.Host{Root: root,
		Run: func(_ context.Context, name string, args ...string) error {
			commands = append(commands, name+" "+strings.Join(args, " "))
			return nil
		},
		Label: func(string) (string, error) { return "system_u:object_r:" + typ + ":s0", nil },
	}
	return &commands
}

func TestGrantLabelsTheStackFolderUnderSELinuxAndNamesTheCommands(t *testing.T) {
	useFolderHost(t)
	dir := filepath.Join(t.TempDir(), "stacks")
	commands := useStackSELinux(t, "1", "var_t", dir)
	var notice strings.Builder
	if err := folders.grant(context.Background(), dir, true, &notice); err != nil {
		t.Fatal(err)
	}
	want := []string{"semanage fcontext --add --type container_file_t " + dir + "(/.*)?", "restorecon -R " + dir}
	if !slices.Equal(*commands, want) || !strings.Contains(notice.String(), "Set the SELinux label of the stack folder: semanage fcontext") {
		t.Fatalf("commands %q, notice %q", *commands, notice.String())
	}
	if lines := stackFolderSELinuxLines(dir); len(lines) != 1 || !strings.Contains(lines[0], "SELinux is enforcing") {
		t.Fatalf("preview %q", lines)
	}
}

func TestGrantWithoutSELinuxLabelsNothing(t *testing.T) {
	useFolderHost(t)
	dir := filepath.Join(t.TempDir(), "stacks")
	commands := useStackSELinux(t, "", "var_t", dir)
	var notice strings.Builder
	if err := folders.grant(context.Background(), dir, true, &notice); err != nil {
		t.Fatal(err)
	}
	if len(*commands) != 0 || strings.Contains(notice.String(), "SELinux label") || stackFolderSELinuxLines(dir) != nil {
		t.Fatalf("commands %q, notice %q", *commands, notice.String())
	}
}
