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

func TestNoEngineHidesTheOrdersOfAnother(t *testing.T) {
	now := time.Now()
	list := func(engine string, n int, started func(i int) time.Time) StationStackOrdersResult {
		var r StationStackOrdersResult
		for i := range n {
			r.Orders = append(r.Orders, StationOrder{Number: fmt.Sprintf("%032x", i), Action: GrantActionStackRestart, Args: []string{engine, "web"},
				State: StationOrderDone, Started: started(i)})
		}
		return r.Checked(engine)
	}
	future := list("rootless:mallory", StationMaxOrders, func(i int) time.Time { return now.Add(time.Hour) })
	if future.Orders[0].Started.After(now) || future.More {
		t.Fatalf("%+v", future)
	}
	for name, noise := range map[string]StationStackOrdersResult{"future": future,
		"now": list("rootless:mallory", StationMaxOrders, func(int) time.Time { return time.Now() })} {
		got := StationStackOrdersResult{Orders: []StationOrder{}}.Join(noise).
			Join(list(EngineSystem, 3, func(i int) time.Time { return now.Add(-time.Duration(i+1) * time.Hour) })).
			Join(list("rootless:alice", 1, func(int) time.Time { return now.Add(-24 * time.Hour) })).CheckedHost()
		seen := map[string]int{}
		for i, o := range got.Orders {
			seen[o.Args[0]]++
			if i > 0 && o.Started.After(got.Orders[i-1].Started) {
				t.Errorf("%s: order %d is not in its place", name, i)
			}
		}
		if len(got.Orders) != StationMaxOrders || !got.More || seen[EngineSystem] != 3 || seen["rootless:alice"] != 1 {
			t.Errorf("%s: %v of %d, more %v", name, seen, len(got.Orders), got.More)
		}
	}
}

func TestNoEngineHidesTheStacksOfAnother(t *testing.T) {
	stacks := func(engine, prefix string, n int) StationStackAllowedResult {
		var r StationStackAllowedResult
		for i := range n {
			r.Stacks = append(r.Stacks, StationStackAllowed{Stack: fmt.Sprintf("%s%d", prefix, i), Actions: []string{GrantActionStackRestart}})
		}
		return r.Checked(engine)
	}
	may := stacks("rootless:mallory", "a", MaxStationStacks).Join(stacks(EngineSystem, "web", 2))
	if len(may.Stacks) != MaxStationStacks || !may.More || may.Stacks[MaxStationStacks-1].Engine != EngineSystem || may.Stacks[MaxStationStacks-2].Engine != EngineSystem {
		t.Errorf("%d stacks, more %v, last %+v", len(may.Stacks), may.More, may.Stacks[len(may.Stacks)-1])
	}
}
