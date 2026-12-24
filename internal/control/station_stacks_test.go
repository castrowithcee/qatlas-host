package control

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheChannelsOfTheDeployServicesLieApartByRoleAndEngine(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range StationAccounts() {
		for engine, user := range map[string]string{EngineSystem: "root", "rootless:alice": "alice", "rootless:system": "system"} {
			ep, ok := a.DeployEndpoint(engine)
			if !ok || ep.Group != a.User || ep.ServiceUser != user || seen[ep.Dir] || !strings.HasPrefix(ep.Dir, a.DeployDir()+"/") {
				t.Fatalf("%s %s: %+v, %v", a.Role, engine, ep, ok)
			}
			seen[ep.Dir] = true
			if back, ok := StationEngineOf(strings.TrimPrefix(ep.Dir, a.DeployDir()+"/")); !ok || back != engine {
				t.Fatalf("%s is the folder of %q, %v", ep.Dir, back, ok)
			}
		}
		for _, engine := range []string{"", "rootless:", "rootless:../x", "alice", "rootless:Alice"} {
			if ep, ok := a.DeployEndpoint(engine); ok {
				t.Errorf("%q has the channel %+v", engine, ep)
			}
		}
	}
	for _, name := range []string{"", "rootless-", "rootless-..", "alice", "rootless-Alice"} {
		if e, ok := StationEngineOf(name); ok {
			t.Errorf("folder %q is the engine %q", name, e)
		}
	}
}

func TestOnlyValuesOfTheirFormPassACheckedAnswer(t *testing.T) {
	versions := func(v ...string) (out []StationStackVersion) {
		for _, s := range v {
			out = append(out, StationStackVersion{Variable: "APP_VERSION", Version: s, Update: s})
		}
		return out
	}
	good := []string{"1.2.3", "v1.2.3-alpine", "16", "16-alpine", "v3.2", "version-v26.09.1"}
	bad := []string{"", "latest", "/srv/data", "registry.example.test/app:1.2.3", "10.0.0.1", "1.2.3 4", "sha256:abc", "7f3a9c1", strings.Repeat("1", 80)}
	in := StationStacksResult{Stacks: []StationStack{
		{Name: "web", Engine: "system", State: StationStackRunning, LastResult: "rolled-back", Versions: versions(good[:4]...)},
		{Name: "more", State: StationStackRunning, LastResult: "failed: /srv/data", Versions: versions(good[4:]...)},
		{Name: "odd", State: StationStackFailing, Versions: versions(bad...)},
		{Name: "var", State: StationStackPaused, Versions: []StationStackVersion{{Variable: "A B", Version: "1.2.3"}, {Variable: "OK", Version: "1.2.3", Update: "latest"}}},
		{Name: "../etc", State: StationStackRunning}, {Name: "state", State: "on fire"},
	}}
	got := in.Checked("rootless:alice")
	var names []string
	for _, s := range got.Stacks {
		names = append(names, s.Name)
		if s.Engine != "rootless:alice" {
			t.Errorf("%s names the engine %q", s.Name, s.Engine)
		}
	}
	if !slices.Equal(names, []string{"more", "odd", "var", "web"}) {
		t.Fatalf("stacks %v", names)
	}
	if n := len(got.Stacks[0].Versions) + len(got.Stacks[3].Versions); n != len(good) || got.Stacks[0].LastResult != "" || got.Stacks[3].LastResult != "rolled-back" {
		t.Errorf("good values: %+v", got.Stacks)
	}
	if v := got.Stacks[1].Versions; len(v) != 0 {
		t.Errorf("bad versions passed: %+v", v)
	}
	if v := got.Stacks[2].Versions; len(v) != 1 || v[0] != (StationStackVersion{Variable: "OK", Version: "1.2.3"}) {
		t.Errorf("versions: %+v", v)
	}
}

