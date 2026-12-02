package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// calls records the commands a repair runs instead of running them.
type calls []string

func (c *calls) run(_ context.Context, name string, args ...string) error {
	*c = append(*c, name+" "+strings.Join(args, " "))
	return nil
}

func (f *fixture) repair(id string) (kit.Finding, *kit.Repair) {
	f.t.Helper()
	got, ok := f.run().Find(id)
	if !ok || got.Repair == nil {
		f.t.Fatalf("finding %s has no repair: %v", id, severities(f.run()))
	}
	if !got.Repair.NeedsRoot {
		f.t.Errorf("repair of %s does not need root", id)
	}
	return got, got.Repair
}

func TestHostDirectoryRepairSetsModeAndRestartsTheService(t *testing.T) {
	f := newFixture(t)
	var c calls
	f.env.Run = c.run
	f.dir(HostRunDir, 0o755)
	_, rep := f.repair("host-run-dir.dir")
	if last := rep.Display[len(rep.Display)-1]; last != "systemctl restart qhost" {
		t.Errorf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c) != 3 || !strings.HasPrefix(c[1], "chmod 0750 ") || c[2] != "systemctl restart qhost" {
		t.Errorf("commands %v", c)
	}

	c = nil
	f = newFixture(t)
	f.env.Run = c.run
	f.dir("/var/lib/qhost", 0o755)
	_, rep = f.repair("host-state-dir.dir")
	if err := rep.Run(context.Background()); err != nil || c[len(c)-1] != "systemctl restart qhost" {
		t.Errorf("commands %v, error %v", c, err)
	}
}

