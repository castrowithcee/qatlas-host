package control

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const exampleNumber = "0123456789abcdef0123456789abcdef"

func TestAnOrderForAStackNamesOneActionAndNothingMore(t *testing.T) {
	for _, o := range []StackOrder{
		{Action: GrantActionStackRestart, Engine: EngineSystem, Stack: "web"},
		{Action: GrantActionContainerRestart, Engine: "rootless:alice", Stack: "web", Container: "web-app-1"},
		{Action: GrantActionUpdateCheck, Engine: EngineSystem, Stack: "web"}, {Action: GrantActionUpdateRun, Engine: EngineSystem, Stack: "web"},
	} {
		if got, ok := StackOrderOf(o.Action, o.Args()); !ok || got != o {
			t.Errorf("%+v read as %+v, %v", o, got, ok)
		}
	}
	for name, args := range map[string][]string{
		GrantActionStackRestart:                {EngineSystem, "web", "web-app-1"},
		GrantActionUpdateRun:                   {EngineSystem, "web", "2.0.0"},
		GrantActionUpdateCheck:                 {EngineSystem, "web", ""},
		GrantActionContainerRestart:            {EngineSystem, "web"},
		"stack.stop":                           {EngineSystem, "web"},
		GrantActionStackRestart + " ":          {EngineSystem, "web"},
		GrantActionContainerRestart + ".extra": {EngineSystem, "web", "a", "b"},
	} {
		if o, ok := StackOrderOf(name, args); ok {
			t.Errorf("%s %v read as %+v", name, args, o)
		}
	}
	for _, o := range []StackOrder{
		{Action: GrantActionStackRestart, Engine: "", Stack: "web"}, {Action: GrantActionStackRestart, Engine: "rootless:", Stack: "web"},
		{Action: GrantActionStackRestart, Engine: EngineSystem, Stack: "../web"}, {Action: GrantActionStackRestart, Engine: EngineSystem},
		{Action: GrantActionContainerRestart, Engine: EngineSystem, Stack: "web", Container: "-f"},
		{Action: GrantActionContainerRestart, Engine: EngineSystem, Stack: "web", Container: "a/b"},
	} {
		if o.Valid() {
			t.Errorf("%+v is valid", o)
		}
	}
}

func TestTheAnswersAboutOrdersForStacksAreCheckedAndBounded(t *testing.T) {
	r := StationOrderResult{Number: exampleNumber, State: StationOrderFailed, Reason: "/srv/secret", Ports: []string{"80/tcp"}}
	if got, ok := r.Checked(exampleNumber); !ok || got.Reason != "" || got.Ports != nil {
		t.Errorf("%+v, %v", got, ok)
	}
	if _, ok := r.Checked(strings.Repeat("f", 32)); ok {
		t.Error("another order passed")
	}
	r.State = "paused"
	if _, ok := r.Checked(exampleNumber); ok {
		t.Error("an unknown state passed")
	}

	started := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	entry := func(engine, stack string) StationOrder {
		return StationOrder{Number: exampleNumber, Action: GrantActionStackRestart, Args: []string{engine, stack}, State: StationOrderDone, Started: started}
	}
	orders := StationStackOrdersResult{Orders: []StationOrder{entry(EngineSystem, "web"), entry("rootless:alice", "web"), entry(EngineSystem, "/etc")}}
	if got := orders.Checked(EngineSystem); len(got.Orders) != 1 || got.Orders[0].Args[0] != EngineSystem {
		t.Errorf("%+v", got)
	}
	if got := orders.CheckedHost(); len(got.Orders) != 2 {
		t.Errorf("%+v", got)
	}
}

func TestWhatAStationMayRunNamesContainersOnlyWhereItMayRestartThem(t *testing.T) {
	names := []string{"web-app-1", "web-app-1", "bad name"}
	for i := range MaxStationStackContainers + 5 {
		names = append(names, fmt.Sprintf("web-%d", i))
	}
	r := StationStackAllowedResult{Stacks: []StationStackAllowed{
		{Engine: "rootless:alice", Stack: "web", Actions: []string{GrantActionContainerRestart, "stack.stop"}, Containers: names},
		{Stack: "web", Actions: []string{GrantActionStackRestart}},
		{Stack: "app", Actions: []string{GrantActionStackRestart}, Containers: []string{"secret-1"}},
		{Stack: "none"}, {Stack: "../x", Actions: []string{GrantActionStackRestart}},
	}}.Checked(EngineSystem)
	if len(r.Stacks) != 2 || r.Stacks[0].Stack != "app" || r.Stacks[0].Containers != nil {
		t.Fatalf("%+v", r)
	}
	web := r.Stacks[1]
	if web.Engine != EngineSystem || !slices.Equal(web.Actions, []string{GrantActionContainerRestart}) || len(web.Containers) > MaxStationStackContainers ||
		web.Containers[0] != "web-app-1" || slices.Contains(web.Containers, "bad name") {
		t.Errorf("%+v", web)
	}
	many := StationStackAllowedResult{}
	for i := range MaxStationStacks + 1 {
		many.Stacks = append(many.Stacks, StationStackAllowed{Stack: fmt.Sprintf("s-%d", i), Actions: []string{GrantActionUpdateCheck}})
	}
	if got := many.Checked(EngineSystem); len(got.Stacks) != MaxStationStacks || !got.More {
		t.Errorf("%d stacks, more %v", len(got.Stacks), got.More)
	}
}
