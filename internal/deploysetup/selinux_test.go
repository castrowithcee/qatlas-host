package deploysetup

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestSetupInstallsThePolicyModuleUnderSELinuxBeforeTheStart(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	f.put("/sys/fs/selinux/enforce", "1\n")
	f.host.SELinux.Run = f.run
	plan, err := f.setUp()
	if err != nil {
		t.Fatal(err)
	}
	cmds := plan.Commands()
	i := slices.IndexFunc(cmds, func(c string) bool { return strings.HasPrefix(c, "semodule --install qhost.cil ") })
	j := slices.Index(cmds, "systemctl enable --now qhost-deploy")
	if i < 0 || i > j {
		t.Fatalf("the plan does not install the module before the start: %q", cmds)
	}
	k := slices.IndexFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, "semodule --install /") })
	if k < 0 || k > slices.Index(f.calls, "systemctl enable --now qhost-deploy") {
		t.Fatalf("ran %q", f.calls)
	}
}

func TestSetupWithoutSELinuxHasNoModuleStep(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	plan, err := f.host.Plan(context.Background())
	if err != nil || slices.ContainsFunc(plan.Commands(), func(c string) bool { return strings.Contains(c, "semodule") }) || len(plan.Warnings) != 0 {
		t.Fatalf("plan %q, warnings %q, %v", plan.Commands(), plan.Warnings, err)
	}
}

func TestAnUnreadablePolicyStoreIsAWarningOfThePlan(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	f.put("/sys/fs/selinux/enforce", "1\n")
	f.put("/etc/selinux/config", "SELINUXTYPE=../x\n")
	plan, err := f.host.Plan(context.Background())
	if err != nil || len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "policy module of qhost") {
		t.Fatalf("warnings %q, %v", plan.Warnings, err)
	}
}
