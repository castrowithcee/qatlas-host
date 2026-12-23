package hostdescription

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// Limits bound the reading, so a source that hangs holds the backup only for a while.
type Limits struct {
	// Value is for one value, Path for the size of one path, Sizes for all sizes together and Total for everything.
	Value, Path, Sizes, Total time.Duration
}

// DefaultLimits leave a package manager on a busy disk enough time and a large file tree a few minutes.
var DefaultLimits = Limits{Value: 30 * time.Second, Path: 2 * time.Minute, Sizes: 5 * time.Minute, Total: 10 * time.Minute}

// Host is where the description is read from. Tests replace its fields.
type Host struct {
	// Root is prepended to every path of the host; empty for the real one.
	Root string
	// Version is the version of qhost, DeployPresent reports whether a deploy service is set up.
	Version       string
	DeployPresent func() bool
	// Metrics is the copy of the history database and Runtime the folder with the copies of the runtime databases; they
	// are only read. Scratch is a private folder for what reading them needs.
	Metrics, Runtime, Scratch string
	// Settings are those of the regular backup, whose paths are measured.
	Settings backuprun.Settings

	// Run runs a program and returns its standard output, with an error that holds its standard error when it fails.
	Run        func(ctx context.Context, name string, args ...string) ([]byte, error)
	Usage      usage.Source
	GPUs       func(ctx context.Context) ([]usage.GPU, error)
	Interfaces func() ([]netshow.Interface, error)
	// KeyOwner owns the key files of the control stations; root for the real host.
	KeyOwner uint32
	Limits   Limits
	Now      func() time.Time
}

// SystemHost is the host this process runs on during a run of the regular backup.
func SystemHost(version string, deployPresent func() bool, s backuprun.Settings) Host {
	return Host{Version: version, DeployPresent: deployPresent, Settings: s,
		Metrics: backuprun.MetricsCopy, Runtime: backuprun.RuntimeCopies, Scratch: backuprun.RunDir,
		Run: runSystem, Usage: usage.NewSource(), GPUs: systemGPUs, Interfaces: netshow.ReadInterfaces,
		Limits: DefaultLimits, Now: time.Now}
}

func runSystem(ctx context.Context, name string, args ...string) ([]byte, error) {
	name, args = selinux.Host{}.KeepDomain(name, args)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		err = fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return out, err
}

func systemGPUs(ctx context.Context) ([]usage.GPU, error) {
	s, err := hostmetrics.New(hostmetrics.Options{})
	if err != nil {
		return nil, err
	}
	snap, err := s.Sample(ctx)
	var u usage.Usage
	u.SetMetrics(snap)
	return u.GPUs, err
}

func (h Host) path(p string) string { return filepath.Join("/", h.Root, p) }

func (h Host) fs() fs.FS { return os.DirFS(h.path("/")) }

func (h Host) packages() pkgmgr.Env { return pkgmgr.Env{Run: h.Run, FS: h.fs(), Now: h.Now} }

func (h Host) firewall() hostfirewall.Env {
	return hostfirewall.Env{FS: h.fs(), Run: h.Run, IsRoot: func() bool { return true }}
}

// Collect reads the description. It always returns one: what cannot be read in time is named in Unavailable.
func (h Host) Collect(ctx context.Context) Description {
	ctx, cancel := context.WithTimeout(ctx, h.Limits.Total)
	defer cancel()
	c := &collector{ctx: ctx, limit: h.Limits.Value, missing: []Unavailable{}}
	d := Description{Format: Format, Created: h.Now().UTC().Truncate(time.Second)}
	h.system(c, &d.System)
	h.hardware(c, &d.Hardware)
	h.software(c, &d.Software)
	h.access(c, &d.Access)
	h.network(c, &d.Network)
	h.qhost(c, &d.Qhost)
	cores := 0
	if d.Hardware.CPU != nil {
		cores = d.Hardware.CPU.Cores
	}
	h.history(c, &d.Needs, cores)
	// The sizes take the longest, so they come last and cost no other value.
	h.sizes(c, &d.Needs)
	d.Unavailable = c.missing
	return d
}

// collector reads the values one after the other and keeps the names of those that are missing.
type collector struct {
	ctx     context.Context
	limit   time.Duration
	missing []Unavailable
}

func (c *collector) lost(name, reason string) {
	c.missing = append(c.missing, Unavailable{Name: name, Reason: reason})
}

// within returns a collector for values that share ctx and take at most limit each; add its missing to c afterwards.
func (c *collector) within(ctx context.Context, limit time.Duration) *collector {
	return &collector{ctx: ctx, limit: limit}
}

var errPanic = errors.New("reading the value panicked")

// value reads one value within the limit of c. A read that hangs is left behind in its goroutine, so read returns what
// it found and touches nothing else. On an error the zero value comes back and the name is kept as missing.
func value[T any](c *collector, name string, read func(context.Context) (T, error)) (T, bool) {
	ctx, cancel := context.WithTimeout(c.ctx, c.limit)
	defer cancel()
	type answer struct {
		v   T
		err error
	}
	done := make(chan answer, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- answer{err: errPanic}
			}
		}()
		v, err := read(ctx)
		done <- answer{v, err}
	}()
	var a answer
	select {
	case a = <-done:
	case <-ctx.Done():
		a.err = ctx.Err()
	}
	if a.err == nil {
		return a.v, true
	}
	c.lost(name, reason(ctx, a.err))
	var none T
	return none, false
}

func reason(ctx context.Context, err error) string {
	switch {
	case ctx.Err() != nil, errors.Is(err, context.DeadlineExceeded):
		return ReasonTimeout
	case errors.Is(err, fs.ErrPermission):
		return ReasonDenied
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, exec.ErrNotFound):
		return ReasonNotFound
	}
	return ReasonFailed
}

// architecture is the name of the architecture as Go and Docker use it.
const architecture = runtime.GOARCH
