package selinux

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const storeDir = "/var/lib/selinux/targeted/active/modules/400/"

func TestTheModuleGrantsOnlyTheMoveIntoDockerAndTheSocketOfTheProxy(t *testing.T) {
	got := normalCIL(QhostModule.CIL)
	want := "(optional qhost_container_runtime (allow unconfined_service_t container_runtime_t (process2 (nnp_transition nosuid_transition)))) " +
		"(optional qhost_proxy_socket (allow container_t unconfined_service_t (unix_stream_socket (connectto))))"
	if QhostModule.Name != "qhost" || got != want {
		t.Fatalf("module %s: %s", QhostModule.Name, got)
	}
}

func TestWithoutSELinuxTheModuleCountsAsInstalled(t *testing.T) {
	f := newFake(t, "")
	if mode, current, err := f.CheckModule(QhostModule); err != nil || mode != Disabled || !current {
		t.Fatalf("CheckModule = %v, %v, %v", mode, current, err)
	}
}

func TestTheModuleIsReadFromTheStore(t *testing.T) {
	f := newFake(t, "1")
	if _, current, err := f.CheckModule(QhostModule); err != nil || current {
		t.Fatalf("missing module: %v, %v", current, err)
	}
	write(t, f.Root, storeDir+"qhost/cil", "(optional qhost_container_runtime\n(allow unconfined_service_t container_runtime_t (process2 (nnp_transition))))\n")
	if _, current, err := f.CheckModule(QhostModule); err != nil || current {
		t.Fatalf("an older module counts as current: %v, %v", current, err)
	}
	write(t, f.Root, storeDir+"qhost/hll", string(QhostModule.CIL))
	if _, current, err := f.CheckModule(QhostModule); err != nil || !current {
		t.Fatalf("the installed module: %v, %v", current, err)
	}
}

func TestACompressedStoreIsRead(t *testing.T) {
	f := newFake(t, "0")
	data, err := os.ReadFile("testdata/example.cil.bz2")
	if err != nil {
		t.Fatal(err)
	}
	write(t, f.Root, storeDir+"example/cil", string(data))
	m := Module{Name: "example", CIL: []byte("(allow example_t example_file_t\n    (file (read)))")}
	if _, current, err := f.CheckModule(m); err != nil || !current {
		t.Fatalf("CheckModule = %v, %v", current, err)
	}
}

func TestModulePlanInstallsACopyAndRemovesIt(t *testing.T) {
	f := newFake(t, "1")
	var file string
	f.Run = func(_ context.Context, name string, args ...string) error {
		if name != "semodule" || len(args) != 2 || args[0] != "--install" || filepath.Base(args[1]) != "qhost.cil" {
			t.Fatalf("ran %s %q", name, args)
		}
		file = args[1]
		if data, err := os.ReadFile(file); err != nil || string(data) != string(QhostModule.CIL) {
			t.Fatalf("the copy: %v", err)
		}
		return nil
	}
	plan := f.ModulePlan(QhostModule)
	if got := plan.Commands(); len(got) != 1 || !strings.HasPrefix(got[0], "semodule --install qhost.cil ") {
		t.Fatalf("plan %q", got)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
		t.Fatalf("the temporary folder stays: %v", err)
	}
}

func TestTheRemovalTakesOnlyAnInstalledModule(t *testing.T) {
	f := newFake(t, "1")
	if p, err := f.PlanRemoveModule(QhostModule); err != nil || !p.Empty() {
		t.Fatalf("a missing module: %q, %v", p.Commands(), err)
	}
	write(t, f.Root, storeDir+"qhost/cil", string(QhostModule.CIL))
	if p, err := f.PlanRemoveModule(QhostModule); err != nil || len(p.Commands()) != 1 || p.Commands()[0] != "semodule --remove qhost" {
		t.Fatalf("an installed module: %q, %v", p.Commands(), err)
	}
}

func TestARuleIsWrittenForTheFolderThePolicyTakesForIt(t *testing.T) {
	f := newFake(t, "1")
	const subs = "/etc/selinux/targeted/contexts/files/file_contexts.subs_dist"
	write(t, f.Root, subs, "# aliases\n/run /var/run\n")
	_, problems, err := f.Check(ProxyRules)
	if err != nil || len(problems) != 1 || problems[0].Rule.Pattern != "/var/run/qhost-traefik(/.*)?" || problems[0].Rule.Path != "/run/qhost-traefik" {
		t.Fatalf("Check = %+v, %v", problems, err)
	}
	write(t, f.Root, "/etc/selinux/targeted/contexts/files/file_contexts.local", "/var/run/qhost-traefik(/.*)?    system_u:object_r:container_file_t:s0\n")
	if _, problems, err := f.Check(ProxyRules); err != nil || len(problems) != 0 {
		t.Fatalf("a set rule: %+v, %v", problems, err)
	}
	drop, err := f.PlanDrop(ProxyRules)
	if want := "semanage fcontext --delete '/var/run/qhost-traefik(/.*)?'"; err != nil || len(drop.Commands()) != 1 || drop.Commands()[0] != want {
		t.Fatalf("PlanDrop = %q, %v", drop.Commands(), err)
	}
	write(t, f.Root, subs, "/var/run /run\n")
	if _, problems, _ := f.Check(ProxyRules); len(problems) != 1 || problems[0].Rule.Pattern != "/run/qhost-traefik(/.*)?" {
		t.Fatalf("the other direction: %+v", problems)
	}
}