func TestHostUnitAndAuditChainOfferNoRepair(t *testing.T) {
	f := newFixture(t)
	f.write(HostUnitPath, []byte("[Service]\n"), 0o644)
	if got := f.want("host-unit.content", kit.SeverityError); got.Repair != nil {
		t.Error("the unit of the host service has a repair")
	}
	f = newFixture(t)
	day := filepath.Join(f.root, "/var/lib/qhost/logs", "2030-01-02.jsonl")
	if err := os.MkdirAll(filepath.Dir(day), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(day, []byte("not a log line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := f.want("host-audit.broken", kit.SeverityError); got.Repair != nil {
		t.Error("a broken chain has a repair")
	}
}

func TestReplacedProgramRepairRestartsTheService(t *testing.T) {
	f := newFixture(t)
	var c calls
	f.env.Run = c.run
	f.write("/other", []byte("other"), 0o755)
	if err := os.Remove(f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "/other"), f.procExe("42")); err != nil {
		t.Fatal(err)
	}
	_, rep := f.repair("binary-replaced")
	if err := rep.Run(context.Background()); err != nil || len(c) != 1 || c[0] != "systemctl restart qhost" {
		t.Errorf("commands %v, error %v", c, err)
	}
}

func TestTransitionRepairMakesThePendingTransition(t *testing.T) {
	f := newFixture(t)
	var applied []string
	f.env.ApplyTransition = func(_ context.Context, name string) error { applied = append(applied, name); return nil }
	f.env.Transitions = append(f.env.Transitions,
		Transition{Name: "second-step", Done: func(context.Context, string) (bool, error) { return false, nil }})
	_, rep := f.repair("transitions.second-step")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || applied[0] != "second-step" {
		t.Errorf("applied %v", applied)
	}

	f.env.ApplyTransition = nil
	if got := f.want("transitions.second-step", kit.SeverityError); got.Repair != nil {
		t.Error("a repair without the code of the update")
	}
}

func TestStartOnlyTransitionRepairRestartsTheDeployService(t *testing.T) {
	f := newFixture(t)
	var c calls
	f.env.Run = c.run
	f.env.Transitions = append(f.env.Transitions,
		Transition{Name: "start-step", StartOnly: true, Done: func(context.Context, string) (bool, error) { return false, nil }})
	_, rep := f.repair("transitions.start-step")
	if err := rep.Run(context.Background()); err != nil || len(c) != 1 || c[0] != "systemctl restart qhost-deploy" {
		t.Errorf("commands %v, error %v", c, err)
	}
}

// setUpDeployPlan makes the groups the plan of the setup needs and fakes its commands.
func (f *fixture) setUpDeployPlan() *calls {
	f.t.Helper()
	f.setUpDeploy()
	f.write("/etc/group", []byte("root:x:0:\nqhost:x:990:\ndocker:x:991:\n"), 0o644)
	var c calls
	f.env.Deploy.Run = c.run
	// No real owner change: the test runs without root.
	f.env.Deploy.Chown = func(string, int, int) error { return nil }
	return &c
}

func TestDeployRuleRepairIsTheStepsOfTheSetupPlan(t *testing.T) {
	f := newFixture(t)
	c := f.setUpDeployPlan()
	f.write("/etc/tmpfiles.d/qhost-deploy.conf", []byte("d /run/qhost-deploy 2750 qhost-deploy qhost -\n"), 0o644)
	_, rep := f.repair("deploy-rule")
	// The plan names every open step of the setup; the fixture's faked Lstat also leaves the settings directory open.
	shown := strings.Join(rep.Display, "\n")
	if !strings.Contains(shown, "write /etc/tmpfiles.d/qhost-deploy.conf") ||
		!strings.Contains(shown, "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-deploy.conf") {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The plan asks systemd for the state of the unit; only the tmpfiles call changes something.
	var changed []string
	for _, cmd := range *c {
		if !strings.HasPrefix(cmd, "systemctl is-") {
			changed = append(changed, cmd)
		}
	}
	if len(changed) != 1 || changed[0] != "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-deploy.conf" {
		t.Errorf("commands %v", *c)
	}
	got, err := os.ReadFile(filepath.Join(f.root, "/etc/tmpfiles.d/qhost-deploy.conf"))
	if err != nil || string(got) != deployRule {
		t.Errorf("rule %q, error %v", got, err)
	}
	f.want("deploy-rule", kit.SeverityOK)
}

func TestDeployUnitRepairWritesTheUnitAndReloads(t *testing.T) {
	f := newFixture(t)
	c := f.setUpDeployPlan()
	f.write(deploysetup.UnitPath(), append([]byte("User=qhost-deploy\n"), packaging.DeployUnit...), 0o644)
	_, rep := f.repair("deploy-unit.content")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(f.root, deploysetup.UnitPath())); string(got) != string(packaging.DeployUnit) {
		t.Error("the unit was not written")
	}
	if len(*c) == 0 || (*c)[0] != "systemctl daemon-reload" {
		t.Errorf("commands %v", *c)
	}
	f.want("deploy-unit", kit.SeverityOK)
}

func TestDeployRemainsRepairRemovesTheAccountOfEarlierSetups(t *testing.T) {
	f := newFixture(t)
	c := f.setUpDeployPlan()
	f.write("/etc/passwd", []byte("root:x:0:0:root:/root:/bin/sh\nqhost-deploy:x:995:995::/:/usr/sbin/nologin\n"), 0o644)
	_, rep := f.repair("deploy-remains")
	if !strings.Contains(strings.Join(rep.Display, "\n"), "userdel qhost-deploy") {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*c, "\n"), "userdel qhost-deploy") {
		t.Errorf("commands %v", *c)
	}
}

func TestDeployStateDirectoryRepairIsThePathRepair(t *testing.T) {
	f := newFixture(t)
	var c calls
	f.setUpDeploy()
	f.env.Run = c.run
	f.dir(DeployStateDir, 0o755)
	_, rep := f.repair("deploy-state-dir.dir")
	if err := rep.Run(context.Background()); err != nil || !strings.HasPrefix(c[len(c)-1], "chmod 0700 ") {
		t.Errorf("commands %v, error %v", c, err)
	}
}
