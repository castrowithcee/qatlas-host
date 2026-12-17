package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

var instanceUnit = deploysetup.TemplatePath()

// aliceUnit is the unit of the instance of the test user, as the setup names it.
var aliceUnit = func() string {
	i, err := deploysetup.NewInstance("alice")
	if err != nil {
		panic(err)
	}
	return i.Unit()
}()

const (
	instancePasswd = "root:x:0:0:root:/root:/bin/sh\nalice:x:1001:1001::/home/alice:/bin/sh\n"
	instanceGroups = "root:x:0:\nqhost:x:990:\ndocker:x:991:\nalice:x:1001:\n"
	aliceState     = "/var/lib/qhost-deploy-alice"
	aliceChannel   = "/run/qhost-deploy-alice"
)

// setUpInstance turns the fixture into a host where 'deploy-service setup --rootless alice' ran and everything is
// as it makes it. The commands of the plan are recorded, and the faked systemd calls the unit enabled and active.
func (f *fixture) setUpInstance() *calls {
	f.t.Helper()
	f.write(instanceUnit, packaging.DeployInstanceUnit, 0o644)
	f.write("/etc/tmpfiles.d/qhost-deploy-alice.conf", []byte("d "+aliceChannel+" 2750 alice qhost -\n"), 0o644)
	f.write("/var/lib/systemd/linger/alice", nil, 0o644)
	f.write("/etc/passwd", []byte(instancePasswd), 0o644)
	f.write("/etc/group", []byte(instanceGroups), 0o644)
	f.write("/etc/subuid", []byte("alice:100000:65536\n"), 0o644)
	f.write("/etc/subgid", []byte("alice:100000:65536\n"), 0o644)
	f.write("/home/alice/.config/systemd/user/docker.service", []byte("[Service]\n"), 0o644)
	f.dir(aliceChannel, fs.ModeSetgid|0o750)
	f.dir(aliceState, 0o700)
	f.env.Dial = func(context.Context, string) error { return nil }
	f.setUpEvents()
	var c calls
	f.env.Deploy.Run = c.run
	return &c
}

func TestHealthyInstance(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	f.answerLimits(control.ContainerLimitsResult{}) // the limits of the containers come from the service
	r := f.run()
	n := 0
	for _, x := range r.Findings {
		if x.Area == areaInstances {
			n++
			if x.Severity != kit.SeverityOK {
				t.Errorf("%s is %s: %s %s", x.ID, x.Severity, x.Cause, x.Reason)
			}
		}
	}
	if _, ok := r.Find("instances-setup"); ok || n != 11 {
		t.Fatalf("%d findings of the instance, %v", n, severities(r))
	}
}

func TestNoInstanceOrReceiverIsInfoNotError(t *testing.T) {
	f := newFixture(t)
	for _, id := range []string{"instances-setup", "hook-setup"} {
		if got := f.want(id, kit.SeverityInfo); !strings.Contains(got.Cause, "not set up") && !strings.Contains(got.Cause, "no deploy instance") {
			t.Errorf("%s: cause %q", id, got.Cause)
		}
	}
	if f.run().HasError() {
		t.Error("a missing area is an error")
	}
}

func TestInstanceChecksFailForTheirOwnCause(t *testing.T) {
	cases := []struct {
		name, id string
		break_   func(f *fixture)
	}{
		{"template differs", "instance-alice-unit", func(f *fixture) { f.write(instanceUnit, []byte("[Service]\n"), 0o644) }},
		{"template missing", "instance-alice-unit", func(f *fixture) { _ = os.Remove(filepath.Join(f.root, instanceUnit)) }},
		{"not active", "instance-alice-active.failed", func(f *fixture) { f.state = "failed" }},
		{"no linger", "instance-alice-linger", func(f *fixture) { _ = os.Remove(filepath.Join(f.root, "/var/lib/systemd/linger/alice")) }},
		{"no subuid", "instance-alice-subids", func(f *fixture) { f.write("/etc/subuid", nil, 0o644) }},
		{"channel mode", "instance-alice-channel.dir", func(f *fixture) { f.dir(aliceChannel, 0o750) }},
		{"state mode", "instance-alice-state.dir", func(f *fixture) { f.dir(aliceState, 0o755) }},
		{"engine not reachable", "instance-alice-engine", func(f *fixture) {
			f.env.Dial = func(context.Context, string) error { return errors.New("connection refused") }
		}},
		{"engine socket missing", "instance-alice-engine", func(f *fixture) {
			f.env.Dial = func(context.Context, string) error { return fs.ErrNotExist }
		}},
		{"in docker", "instance-alice-groups", func(f *fixture) { f.write("/etc/group", []byte("docker:x:991:alice\nqhost:x:990:\n"), 0o644) }},
		{"in qhost", "instance-alice-groups", func(f *fixture) { f.write("/etc/group", []byte("qhost:x:990:alice\ndocker:x:991:\n"), 0o644) }},
		{"refused state", "instance-alice-stored.var-lib-qhost-deploy-alice-sources-json", func(f *fixture) {
			f.write(aliceState+"/sources.json", []byte(`{"version":99}`), 0o644)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.setUpInstance()
			f.want(strings.SplitN(tc.id, ".", 2)[0], kit.SeverityOK)
			tc.break_(f)
			f.want(tc.id, kit.SeverityError)
		})
	}
}

func TestInstanceChecksWithoutRootAreUnchecked(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	f.write(aliceState+"/sources.json", []byte(`{"version":99}`), 0o644)
	f.root0 = false
	for _, id := range []string{"instance-alice-engine", "instance-alice-stored"} {
		if got := f.want(id, kit.SeverityUnchecked); !strings.Contains(got.Reason, "sudo qhost doctor") {
			t.Errorf("%s: reason %q", id, got.Reason)
		}
	}
	f.want("instance-alice-linger", kit.SeverityOK)
}

