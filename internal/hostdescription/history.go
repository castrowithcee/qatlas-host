package hostdescription

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

const (
	// historyPeriod is how far back the load counts.
	historyPeriod = 30 * 24 * time.Hour
	// maxDatabase bounds a database that is read: a rootless engine keeps its own, so its user decides the size.
	maxDatabase = 1 << 30
)

// history fills the load of the host and of each stack from the copies of the databases; cores is the number of cores
// of the host, 0 when it is not known.
func (h Host) history(c *collector, n *Needs, cores int) {
	n.Host, _ = value(c, "needs.host", func(ctx context.Context) (*Load, error) { return h.hostLoad(ctx, cores) })
	files, ok := value(c, "needs.stacks", func(context.Context) ([]string, error) {
		if _, err := os.Stat(h.Runtime); err != nil {
			return nil, err
		}
		return filepath.Glob(h.Runtime + "/*.db")
	})
	if !ok {
		return
	}
	n.Stacks = []StackLoad{}
	for _, f := range files {
		engine, ok := engineOf(strings.TrimSuffix(filepath.Base(f), ".db"))
		if !ok {
			continue
		}
		list, _ := value(c, "needs.stacks."+engine, func(ctx context.Context) ([]StackLoad, error) { return h.stackLoads(ctx, f, engine) })
		n.Stacks = append(n.Stacks, list...)
	}
}

// engineOf names the engine of the deploy service with that state folder.
func engineOf(folder string) (string, bool) {
	if folder == deploysetup.Service {
		return control.EngineSystem, true
	}
	user, ok := strings.CutPrefix(folder, deploysetup.Service+"-")
	if !ok {
		return "", false
	}
	i, err := deploysetup.NewInstance(user)
	return rootlessEngine + i.User(), err == nil
}

// open copies the database at p with its write-ahead log into a folder of its own and calls read with that copy:
// SQLite writes beside a database it opens, and the copy at p goes into the backup as it is.
func (h Host) open(p string, read func(copied string) error) error {
	dir, err := os.MkdirTemp(h.Scratch, "describe-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	copied := filepath.Join(dir, "copy.db")
	if err := copyFile(p, copied); err != nil {
		return err
	}
	if err := copyFile(p+"-wal", copied+"-wal"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return read(copied)
}

func copyFile(from, to string) error {
	in, err := os.OpenFile(from, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if info, err := in.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxDatabase {
		return errForm
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// hostLoad reads the hours of the last 30 days. A host that is younger than an hour has only minutes or raw values.
func (h Host) hostLoad(ctx context.Context, cores int) (load *Load, err error) {
	err = h.open(h.Metrics, func(copied string) error {
		st, err := usagehistory.Open(copied, usagehistory.DefaultConfig())
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		for _, q := range []struct {
			resolution string
			back       time.Duration
		}{{usagehistory.ResolutionHour, historyPeriod}, {usagehistory.ResolutionMinute, 24 * time.Hour}, {usagehistory.ResolutionRaw, 4 * time.Hour}} {
			res, err := st.Read(ctx, h.Now(), usagehistory.Query{From: h.Now().Add(-q.back), Resolution: q.resolution,
				Metrics: []string{"cpu_percent", "memory_used_bytes", "swap_used_bytes"}})
			if err != nil {
				return err
			}
			if load = loadOf(res, cores); load != nil {
				return nil
			}
		}
		return fmt.Errorf("the history is empty: %w", fs.ErrNotExist)
	})
	return load, err
}

// loadOf is nil when the history holds no value.
func loadOf(res usagehistory.Result, cores int) *Load {
	var load *Load
	for _, s := range res.Series {
		if len(s.Points) == 0 {
			continue
		}
		v, since := Values{}, time.Unix(s.Points[0].Time, 0).UTC()
		for _, p := range s.Points {
			v.Typical += p.Mean / float64(len(s.Points))
			v.Peak = max(v.Peak, p.Max)
		}
		if load == nil {
			load = &Load{Since: since, Until: res.To}
		}
		if since.Before(load.Since) {
			load.Since = since
		}
		switch s.Metric {
		case "cpu_percent":
			if cores > 0 {
				load.CPUCores = &Values{inCores(v.Typical * float64(cores)), inCores(v.Peak * float64(cores))}
			}
		case "memory_used_bytes":
			load.MemoryBytes = &Values{whole(v.Typical), whole(v.Peak)}
		case "swap_used_bytes":
			load.SwapBytes = &Values{whole(v.Typical), whole(v.Peak)}
		}
	}
	return load
}

// inCores turns percent of one core into cores.
func inCores(percent float64) float64 { return float64(int64(percent*10+0.5)) / 1000 }

func whole(v float64) float64 { return float64(int64(v + 0.5)) }

func (h Host) stackLoads(ctx context.Context, p, engine string) (out []StackLoad, err error) {
	err = h.open(p, func(copied string) error {
		rt, err := runtimedb.Open(copied)
		if err != nil {
			return err
		}
		defer func() { _ = rt.Close() }()
		from, to := h.Now().Add(-historyPeriod), h.Now()
		all, err := containermetrics.New(rt).Read(ctx, "", from, to)
		if err != nil {
			return err
		}
		containers := map[string][]containermetrics.Summary{}
		for _, s := range all {
			containers[s.Stack] = append(containers[s.Stack], s)
		}
		for _, stack := range slices.Sorted(maps.Keys(containers)) {
			_, total, err := containermetrics.New(rt).ReadStack(ctx, stack, from, to)
			if err != nil {
				return err
			}
			if name, err := plain(stack); err == nil {
				out = append(out, StackLoad{Engine: engine, Stack: name, Load: stackLoad(containers[stack], total, to)})
			}
		}
		return nil
	})
	return out, err
}

// stackLoad takes the peak from the sums of the stack. Its typical value adds the means of the containers, each for its
// share of the time of the one that ran longest.
func stackLoad(containers []containermetrics.Summary, total containermetrics.Total, to time.Time) Load {
	mean := func(of func(containermetrics.Summary) containermetrics.Stat) (float64, bool) {
		sum, longest := 0.0, 0
		for _, c := range containers {
			s := of(c)
			sum += s.Avg * float64(s.Count)
			longest = max(longest, s.Count)
		}
		return sum / float64(cmp.Or(longest, 1)), longest > 0
	}
	l := Load{Since: total.Oldest, Until: to.UTC().Truncate(time.Second)}
	if v, ok := mean(func(s containermetrics.Summary) containermetrics.Stat { return s.CPU }); ok {
		l.CPUCores = &Values{inCores(v), inCores(total.CPU.Max)}
	}
	if v, ok := mean(func(s containermetrics.Summary) containermetrics.Stat { return s.Memory }); ok {
		l.MemoryBytes = &Values{whole(v), whole(total.Memory.Max)}
	}
	return l
}
