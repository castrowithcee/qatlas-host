package compose

import (
	"context"
	"errors"
	"strings"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

const (
	statfsWait = 3 * time.Second
	// throttledShare is the share of the CPU periods with a wait, in percent, from which a CPU limit counts as a
	// bottleneck.
	throttledShare = 10
	// pidsShare is the share of the process limit in use, in percent, from which it counts as reached: a container
	// near it fails as soon as a job or a healthcheck starts more processes.
	pidsShare = 90
	// freeShare is the free share of a file system, in percent, below which it counts as full.
	freeShare = 2
)

// fsUse is the use of one file system; Inodes is 0 where it has no fixed number of them.
type fsUse struct {
	ID                             [2]int32 // zero where the file system has none
	Size, Free, Inodes, InodesFree int64
}

func statfs(path string) (fsUse, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return fsUse{}, err
	}
	bs := int64(st.Bsize)
	// Size without the blocks reserved for root, which no container gets.
	return fsUse{ID: st.Fsid.X__val, Size: int64(st.Blocks-st.Bfree+st.Bavail) * bs, Free: int64(st.Bavail) * bs,
		Inodes: int64(st.Files), InodesFree: int64(st.Ffree)}, nil
}

// resources looks for a bottleneck of a failed container: its cgroup while it runs, and the file systems of the
// stack folder and of the Docker data.
func (x *Executor) resources(ctx context.Context, pid int, id, stackDir string) *resourcecheck.Check {
	out := &resourcecheck.Check{}
	cg := cgroup.Reader{Root: x.SysRoot}
	st, err := cg.Read(pid, id)
	switch {
	case errors.Is(err, cgroup.ErrV1):
		out.Skipped = resourcecheck.SkippedCgroupV1
	case pid <= 0:
		out.Skipped = resourcecheck.SkippedNotRunning
	case err != nil:
		out.Skipped = resourcecheck.SkippedUnreadable
	default:
		out.Bottlenecks = cgroupBottlenecks(st)
	}
	out.Bottlenecks = append(out.Bottlenecks, x.diskBottlenecks(ctx, stackDir)...)
	return out
}

func cgroupBottlenecks(s cgroup.Stats) []resourcecheck.Bottleneck {
	var out []resourcecheck.Bottleneck
	if s.PidsMax > 0 && (s.PidsHits > 0 || s.Pids*100 >= s.PidsMax*pidsShare) {
		out = append(out, resourcecheck.Bottleneck{Kind: resourcecheck.Pids, Used: s.Pids, Limit: s.PidsMax, Hits: s.PidsHits})
	}
	switch {
	case s.OOM > 0 || s.OOMKill > 0:
		out = append(out, resourcecheck.Bottleneck{Kind: resourcecheck.Memory, Used: s.Memory, Limit: s.MemoryMax, Hits: max(s.OOM, s.OOMKill)})
	case s.High > 0:
		out = append(out, resourcecheck.Bottleneck{Kind: resourcecheck.MemoryHigh, Used: s.Memory, Limit: s.MemoryMax, Hits: s.High})
	}
	if s.CPUQuota && s.Throttled > 0 && s.Throttled*100 >= s.Periods*throttledShare {
		out = append(out, resourcecheck.Bottleneck{Kind: resourcecheck.CPU, Used: s.Throttled, Limit: s.Periods, Hits: s.ThrottledMicros / 1e6})
	}
	return out
}

// diskBottlenecks checks the file systems of the stack folder and of the Docker data, once when they are the same.
func (x *Executor) diskBottlenecks(ctx context.Context, stackDir string) []resourcecheck.Bottleneck {
	root := ""
	cmd := Command{Name: dockerProgram, Args: []string{"info", "--format", "{{.DockerRootDir}}"}, Env: x.Env, MaxOutput: 4 << 10}
	if res, err := x.Do(ctx, quietLog{}, cmd, diagnoseCall, "docker info"); err == nil {
		root = strings.TrimSpace(string(res.Output))
	}
	var out []resourcecheck.Bottleneck
	seen := map[[2]int32]bool{}
	for _, p := range []struct{ place, path string }{{resourcecheck.PlaceStack, stackDir}, {resourcecheck.PlaceDocker, root}} {
		if !strings.HasPrefix(p.path, "/") {
			continue
		}
		u, err := x.fileSystem(ctx, p.path)
		if err != nil || (u.ID != [2]int32{} && seen[u.ID]) {
			continue
		}
		seen[u.ID] = true
		if u.Size > 0 && u.Free*100 < u.Size*freeShare {
			out = append(out, resourcecheck.Bottleneck{Kind: resourcecheck.Disk, Place: p.place, Used: u.Size - u.Free, Limit: u.Size})
		}
		if u.Inodes > 0 && u.InodesFree*100 < u.Inodes*freeShare {
			out = append(out, resourcecheck.Bottleneck{Kind: resourcecheck.Inodes, Place: p.place, Used: u.Inodes - u.InodesFree, Limit: u.Inodes})
		}
	}
	return out
}

// fileSystem reads the file system of path with a time limit: a mount whose server is gone never answers.
func (x *Executor) fileSystem(ctx context.Context, path string) (fsUse, error) {
	read := x.statfs
	if read == nil {
		read = statfs
	}
	type answer struct {
		u   fsUse
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		u, err := read(path)
		ch <- answer{u, err}
	}()
	ctx, cancel := context.WithTimeout(ctx, statfsWait)
	defer cancel()
	select {
	case a := <-ch:
		return a.u, a.err
	case <-ctx.Done():
		return fsUse{}, ctx.Err()
	}
}
