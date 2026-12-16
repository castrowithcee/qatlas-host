// Package cgroup reads the resource counters of one container from cgroup v2: the limits that apply, what is
// used and how often a limit was hit. It only reads.
package cgroup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrV1 means the host uses cgroup v1 or the hybrid layout, whose counters this package does not read.
var ErrV1 = errors.New("the host does not use cgroup v2")

// maxFile bounds one read; the files are a few short lines.
const maxFile = 64 << 10

// Stats are the counters of one cgroup. A limit of 0 means none is set.
type Stats struct {
	Pids, PidsMax int64
	// PidsHits counts the processes that could not start because of the limit.
	PidsHits           int64
	Memory, MemoryMax  int64
	OOM, OOMKill, High int64
	// CPUQuota is whether a CPU limit is set. Periods and Throttled count the periods of the limit and those in
	// which the cgroup had to wait, ThrottledMicros the time it waited.
	CPUQuota                            bool
	Periods, Throttled, ThrottledMicros int64
	// CPUMicros is the CPU time used in total. MemoryNoCache is Memory without the inactive page cache, as
	// "docker stats" shows it. CPULimitMilli is the CPU limit in thousandths of a core, 0 without a limit.
	CPUMicros, MemoryNoCache, CPULimitMilli int64
}

// Reader reads below Root, the root of the file system; empty means "/".
type Reader struct{ Root string }

func (r Reader) file(name string) string {
	root := r.Root
	if root == "" {
		root = "/"
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

// Supported returns ErrV1 when the host has no pure cgroup v2 hierarchy.
func (r Reader) Supported() error {
	if _, err := os.Stat(r.file("sys/fs/cgroup/cgroup.controllers")); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ErrV1
		}
		return err
	}
	return nil
}

// Read returns the counters of the container id, whose main process is pid.
func (r Reader) Read(pid int, id string) (Stats, error) {
	if err := r.Supported(); err != nil {
		return Stats{}, err
	}
	if pid <= 0 {
		return Stats{}, errors.New("the container has no process")
	}
	raw, err := r.read(fmt.Sprintf("proc/%d/cgroup", pid))
	if err != nil {
		return Stats{}, err
	}
	dir, err := containerPath(raw, id)
	if err != nil {
		return Stats{}, err
	}
	return r.stats("sys/fs/cgroup" + dir)
}

// containerPath returns the cgroup of the container id from the content of /proc/<pid>/cgroup. Drivers name it
// docker-<id>.scope (systemd) or <id> (cgroupfs); a container may run its process in a cgroup of its own below.
func containerPath(raw, id string) (string, error) {
	for _, line := range strings.Split(raw, "\n") {
		p, ok := strings.CutPrefix(line, "0::")
		if !ok {
			continue
		}
		if !strings.HasPrefix(p, "/") || path.Clean(p) != p || strings.HasPrefix(p, "/..") {
			return "", errors.New("the cgroup of the process is outside of the visible hierarchy")
		}
		parts := strings.Split(p, "/")
		for i, name := range parts {
			if id != "" && strings.Contains(name, id) {
				return strings.Join(parts[:i+1], "/"), nil
			}
		}
		// Another process may have taken the pid since it was read.
		return "", errors.New("the process does not belong to the container")
	}
	return "", errors.New("the process has no cgroup v2")
}

func (r Reader) read(name string) (string, error) {
	f, err := os.Open(r.file(name))
	if err != nil {
		return "", err
	}
	defer f.Close()
	b := make([]byte, maxFile)
	n := 0
	for n < len(b) {
		m, err := f.Read(b[n:])
		n += m
		if err != nil || m == 0 {
			break
		}
	}
	return string(b[:n]), nil
}

// stats reads the files of one cgroup. A controller that is not enabled has no files and leaves its values 0;
// a cgroup without any of them is an error.
func (r Reader) stats(dir string) (Stats, error) {
	var s Stats
	found := false
	get := func(name string) string {
		v, err := r.read(dir + "/" + name)
		found = found || err == nil
		return strings.TrimSpace(v)
	}
	s.Pids, s.PidsMax = number(get("pids.current")), number(get("pids.max"))
	s.PidsHits = keyed(get("pids.events"))["max"]
	s.Memory, s.MemoryMax = number(get("memory.current")), number(get("memory.max"))
	mem := keyed(get("memory.events"))
	s.OOM, s.OOMKill, s.High = mem["oom"], mem["oom_kill"], mem["high"]
	quota, period, _ := strings.Cut(get("cpu.max"), " ")
	s.CPUQuota = number(quota) > 0
	if p := number(period); s.CPUQuota && p > 0 {
		s.CPULimitMilli = number(quota) * 1000 / p
	}
	cpu := keyed(get("cpu.stat"))
	s.CPUMicros = cpu["usage_usec"]
	s.MemoryNoCache = max(s.Memory-keyed(get("memory.stat"))["inactive_file"], 0)
	s.Periods, s.Throttled, s.ThrottledMicros = cpu["nr_periods"], cpu["nr_throttled"], cpu["throttled_usec"]
	if !found {
		return Stats{}, errors.New("the cgroup of the container cannot be read")
	}
	return s, nil
}

// number reads one value; "max", which means no limit, and anything unreadable are 0.
func number(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func keyed(s string) map[string]int64 {
	out := map[string]int64{}
	for _, line := range strings.Split(s, "\n") {
		if k, v, ok := strings.Cut(line, " "); ok {
			out[k] = number(strings.TrimSpace(v))
		}
	}
	return out
}
