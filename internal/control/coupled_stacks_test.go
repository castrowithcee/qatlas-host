package control

import (
	"slices"
	"testing"
	"time"
)

func TestAHostNamesTheEngineOfEachStackAndOnlyAValidOneCounts(t *testing.T) {
	old, future := time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), time.Now().Add(72*time.Hour)
	ok := time.Date(2026, 1, 1, 10, 0, 0, 0, time.FixedZone("x", 3600))
	got := StationStacksResult{Stacks: []StationStack{
		{Name: "web", Engine: "system", State: StationStackFailing, LastRun: &ok},
		{Name: "web", Engine: "system", State: StationStackRunning},
		{Name: "web", Engine: "rootless:alice", State: StationStackFailing, LastRun: &old},
		{Name: "db", Engine: "rootless:Alice", State: StationStackRunning},
		{Name: "db", Engine: "rootless:", State: StationStackRunning},
		{Name: "db", Engine: "", State: StationStackRunning},
		{Name: "db", Engine: "../x", State: StationStackRunning},
		{Name: "app", Engine: "system", State: StationStackRunning, LastRun: &future},
	}}.CheckedHost()
	var seen []string
	for _, s := range got.Stacks {
		seen = append(seen, s.Engine+" "+s.Name)
	}
	if !slices.Equal(seen, []string{"system app", "rootless:alice web", "system web"}) || got.Failing() != 2 {
		t.Fatalf("stacks %v, failing %d", seen, got.Failing())
	}
	if got.Stacks[0].LastRun != nil || got.Stacks[1].LastRun != nil || got.Stacks[2].LastRun == nil || got.Stacks[2].LastRun.Location() != time.UTC {
		t.Errorf("times: %+v", got.Stacks)
	}
}

func TestTheListsOfProposalsMergeNewestFirst(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	got := ControlProposalsResult{
		StationProposalsResult: StationProposalsResult{Proposals: []StationProposal{{ID: "h-1", Action: "packages.upgrade", Submitted: at}, {ID: "h-3", Action: "recipe.install", Args: []string{"restic"}, Submitted: at.Add(2 * time.Hour)}}},
		StackProposals:         []StationStackProposal{{ID: "p-2", Action: StackActionUpdate, Stack: "web", Engine: "rootless:alice", Submitted: at.Add(time.Hour)}},
	}.Merged()
	if len(got) != 3 || got[0].ID != "h-3" || got[1].ID != "p-2" || got[2].ID != "h-1" {
		t.Fatalf("merged %+v", got)
	}
	if p := got[1]; p.Action != "stack.update" || p.Engine != "rootless:alice" || p.Stack != "web" || len(p.Args) != 0 {
		t.Errorf("stack proposal %+v", p)
	}
}
