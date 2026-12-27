package profile

import (
	"context"
	"errors"
	"testing"
)

func TestWantedAreasAreComparedAndPlannedOnlyWithAStep(t *testing.T) {
	needs := []AreaNeed{{Area: "deploy", Step: Step{Action: "demo.fix", Args: []string{"deploy"}}}}
	e := Env{Areas: func(context.Context) (AreaPlanner, error) {
		return func([]string) ([]AreaNeed, error) { return needs, nil }, nil
	}}
	eff, err := Merge(map[Layer][]byte{LayerBase: []byte("format: 1\nareas: [deploy]\n")})
	if err != nil {
		t.Fatal(err)
	}
	d := CompareWanted(context.Background(), eff, e)
	if len(d) != 1 || d[0].Status != StatusDiffers || d[0].Message != AreaOff+"deploy" || len(d[0].Steps) != 1 {
		t.Fatalf("an area that is off: %+v", d)
	}
	needs = []AreaNeed{{Area: "deploy", NoDocker: true}}
	if d = CompareWanted(context.Background(), eff, e); d[0].Message != AreaNeedsDocker+"deploy" || len(d[0].Steps) != 0 {
		t.Fatalf("a host without Docker: %+v", d)
	}
	needs = nil
	if d = CompareWanted(context.Background(), eff, e); d[0].Status != StatusFits || len(d[0].Steps) != 0 {
		t.Fatalf("a host that has it on: %+v", d)
	}
	e.Areas = func(context.Context) (AreaPlanner, error) { return nil, errors.New("demo failure") }
	if d = CompareWanted(context.Background(), eff, e); d[0].Status != StatusUnread {
		t.Fatalf("unreadable areas: %+v", d)
	}
}
