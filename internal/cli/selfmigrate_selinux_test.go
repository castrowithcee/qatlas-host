package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// useSELinux fakes SELinux below root: enforce, if set, is the content of its mode file, every label has the type
// typ, and the commands are recorded instead of run.
func useSELinux(t *testing.T, root, enforce, typ string) *[]string {
	t.Helper()
	if enforce != "" {
		writeTestFile(t, filepath.Join(root, "sys/fs/selinux/enforce"), enforce)
	}
	var commands []string
	old := selinuxSetup
	t.Cleanup(func() { selinuxSetup = old })
	selinuxSetup = selinux.Host{
		Run: func(_ context.Context, name string, args ...string) error {
			commands = append(commands, name+" "+strings.Join(args, " "))
			return nil
		},
		Label: func(string) (string, error) { return "system_u:object_r:" + typ + ":s0", nil },
	}
	return &commands
}

func TestMigrateLabelsTheKeyFolderOfTheControlAccountUnderSELinux(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	t.Setenv("TMPDIR", t.TempDir())
	useControlHost(t, h.dir)
	commands := useSELinux(t, h.dir, "1\n", "var_lib_t")
	code, _, stderr := run(t, "update", "migrate")
	want := []string{`semanage fcontext --add --type ssh_home_t /var/lib/qhost-control/\.ssh(/.*)?`,
		`semanage fcontext --add --type ssh_home_t /var/lib/qhost-control-propose/\.ssh(/.*)?`,
		"semanage fcontext --add --type container_file_t /run/qhost-traefik(/.*)?", "restorecon -R /var/lib/qhost-control/.ssh", "restorecon -R /var/lib/qhost-control-propose/.ssh"}
	if code != 0 || len(*commands) != 6 || !strings.HasPrefix((*commands)[0], "semodule --install ") ||
		!strings.HasSuffix((*commands)[0], "/qhost.cil") || !slices.Equal((*commands)[1:], want) ||
		!strings.Contains(stderr, "selinux: semodule --install qhost.cil (") ||
		!strings.Contains(stderr, `selinux: semanage fcontext --add --type ssh_home_t '/var/lib/qhost-control/\.ssh(/.*)?'; semanage fcontext --add --type ssh_home_t '/var/lib/qhost-control-propose/\.ssh(/.*)?'; semanage fcontext --add --type container_file_t '/run/qhost-traefik(/.*)?'; restorecon -R /var/lib/qhost-control/.ssh; restorecon -R /var/lib/qhost-control-propose/.ssh`+"\n") {
		t.Fatalf("code %d, commands %q, stderr %q", code, *commands, stderr)
	}
}

func TestMigrateWithoutSELinuxRunsNothingForIt(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	t.Setenv("TMPDIR", t.TempDir())
	useControlHost(t, h.dir)
	commands := useSELinux(t, h.dir, "", "var_lib_t")
	if code, _, stderr := run(t, "update", "migrate"); code != 0 || len(*commands) != 0 || strings.Contains(stderr, "selinux") {
		t.Fatalf("code %d, commands %q, stderr %q", code, *commands, stderr)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "var/lib/qhost-control/.ssh")); err != nil {
		t.Fatalf("the control account was not set up: %v", err)
	}
}
