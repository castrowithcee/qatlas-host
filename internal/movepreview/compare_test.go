package movepreview

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

const gib = 1 << 30

func stack(name string, memory uint64, port int) control.ControlMoveStackView {
	return control.ControlMoveStackView{ControlMoveStack: control.ControlMoveStack{Stack: name, SourceEngine: "system", TargetEngine: "system"},
		Data: &control.StationMoveStack{Name: name, PortsComplete: true, Ports: []control.StationMovePort{{Protocol: "tcp", From: port, To: port}},
			Load: &control.StationMoveLoad{MemoryBytes: memory, CPUCores: 0.5, Days: 7},
			Size: &control.StationMoveSize{DataBytes: gib, VolumeBytes: gib, ImageBytes: gib}}}
}

// target has memory GiB of memory, two cores, 100 GiB free and port 22 in use.
func target(memory uint64) Target {
	free := uint64(100 * gib)
	load := &control.HostUsageResult{Cores: 2, Memory: &usage.Memory{TotalBytes: memory * gib, UsedBytes: gib}}
	return Target{Usage: load, Stacks: &control.StationStacksResult{}, Engines: map[string]*control.StationMoveHost{"system": {FolderFreeBytes: &free, DataFreeBytes: &free, SameDisk: true,
		PortsComplete: true, Ports: []control.StationMovePort{{Protocol: "tcp", From: 22, To: 22}}}}}
}

func rules(r Report, level string) (out []string) {
	for _, f := range r.Findings {
		if f.Level == level {
			out = append(out, f.Rule)
		}
	}
	return out
}

func TestASelectionThatFitsASmallerTargetHasNoFinding(t *testing.T) {
	r := Compare([]control.ControlMoveStackView{stack("web", gib, 80), stack("blog", gib, 81)}, target(8))
	if len(r.Findings) != 0 || len(r.Fits) != 6 {
		t.Fatalf("findings %+v, fits %v", r.Findings, r.Fits)
	}
}

func TestASumBeyondTheTargetIsAPossibleConflict(t *testing.T) {
	a, b := stack("web", 3*gib, 80), stack("blog", 3*gib, 81)
	a.Data.Load.CPUCores, a.Data.Size.VolumeBytes = 1.5, 60*gib
	b.Data.Load.CPUCores, b.Data.Size.VolumeBytes = 1.5, 60*gib
	got := rules(Compare([]control.ControlMoveStackView{a, b}, target(6)), control.MoveConflict)
	if !slices.Equal(got, []string{"memory", "cpu", "disk"}) {
		t.Fatalf("conflicts %v", got)
	}
}

func TestPortsClashWithTheTargetAndWithinTheSelection(t *testing.T) {
	got := rules(Compare([]control.ControlMoveStackView{stack("web", gib, 22), stack("blog", gib, 22)}, target(8)), control.MoveConflict)
	if !slices.Equal(got, []string{"ports", "ports-selection", "ports"}) {
		t.Fatalf("conflicts %v", got)
	}
}

func TestANameTheTargetHasInTheSameEngineIsAPossibleConflict(t *testing.T) {
	to := target(8)
	to.Stacks.Stacks = []control.StationStack{{Name: "web", Engine: "system"}, {Name: "blog", Engine: "rootless:bob"}}
	r := Compare([]control.ControlMoveStackView{stack("web", gib, 80), stack("blog", gib, 81)}, to)
	if got := rules(r, control.MoveConflict); !slices.Equal(got, []string{"name-taken"}) || !slices.Equal(r.Findings[0].Values, []string{"web", "system"}) {
		t.Fatalf("conflicts %v, %+v", got, r.Findings)
	}
	to.Stacks.Unanswered = true
	if got := rules(Compare([]control.ControlMoveStackView{stack("web", gib, 80), stack("blog", gib, 81)}, to), control.MoveInfo); !slices.Equal(got, []string{"name-unknown"}) {
		t.Fatalf("info %v", got)
	}
}

func TestMissingValuesAreUnknownAndNeverFit(t *testing.T) {
	bare := control.ControlMoveStackView{ControlMoveStack: control.ControlMoveStack{Stack: "web", SourceEngine: "system", TargetEngine: "system"}}
	r := Compare([]control.ControlMoveStackView{bare}, Target{Engines: map[string]*control.StationMoveHost{}})
	want := []string{"engine-unknown", "name-unknown", "load-unknown", "disk-unknown", "ports-unknown", "ports-target-unknown"}
	if got := rules(r, control.MoveInfo); !slices.Equal(got, want) || len(r.Fits) != 0 {
		t.Fatalf("info %v, fits %v", got, r.Fits)
	}
	r = Compare([]control.ControlMoveStackView{stack("web", gib, 80)}, Target{Engines: map[string]*control.StationMoveHost{"system": {}}})
	want = []string{"name-unknown", "memory-unknown", "cpu-unknown", "disk-free-unknown", "disk-free-unknown", "ports-target-unknown"}
	if got := rules(r, control.MoveInfo); !slices.Equal(got, want) || len(r.Fits) != 1 {
		t.Fatalf("info %v, fits %v", got, r.Fits)
	}
	if got := rules(Compare([]control.ControlMoveStackView{stack("web", gib, 80)}, Target{Engines: map[string]*control.StationMoveHost{"system": nil}}),
		control.MoveConflict); !slices.Equal(got, []string{"engine-missing"}) {
		t.Fatalf("conflicts %v", got)
	}
}

func TestOnlyAHostOfTheRoleProposeAndARecentReleaseIsEligible(t *testing.T) {
	for _, tc := range []struct{ role, version, reason string }{
		{"read", "v1.0.0", control.MoveHostReadOnly},
		{"propose", "v0.11.0", control.MoveHostTooOld},
		{"propose", "v0.12.0-rc.4", control.MoveHostTooOld},
		{"propose", control.StationMovePreviewSince, ""},
		{"propose", "v0.12.0", ""},
		{"propose", "", ""},
		{"propose", "dev", ""},
	} {
		if reason, needs := Eligible(tc.role, tc.version); reason != tc.reason || (reason == control.MoveHostTooOld) != (needs != "") {
			t.Errorf("%s %s: %q %q", tc.role, tc.version, reason, needs)
		}
	}
}
