package cgroup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var id = strings.Repeat("ab12", 16)

// tree writes the files below a new root.
func tree(t *testing.T, files map[string]string) Reader {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Reader{Root: root}
}

func TestCountersAreReadForEveryDriverAndRootless(t *testing.T) {
	for name, tt := range map[string]struct{ proc, dir string }{
		"systemd":         {"/system.slice/docker-" + id + ".scope", "/system.slice/docker-" + id + ".scope"},
		"cgroupfs":        {"/docker/" + id, "/docker/" + id},
		"rootless":        {"/user.slice/user-1000.slice/user@.service/user.slice/docker-" + id + ".scope", "/user.slice/user-1000.slice/user@.service/user.slice/docker-" + id + ".scope"},
		"nested manager":  {"/system.slice/docker-" + id + ".scope/init.scope", "/system.slice/docker-" + id + ".scope"},
		"cgroupfs nested": {"/docker/" + id + "/app", "/docker/" + id},
	} {
		t.Run(name, func(t *testing.T) {
			d := "sys/fs/cgroup" + tt.dir + "/"
			r := tree(t, map[string]string{
				"sys/fs/cgroup/cgroup.controllers": "cpu memory pids\n", "proc/42/cgroup": "0::" + tt.proc + "\n",
				d + "pids.current": "253\n", d + "pids.max": "256\n", d + "pids.events": "max 12\n",
				d + "memory.current": "1000\n", d + "memory.max": "2000\n", d + "memory.events": "low 0\nhigh 3\nmax 4\noom 2\noom_kill 1\n",
				d + "cpu.max": "50000 100000\n", d + "memory.stat": "anon 1\ninactive_file 300\n", d + "cpu.stat": "usage_usec 5\nnr_periods 100\nnr_throttled 40\nthrottled_usec 900\n",
			})
			got, err := r.Read(42, id)
			want := Stats{Pids: 253, PidsMax: 256, PidsHits: 12, Memory: 1000, MemoryMax: 2000, OOM: 2, OOMKill: 1, High: 3,
				CPUQuota: true, Periods: 100, Throttled: 40, ThrottledMicros: 900,
				CPUMicros: 5, MemoryNoCache: 700, CPULimitMilli: 500}
			if err != nil || got != want {
				t.Fatalf("stats = %+v, %v", got, err)
			}
		})
	}
}

func TestNoLimitIsZeroAndAMissingControllerIsNoError(t *testing.T) {
	d := "sys/fs/cgroup/docker/" + id + "/"
	r := tree(t, map[string]string{"sys/fs/cgroup/cgroup.controllers": "", "proc/42/cgroup": "0::/docker/" + id + "\n",
		d + "pids.current": "3\n", d + "pids.max": "max\n", d + "cpu.max": "max 100000\n"})
	if got, err := r.Read(42, id); err != nil || got != (Stats{Pids: 3}) {
		t.Fatalf("stats = %+v, %v", got, err)
	}
}

func TestVersion1AndForeignProcessesAreRefused(t *testing.T) {
	v1 := tree(t, map[string]string{"proc/42/cgroup": "5:memory:/docker/" + id + "\n0::/docker/" + id + "\n", "sys/fs/cgroup/memory/tasks": ""})
	if _, err := v1.Read(42, id); !errors.Is(err, ErrV1) {
		t.Fatalf("version 1: %v", err)
	}
	for name, proc := range map[string]string{"other process": "0::/system.slice/ssh.service\n", "outside": "0::/../docker/" + id + "\n",
		"none": "\n", "no files": "0::/docker/" + id + "\n"} {
		r := tree(t, map[string]string{"sys/fs/cgroup/cgroup.controllers": "", "proc/42/cgroup": proc})
		if got, err := r.Read(42, id); err == nil || errors.Is(err, ErrV1) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if _, err := tree(t, map[string]string{"sys/fs/cgroup/cgroup.controllers": ""}).Read(0, id); err == nil {
		t.Error("a container without a process was read")
	}
}

func TestMemoryWithoutCacheNeverGoesNegative(t *testing.T) {
	d := "sys/fs/cgroup/docker/" + id + "/"
	r := tree(t, map[string]string{"sys/fs/cgroup/cgroup.controllers": "", "proc/42/cgroup": "0::/docker/" + id + "\n",
		d + "memory.current": "100\n", d + "memory.stat": "inactive_file 500\n"})
	if got, err := r.Read(42, id); err != nil || got.MemoryNoCache != 0 || got.Memory != 100 {
		t.Fatalf("stats = %+v, %v", got, err)
	}
}
