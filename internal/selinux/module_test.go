package selinux

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const storeDir = "/var/lib/selinux/targeted/active/modules/400/"

func TestTheModuleGrantsOnlyTheMoveOfTheDeployServiceIntoDocker(t *testing.T) {
	got := normalCIL(QhostModule.CIL)
	want := "(optional qhost_container_runtime (allow unconfined_service_t container_runtime_t (process2 (nnp_transition nosuid_transition))))"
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
