package resourcecheck

import (
	"reflect"
	"testing"
)

func TestTheTextNamesBottlenecksAndWhatWasNotChecked(t *testing.T) {
	const open = "Open files cannot be determined."
	for name, tt := range map[string]struct {
		c     *Check
		cause string
		want  []string
	}{
		"none made": {nil, "", nil},
		"all fine":  {&Check{}, "", []string{"No resource of the container is at its limit.", open}},
		"pids and cpu": {&Check{Bottlenecks: []Bottleneck{{Kind: CPU, Used: 40, Limit: 100, Hits: 9}, {Kind: Pids, Used: 253, Limit: 256, Hits: 12}}}, Pids,
			[]string{"CPU limit: the container had to wait in 40% of the time slices, 9 s in total.",
				"Process limit: 253 of 256 in use, 12 could not start since the container started.", open}},
		"version 1 and a full disk": {&Check{Skipped: SkippedCgroupV1, Bottlenecks: []Bottleneck{{Kind: Disk, Place: PlaceDocker, Used: 1 << 30, Limit: 1<<30 + 1<<20}}}, Disk,
			[]string{"Disk full: 1.0 MiB of 1.0 GiB free where Docker keeps its data.",
				"Processes, memory and CPU are not checked: this host uses cgroup v1, and qhost reads only v2.", open}},
		"memory": {&Check{Bottlenecks: []Bottleneck{{Kind: Memory, Used: 3 << 20, Limit: 4 << 20, Hits: 2}}}, Memory,
			[]string{"Memory: 3.0 MiB of 4.0 MiB in use, ran out 2 times since the container started.", open}},
	} {
		if got := tt.c.Lines(); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
		if got := tt.c.Cause(); got != tt.cause || (got != "" && Note(got) == "") || tt.c.Validate() != nil {
			t.Errorf("%s: cause %q, want %q", name, got, tt.cause)
		}
	}
}

func TestAForeignCheckIsRefused(t *testing.T) {
	for name, c := range map[string]Check{
		"kind":     {Bottlenecks: []Bottleneck{{Kind: "anything"}}},
		"place":    {Bottlenecks: []Bottleneck{{Kind: Disk, Place: "anywhere"}}},
		"negative": {Bottlenecks: []Bottleneck{{Kind: Pids, Used: -1}}},
		"skipped":  {Skipped: "why not"},
		"many":     {Bottlenecks: make([]Bottleneck, 100)},
	} {
		if c.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