func TestInstanceEngineCheckSendsNothingToDocker(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	var asked []string
	f.env.Dial = func(_ context.Context, p string) error { asked = append(asked, p); return nil }
	f.run()
	// The instance asks only the socket of its own engine; the engines area asks the one of the system engine.
	want := []string{filepath.Join(f.root, "/run/user/1001/docker.sock"), filepath.Join(f.root, "/var/run/docker.sock")}
	if !slices.Equal(asked, want) {
		t.Errorf("sockets %v, want %v", asked, want)
	}
}

func TestInstanceEngineGroupsAndSubIDsOfferNoRepair(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	f.env.Dial = func(context.Context, string) error { return errors.New("refused") }
	f.write("/etc/subgid", nil, 0o644)
	f.write("/etc/group", []byte("docker:x:991:alice\nqhost:x:990:\n"), 0o644)
	r := f.run()
	for _, id := range []string{"instance-alice-engine", "instance-alice-subids", "instance-alice-groups"} {
		if got, ok := r.Find(id); !ok || got.Severity != kit.SeverityError || got.Repair != nil {
			t.Errorf("%s: %+v", id, got)
		}
	}
}

func TestInstanceTemplateRepairIsThePlanAndRestartsTheInstance(t *testing.T) {
	f := newFixture(t)
	c := f.setUpInstance()
	var restarts calls
	f.env.Run = restarts.run
	f.write(instanceUnit, []byte("[Service]\n"), 0o644)
	_, rep := f.repair("instance-alice-unit")
	shown := strings.Join(rep.Display, "\n")
	if !strings.Contains(shown, "write "+instanceUnit) || !strings.Contains(shown, "systemctl daemon-reload") ||
		rep.Display[len(rep.Display)-1] != "systemctl restart "+aliceUnit {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(f.root, instanceUnit)); string(got) != string(packaging.DeployInstanceUnit) {
		t.Error("the template was not written")
	}
	if !strings.Contains(strings.Join(*c, "\n"), "systemctl daemon-reload") || len(restarts) != 1 || restarts[0] != "systemctl restart "+aliceUnit {
		t.Errorf("plan commands %v, restarts %v", *c, restarts)
	}
	f.want("instance-alice-unit", kit.SeverityOK)
}

func TestInstanceLingerAndChannelRepairsAreTheStepsOfThePlan(t *testing.T) {
	f := newFixture(t)
	c := f.setUpInstance()
	_ = os.Remove(filepath.Join(f.root, "/var/lib/systemd/linger/alice"))
	_, rep := f.repair("instance-alice-linger")
	if len(rep.Display) != 1 || rep.Display[0] != "loginctl enable-linger alice" {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil || !strings.Contains(strings.Join(*c, "\n"), "loginctl enable-linger alice") {
		t.Errorf("commands %v, error %v", *c, err)
	}

	f = newFixture(t)
	c = f.setUpInstance()
	if err := os.RemoveAll(filepath.Join(f.root, aliceChannel)); err != nil {
		t.Fatal(err)
	}
	_, rep = f.repair("instance-alice-channel.dir")
	if len(rep.Display) != 1 || rep.Display[0] != "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-deploy-alice.conf" {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil || len(*c) == 0 || (*c)[len(*c)-1] != "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-deploy-alice.conf" {
		t.Errorf("commands %v, error %v", *c, err)
	}
}

func TestInstanceInactiveRepairEnablesAndStartsTheUnit(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	var c calls
	f.env.Deploy.Run = func(ctx context.Context, name string, args ...string) error {
		if name == "systemctl" && strings.HasPrefix(args[0], "is-") {
			return errors.New("inactive")
		}
		return c.run(ctx, name, args...)
	}
	f.state = "inactive"
	_, rep := f.repair("instance-alice-active.inactive")
	if err := rep.Run(context.Background()); err != nil || len(c) != 1 || c[0] != "systemctl enable --now "+aliceUnit {
		t.Errorf("commands %v, error %v", c, err)
	}
}

func TestInstanceDirectoryRepairIsThePathRepair(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	var c calls
	f.env.Run = c.run
	f.dir(aliceState, 0o755)
	_, rep := f.repair("instance-alice-state.dir")
	if err := rep.Run(context.Background()); err != nil || len(c) == 0 || !strings.HasPrefix(c[len(c)-1], "chmod 0700 ") {
		t.Errorf("commands %v, error %v", c, err)
	}
}

func TestInstanceRefusedStateFileIsSetAsideAndTheInstanceRestarts(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	f.write(aliceState+"/sources.json", []byte(`{"version":99}`), 0o644)
	a, c := f.asideEnv()
	file := aliceState + "/sources.json"
	_, rep := f.repair("instance-alice-stored.var-lib-qhost-deploy-alice-sources-json")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.moves) != 1 || a.moves[0] != file+" -> "+file+".aside-"+asideStamp || len(*c) != 1 || (*c)[0] != "systemctl restart "+aliceUnit {
		t.Errorf("moves %v, commands %v", a.moves, *c)
	}
}

func TestInstanceChecksNeverTouchTheFiles(t *testing.T) {
	f := newFixture(t)
	c := f.setUpInstance()
	f.write(aliceState+"/sources.json", []byte(`{"version":99}`), 0o644)
	f.run()
	if len(*c) != 0 {
		t.Errorf("a check ran %v", *c)
	}
	if _, err := os.Stat(filepath.Join(f.root, aliceState, "sources.json")); err != nil {
		t.Error(err)
	}
}
