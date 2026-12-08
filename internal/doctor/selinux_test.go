package doctor

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

const sshFolder = "/var/lib/qhost-control/.ssh"

// withSELinux gives the fixture SELinux in the mode of enforce, the key folder of the control stations with labels
// of the type typ and no local rule; the commands of a repair are recorded.
func (f *fixture) withSELinux(enforce, typ string) *calls {
	f.write("/sys/fs/selinux/enforce", []byte(enforce), 0o644)
	f.write(sshFolder+"/authorized_keys", nil, 0o644)
	c := &calls{}
	f.env.SELinux.Run = c.run
	f.env.SELinux.Label = func(p string) (string, error) {
		if !strings.HasPrefix(p, filepath.Join(f.root, sshFolder)) {
			f.t.Errorf("label read outside the rules: %s", p)
		}
		return "system_u:object_r:" + typ + ":s0", nil
	}
	return c
}

func TestWithoutSELinuxTheCheckHasNoFinding(t *testing.T) {
	f := newFixture(t)
	f.write(sshFolder+"/authorized_keys", nil, 0o644)
	f.env.SELinux.Label = func(string) (string, error) { t.Fatal("a label was read without SELinux"); return "", nil }
	f.want("selinux", kit.SeverityOK)
}

func TestSELinuxModeIsShown(t *testing.T) {
	f := newFixture(t)
	f.withSELinux("1", "ssh_home_t")
	f.write("/etc/selinux/targeted/contexts/files/file_contexts.local", []byte(`/var/lib/qhost-control/\.ssh(/.*)? system_u:object_r:ssh_home_t:s0`+"\n"), 0o644)
	if got := f.want("selinux.mode", kit.SeverityInfo); !strings.Contains(got.Cause, "enforcing") {
		t.Fatalf("mode %+v", got)
	}
	if _, ok := f.run().Find("selinux.var-lib-qhost-control-ssh"); ok {
		t.Fatal("a host with the rule and the labels has a finding")
	}
}

func TestWrongLabelsUnderEnforcingAreAnErrorWithTheRepair(t *testing.T) {
	f := newFixture(t)
	c := f.withSELinux("1", "var_lib_t")
	got := f.want("selinux.var-lib-qhost-control-ssh", kit.SeverityError)
	for _, part := range []string{sshFolder + "/authorized_keys (var_lib_t)", "ssh_home_t", "sshd", "permanent rule"} {
		if !strings.Contains(got.Cause, part) {
			t.Errorf("cause lacks %q: %s", part, got.Cause)
		}
	}
	if !strings.Contains(got.NextStep, "policycoreutils-python-utils") || strings.Contains(strings.ToLower(got.NextStep), "disable") {
		t.Errorf("next step %q", got.NextStep)
	}
	_, rep := f.repair("selinux.var-lib-qhost-control-ssh")
	want := []string{`semanage fcontext --add --type ssh_home_t '/var/lib/qhost-control/\.ssh(/.*)?'`, "restorecon -R " + sshFolder}
	if !slices.Equal(rep.Display, want) {
		t.Fatalf("display %q", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*c) != 2 || !strings.HasPrefix((*c)[0], "semanage fcontext --add") || (*c)[1] != "restorecon -R "+sshFolder {
		t.Fatalf("ran %q", *c)
	}
}

func TestWrongLabelsUnderPermissiveAreAWarning(t *testing.T) {
	f := newFixture(t)
	f.withSELinux("0", "var_lib_t")
	f.want("selinux.var-lib-qhost-control-ssh", kit.SeverityWarning)
	if got := f.want("selinux.mode", kit.SeverityInfo); !strings.Contains(got.Cause, "permissive") {
		t.Fatalf("mode %+v", got)
	}
}

func TestUnreadableLabelsWithoutRootAreUnchecked(t *testing.T) {
	f := newFixture(t)
	f.withSELinux("1", "ssh_home_t")
	f.root0 = false
	f.env.SELinux.Label = func(string) (string, error) { return "", os.ErrPermission }
	f.want("selinux", kit.SeverityUnchecked)
}

func TestStackFoldersWithoutTheContainerTypeOfferTheRelabel(t *testing.T) {
	f := newFoldersFixture(t)
	c := f.withSELinux("1", "var_t")
	f.env.SELinux.Label = func(string) (string, error) { return "system_u:object_r:var_t:s0", nil }
	got := f.want("folders-system-selinux.srv-stacks", kit.SeverityError)
	if !strings.Contains(got.Cause, "container_file_t") || !strings.Contains(got.Cause, "and ") || !strings.Contains(got.Cause, "containers use") {
		t.Errorf("cause %s", got.Cause)
	}
	_, rep := f.repair("folders-system-selinux.srv-stacks")
	want := []string{"semanage fcontext --add --type container_file_t '/srv/stacks(/.*)?'", "restorecon -R /srv/stacks"}
	if !slices.Equal(rep.Display, want) {
		t.Fatalf("display %q", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil || len(*c) != 2 || (*c)[1] != "restorecon -R /srv/stacks" {
		t.Fatalf("run %v, ran %q", err, *c)
	}
}

func TestStackFoldersWithoutSELinuxHaveNoFinding(t *testing.T) {
	f := newFoldersFixture(t)
	f.env.SELinux.Label = func(string) (string, error) { t.Fatal("a label was read without SELinux"); return "", nil }
	f.want("folders-system-selinux", kit.SeverityOK)
}

func TestAMissingPolicyModuleOfADeployServiceIsInstalledByTheRepair(t *testing.T) {
	f := newFoldersFixture(t)
	c := f.withSELinux("1", "ssh_home_t")
	f.env.SELinux.Label = func(string) (string, error) { return "system_u:object_r:container_file_t:s0", nil }
	got := f.want("selinux.module", kit.SeverityError)
	if !strings.Contains(got.Cause, "NoNewPrivileges") || strings.Contains(strings.ToLower(got.NextStep), "disable") {
		t.Errorf("finding %+v", got)
	}
	_, rep := f.repair("selinux.module")
	if len(rep.Display) != 1 || !strings.HasPrefix(rep.Display[0], "semodule --install qhost.cil ") {
		t.Fatalf("display %q", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil || len(*c) != 1 || !strings.HasPrefix((*c)[0], "semodule --install /") {
		t.Fatalf("run %v, ran %q", err, *c)
	}
	f.write("/var/lib/selinux/targeted/active/modules/400/qhost/hll", selinux.QhostModule.CIL, 0o600)
	if _, ok := f.run().Find("selinux.module"); ok {
		t.Fatal("the installed module is still reported")
	}
}

func TestAHostWithoutADeployServiceNeedsNoPolicyModule(t *testing.T) {
	f := newFixture(t)
	f.withSELinux("1", "ssh_home_t")
	if _, ok := f.run().Find("selinux.module"); ok {
		t.Fatal("a host without a deploy service is asked for the module")
	}
}
