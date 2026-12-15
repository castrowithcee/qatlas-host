package compose

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

func TestOnlyAResourceAtItsLimitIsABottleneck(t *testing.T) {
	type b = resourcecheck.Bottleneck
	for name, tt := range map[string]struct {
		st   cgroup.Stats
		want []b
	}{
		"idle":              {cgroup.Stats{Pids: 14, PidsMax: 256, Memory: 99, MemoryMax: 100, CPUQuota: true, Periods: 100, Throttled: 9}, nil},
		"no limits":         {cgroup.Stats{Pids: 5000, Memory: 99}, nil},
		"near the pids":     {cgroup.Stats{Pids: 253, PidsMax: 256}, []b{{Kind: resourcecheck.Pids, Used: 253, Limit: 256}}},
		"pids were refused": {cgroup.Stats{Pids: 10, PidsMax: 256, PidsHits: 7}, []b{{Kind: resourcecheck.Pids, Used: 10, Limit: 256, Hits: 7}}},
		"oom kill": {cgroup.Stats{Memory: 50, MemoryMax: 100, OOM: 1, OOMKill: 2, High: 9},
			[]b{{Kind: resourcecheck.Memory, Used: 50, Limit: 100, Hits: 2}}},
		"soft limit": {cgroup.Stats{Memory: 50, High: 9}, []b{{Kind: resourcecheck.MemoryHigh, Used: 50, Hits: 9}}},
		"throttled": {cgroup.Stats{CPUQuota: true, Periods: 100, Throttled: 40, ThrottledMicros: 9e6},
			[]b{{Kind: resourcecheck.CPU, Used: 40, Limit: 100, Hits: 9}}},
	} {
		if got := cgroupBottlenecks(tt.st); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
}

func TestAFailedContainerIsCheckedForItsLimitsAndFullFileSystems(t *testing.T) {
	id := strings.Repeat("ab", 32)
	root := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	state := func(pid string) map[string]string {
		return map[string]string{id: `{"state":"running","exit":0,"oom":false,"restarts":0,"health":"","pid":` + pid + `,"probes":[]}`}
	}
	check := func(pid string, fs map[string]fsUse) *resourcecheck.Check {
		d, _ := newDeployer(&fakeRunner{})
		// docker info answers the folder of the Docker data: diagRunner takes its last argument as the id.
		d.Exec.Runner = &diagRunner{state: state(pid), inspect: map[string]string{"{{.DockerRootDir}}": "/srv/docker\n"}}
		d.Exec.SysRoot = root
		d.Exec.statfs = func(p string) (fsUse, error) {
			if u, ok := fs[p]; ok {
				return u, nil
			}
			return fsUse{}, errors.New("no such file system")
		}
		f, err := d.DiagnoseContainer(context.Background(), id, "/srv/stacks/web")
		if err != nil || f.Resources == nil || f.Resources.Validate() != nil {
			t.Fatalf("finding = %+v, %v", f, err)
		}
		return f.Resources
	}
	if got := check("42", nil); got.Skipped != resourcecheck.SkippedCgroupV1 {
		t.Errorf("version 1: %+v", got)
	}
	write("sys/fs/cgroup/cgroup.controllers", "pids")
	if got := check("0", nil); got.Skipped != resourcecheck.SkippedNotRunning {
		t.Errorf("stopped: %+v", got)
	}
	if got := check("42", nil); got.Skipped != resourcecheck.SkippedUnreadable {
		t.Errorf("unreadable: %+v", got)
	}
	write("proc/42/cgroup", "0::/docker/"+id+"\n")
	write("sys/fs/cgroup/docker/"+id+"/pids.max", "256\n")
	write("sys/fs/cgroup/docker/"+id+"/pids.current", "256\n")
	full := fsUse{ID: [2]int32{1}, Size: 1000, Free: 10, Inodes: 1000, InodesFree: 500}
	got := check("42", map[string]fsUse{"/srv/stacks/web": full, "/srv/docker": full})
	if len(got.Bottlenecks) != 2 || got.Cause() != resourcecheck.Pids || got.Bottlenecks[1] != (resourcecheck.Bottleneck{
		Kind: resourcecheck.Disk, Place: resourcecheck.PlaceStack, Used: 990, Limit: 1000}) {
		t.Errorf("one full file system: %+v", got)
	}
	got = check("42", map[string]fsUse{"/srv/stacks/web": {ID: [2]int32{2}, Size: 1000, Free: 500},
		"/srv/docker": {ID: [2]int32{1}, Size: 1000, Free: 500, Inodes: 1000, InodesFree: 3}})
	if len(got.Bottlenecks) != 2 || got.Bottlenecks[1].Kind != resourcecheck.Inodes || got.Bottlenecks[1].Place != resourcecheck.PlaceDocker {
		t.Errorf("no inodes for Docker: %+v", got)
	}
}