func TestAnAnswerKeepsItsLimitAndSaysSo(t *testing.T) {
	var a, b StationStacksResult
	for i := range MaxStationStacks {
		a.Stacks = append(a.Stacks, StationStack{Name: fmt.Sprintf("a%03d", i), State: StationStackRunning})
	}
	b.Stacks = []StationStack{{Name: "a000", State: StationStackRunning}}
	got := a.Checked(EngineSystem)
	if len(got.Stacks) != MaxStationStacks || got.More {
		t.Fatalf("%d stacks, more %v", len(got.Stacks), got.More)
	}
	got = got.Join(b.Checked("rootless:alice"))
	if len(got.Stacks) != MaxStationStacks || !got.More || got.Stacks[0].Engine != "rootless:alice" || got.Stacks[1].Engine != EngineSystem {
		t.Fatalf("%d stacks, more %v, first %+v", len(got.Stacks), got.More, got.Stacks[:2])
	}
}

func TestAThousandStacksOfTheUsualSizeFitTheAnswerOfAHost(t *testing.T) {
	list := func(versions int) StationStacksResult {
		var r StationStacksResult
		for i := range MaxStationStacks {
			s := StationStack{Name: fmt.Sprintf("%s-%04d", strings.Repeat("a", 50), i), State: StationStackRunning}
			for v := range versions {
				s.Versions = append(s.Versions, StationStackVersion{Variable: fmt.Sprintf("%s_%d", strings.Repeat("V", 60), v), Version: "1.2.3", Update: "1.3.0"})
			}
			r.Stacks = append(r.Stacks, s)
		}
		return r.Checked(EngineSystem)
	}
	if got := list(2); len(got.Stacks) < 1000 {
		t.Errorf("%d stacks with two versions each", len(got.Stacks))
	}
	got := list(MaxStationStackVersions)
	b, err := json.Marshal(got)
	if err != nil || len(b) > MaxResponseBytes || !got.More || len(got.Stacks) == 0 {
		t.Errorf("%d stacks in %d bytes, more %v, %v", len(got.Stacks), len(b), got.More, err)
	}
}

func TestARequestHasRoomForTheNamesOfAThousandStacks(t *testing.T) {
	a := UpdateRunArgs{}
	for i := range 1000 {
		a.Stacks = append(a.Stacks, fmt.Sprintf("%s-%04d", strings.Repeat("s", 58), i))
	}
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteFrame(io.Discard, Request{V: Version, Command: UpdateRunCommand, Args: b}, MaxRequestBytes); err != nil {
		t.Error(err)
	}
}

func TestOnlyProposalsOfTheirFormPassACheckedAnswer(t *testing.T) {
	good := StationStackProposal{ID: "p-0123456789abcdef", State: ProposalRejected, Stack: "web", Action: StackActionUpdate,
		Reason: "why\x1b[31m", Message: "no\nthanks"}
	bad := []StationStackProposal{good, good, good, good}
	bad[0].ID, bad[1].State, bad[2].Stack, bad[3].Action = "x", "done", "../web", "stop"
	got := StationStackProposalsResult{Proposals: append(bad, good)}.Checked("rootless:alice")
	if len(got.Proposals) != 1 || got.Proposals[0].Engine != "rootless:alice" || got.Proposals[0].Reason != "why [31m" || got.Proposals[0].Message != "no thanks" {
		t.Fatalf("%+v", got)
	}
	applied := good
	applied.State = ProposalFailed
	if p, ok := applied.Checked("system"); !ok || p.Message != "" {
		t.Errorf("a failed proposal holds %q", p.Message)
	}
}

func TestTheListOfProposalsIsBoundedByItsSize(t *testing.T) {
	var all StationStackProposalsResult
	for i := range 3000 {
		all.Proposals = append(all.Proposals, StationStackProposal{ID: fmt.Sprintf("p-%016x", i), State: ProposalOpen, Stack: "web", Action: StackActionRestart,
			Reason: strings.Repeat("a", ProposalMaxReasonChars), Submitted: time.Unix(int64(i), 0)})
	}
	got := all.Bounded()
	raw, _ := json.Marshal(got)
	if !got.More || len(raw) > MaxResponseBytes || got.Proposals[0].ID != fmt.Sprintf("p-%016x", 2999) {
		t.Fatalf("more %v, %d bytes, first %s", got.More, len(raw), got.Proposals[0].ID)
	}
}
