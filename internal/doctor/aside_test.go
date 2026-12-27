package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/hookservice"
)

const asideStamp = "20300102T030405Z"

// asideCalls records what the repair hands to the action of the host changes.
type asideCalls struct{ moves []string }

func (a *asideCalls) set(_ context.Context, src, dst string) error {
	a.moves = append(a.moves, src+" -> "+dst)
	return nil
}

func (f *fixture) asideEnv() (*asideCalls, *calls) {
	a, c := &asideCalls{}, &calls{}
	f.env.SetAside, f.env.Run = a.set, c.run
	f.env.Now = func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) }
	return a, c
}

func TestRefusedStateFileRepairSetsItAsideAndRestartsTheDeployService(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":99}`)
	a, c := f.asideEnv()
	file := DeployStateDir + "/sources.json"
	_, rep := f.repair("deploy-stored.var-lib-qhost-deploy-sources-json")
	want := []string{"qhost host apply state.set-aside " + file + " " + file + ".aside-" + asideStamp, "systemctl restart qhost-deploy"}
	if strings.Join(rep.Display, "\n") != strings.Join(want, "\n") {
		t.Errorf("display %q", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.moves) != 1 || a.moves[0] != file+" -> "+file+".aside-"+asideStamp || len(*c) != 1 || (*c)[0] != "systemctl restart qhost-deploy" {
		t.Errorf("moves %v, commands %v", a.moves, *c)
	}
}

func TestRefusedHookConfigurationRepairRestartsTheReceiver(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.write(hookservice.DefaultConfigPath, []byte(`{"version":5}`), 0o644)
	a, c := f.asideEnv()
	_, rep := f.repair("deploy-stored.etc-qhost-hook-config-json")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.moves) != 1 || !strings.HasPrefix(a.moves[0], hookservice.DefaultConfigPath+" -> ") || len(*c) != 1 || (*c)[0] != "systemctl restart qhost-hook" {
		t.Errorf("moves %v, commands %v", a.moves, *c)
	}
}

func TestStateFileSetAsideFailureStopsBeforeTheRestart(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":99}`)
	_, c := f.asideEnv()
	f.env.SetAside = func(context.Context, string, string) error { return errors.New("the name is taken") }
	_, rep := f.repair("deploy-stored.var-lib-qhost-deploy-sources-json")
	if err := rep.Run(context.Background()); err == nil || len(*c) != 0 {
		t.Errorf("error %v, commands %v", err, *c)
	}
}

func TestAsideNameIsFreeAndWithoutTheCodeThereIsNoRepair(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":99}`)
	f.stored("sources.json.aside-"+asideStamp, `{"version":1}`)
	f.asideEnv()
	_, rep := f.repair("deploy-stored.var-lib-qhost-deploy-sources-json")
	if last := rep.Display[0]; !strings.HasSuffix(last, ".aside-"+asideStamp+"-1") {
		t.Errorf("display %q", rep.Display)
	}
	f.env.SetAside = nil
	if got := f.want("deploy-stored.var-lib-qhost-deploy-sources-json", kit.SeverityError); got.Repair != nil {
		t.Error("a repair without the action of the host changes")
	}
}

func TestDamagedStateFileIsAFindingOfItsOwnThatIsSetAside(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":2,"sources":[{"id":`)
	got := f.want("deploy-stored.var-lib-qhost-deploy-sources-json", kit.SeverityError)
	if !strings.Contains(got.Cause, "damaged") || strings.Contains(got.Cause, "format number") ||
		!strings.Contains(got.NextStep, "sudo qhost doctor deploy-stored.var-lib-qhost-deploy-sources-json") {
		t.Errorf("finding %+v", got)
	}
	a, c := f.asideEnv()
	file := DeployStateDir + "/sources.json"
	_, rep := f.repair("deploy-stored.var-lib-qhost-deploy-sources-json")
	if rep.Display[0] != "qhost host apply state.set-aside "+file+" "+file+".aside-"+asideStamp {
		t.Errorf("display %q", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.moves) != 1 || len(*c) != 1 || (*c)[0] != "systemctl restart qhost-deploy" {
		t.Errorf("moves %v, commands %v", a.moves, *c)
	}
}

func TestEmptyOrMissingStateFileIsNoFinding(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("grants.json", "")
	f.stored("notify.json", " \n")
	f.want("deploy-stored", kit.SeverityOK)
}
