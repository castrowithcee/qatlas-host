package profile

import (
	"context"
	"errors"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// demoBlock differs from every host; steps are what it plans.
type demoBlock struct {
	updatesBlock
	name  string
	steps []Step
	fail  error
	reads *int
}

func (b demoBlock) Name() string { return b.name }
func (b demoBlock) Read(context.Context, Env) (any, error) {
	*b.reads++
	return nil, b.fail
}
func (demoBlock) Compare(*yaml.Node, any) []string                             { return []string{"it differs"} }
func (b demoBlock) Plan(context.Context, Env, *yaml.Node, any) ([]Step, error) { return b.steps, nil }

// demoRootBlock is a demoBlock that only root can read.
type demoRootBlock struct{ demoBlock }

func (demoRootBlock) ReadsAsRoot() {}

func demoWanted(names ...string) Effective {
	var eff Effective
	for _, n := range names {
		eff.Blocks = append(eff.Blocks, Source{Block: n, Layer: LayerRole, Value: map[string]any{"demo": true}})
	}
	return eff
}

func TestABlockThatNeedsRootIsReadOnlyAsRoot(t *testing.T) {
	var reads int
	known := []Block{demoRootBlock{demoBlock{name: "demo", steps: []Step{{Action: "demo.fix"}}, reads: &reads}}}
	d := compareWanted(context.Background(), demoWanted("demo"), Env{}, known)
	if len(d) != 1 || d[0].Status != StatusNeedsRoot || len(d[0].Steps) != 0 || reads != 0 {
		t.Fatalf("without root: %+v, %d reads", d, reads)
	}
	d = compareWanted(context.Background(), demoWanted("demo"), Env{Root: true}, known)
	if d[0].Status != StatusDiffers || len(d[0].Steps) != 1 || d[0].Layer != LayerRole || reads != 1 {
		t.Fatalf("as root: %+v, %d reads", d, reads)
	}
}

func TestASetupSomeoneElseLeadsIsShownAndNotPlanned(t *testing.T) {
	var reads int
	known := []Block{demoBlock{name: "foreign", reads: &reads}, demoBlock{name: "own", steps: []Step{{Action: "demo.fix"}}, reads: &reads},
		demoBlock{name: "broken", fail: errors.New("demo failure"), reads: &reads}}
	d := compareWanted(context.Background(), demoWanted("foreign", "own", "broken", "later"), Env{}, known)
	want := []Status{StatusDiffers, StatusDiffers, StatusUnread, StatusUnsupported}
	for i, s := range want {
		if d[i].Status != s {
			t.Errorf("%s: %s, want %s", d[i].Block, d[i].Status, s)
		}
	}
	if steps, err := PlannedSteps(d, ""); err != nil || len(steps) != 1 || steps[0].Action != "demo.fix" {
		t.Errorf("steps %+v, %v", steps, err)
	}
	if steps, err := PlannedSteps(d, "foreign"); err != nil || len(steps) != 0 {
		t.Errorf("steps of the foreign setup %+v, %v", steps, err)
	}
	if _, err := PlannedSteps(d, "absent"); !errors.Is(err, ErrNoBlock) {
		t.Errorf("an absent block: %v", err)
	}
}

func TestWantedUpdatesAreComparedAndWithoutAProfileTheHostIsNotRead(t *testing.T) {
	var reads int
	e := Env{Updates: func(context.Context) (pkgmgr.AutoUpdates, error) {
		reads++
		return pkgmgr.AutoUpdates{Supported: true}, nil
	},
		SetUpUpdates: func(context.Context, pkgmgr.AutoUpdates) (Step, error) { return Step{Action: "demo.setup"}, nil }}
	if d := CompareWanted(context.Background(), Effective{}, e); len(d) != 0 || reads != 0 {
		t.Fatalf("without a profile: %+v, %d reads", d, reads)
	}
	eff, err := Merge(map[Layer][]byte{LayerBase: []byte("format: 1\nupdates: {automatic: true}\n")})
	if err != nil {
		t.Fatal(err)
	}
	d := CompareWanted(context.Background(), eff, e)
	if len(d) != 1 || d[0].Status != StatusDiffers || d[0].Message != UpdatesOff || len(d[0].Steps) != 1 {
		t.Fatalf("%+v", d)
	}
	e.SetUpUpdates = nil
	if d = CompareWanted(context.Background(), eff, e); d[0].Status != StatusDiffers || len(d[0].Steps) != 0 {
		t.Fatalf("without a schedule: %+v", d)
	}
}
