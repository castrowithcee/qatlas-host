// Package pkgmgr is a view of the software updates of the host behind a replaceable package manager backend.
// It reads without root and changes nothing itself: Commands and AutoSpec only name the command lines and files
// that root runs and writes through the host change framework.
package pkgmgr

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Reasons a package is held back from the updates that can be installed.
const (
	HeldKeptBack = "kept back"
	HeldPhased   = "phased"
)

// Update is one package with a newer version available.
type Update struct {
	Package   string `json:"package"`
	Installed string `json:"installed"`
	Available string `json:"available"`
	// Security is set when the new version comes from a security archive.
	Security bool `json:"security"`
	// Held is set when the package manager keeps the update back. HeldReason then says why.
	Held       bool   `json:"held"`
	HeldReason string `json:"held_reason,omitempty"`
}

// Reboot says whether the host needs a restart to use what is already installed.
type Reboot struct {
	Required bool `json:"required"`
	// Reason is "file" when the system asked for it, "kernel" when a newer kernel is installed than the one running.
	Reason string `json:"reason,omitempty"`
	// Packages are the packages that asked for the restart, when the system names them.
	Packages []string `json:"packages,omitempty"`
}

// Overview is everything the update pages show. Supported is false when the host has no backend; the
// other fields are then empty.
type Overview struct {
	Supported bool `json:"supported"`
	// Backend is the name of the package manager, for example "apt".
	Backend string `json:"backend,omitempty"`
	// Updates are sorted for display: security updates first, held packages last, each group by name.
	Updates []Update `json:"updates"`
	// ListUpdated is when the package list was last refreshed; the zero time means unknown.
	ListUpdated time.Time `json:"list_updated"`
	// ListAge is the age of the package list at the time of reading; 0 when ListUpdated is unknown.
	ListAge time.Duration `json:"list_age"`
	Reboot  Reboot        `json:"reboot"`
}

// Backend reads the state of one package manager. A new package manager is one more Backend in backends.
type Backend interface {
	Name() string
	// PackageName is the form of a package name of this package manager. It never lets a name start with a dash.
	PackageName() *regexp.Regexp
	// Updates returns the packages with a newer version available, in no particular order.
	Updates(ctx context.Context, env Env) ([]Update, error)
	// ListUpdated returns when the package list was refreshed, or the zero time when unknown.
	ListUpdated(env Env) time.Time
	Reboot(env Env) (Reboot, error)
	// AutoSpec says how the backend sets up automatic updates; AutoUpdates reads what is set up. A backend
	// without automatic updates returns the zero AutoSpec.
	AutoSpec() AutoSpec
	AutoUpdates(ctx context.Context, env Env) (AutoUpdates, error)
	// Installed returns the installed version of each named package that is installed; others are missing from
	// the map. Names are validated already.
	Installed(ctx context.Context, env Env, names []string) (map[string]string, error)
	// Commands returns the command lines, as argument lists, that run the operation as root. They must not
	// ask anything and must wait for the lock of the package manager; packages are validated already.
	Commands(op Operation, packages []string) ([][]string, error)
}

// Env is what a backend reads from the host. Tests replace both parts.
type Env struct {
	// Run runs a program without root and returns its standard output.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// FS is the root file system; paths carry no leading slash.
	FS  fs.FS
	Now func() time.Time
}

// SystemEnv reads the real host.
func SystemEnv() Env {
	return Env{Run: runSystem, FS: os.DirFS("/"), Now: time.Now}
}

var systemEnv = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}

func runSystem(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = systemEnv
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// backends are tried in order; each returns nil when the host is not its system. The argument holds the
// ID and ID_LIKE words of os-release.
var backends = []func(osID []string) Backend{
	newApt,
	newDnf,
}

// Detect returns the backend for the host, or nil when none is supported.
func Detect(env Env) Backend {
	ids := osReleaseIDs(env.FS)
	for _, b := range backends {
		if be := b(ids); be != nil {
			return be
		}
	}
	return nil
}

// BackendName is the name of the backend of the host, or empty when there is none.
func BackendName(env Env) string {
	if be := Detect(env); be != nil {
		return be.Name()
	}
	return ""
}

// NoListError says that the package manager has no package list yet for one of its sources, as on a fresh server.
// Which updates are open is unknown until OpRefresh loads it. A package manager names the first such source only.
type NoListError struct{ Source string }

func (e *NoListError) Error() string {
	return "the package list of the source " + e.Source + " is not loaded yet; refresh the list of packages"
}

// Read returns the overview of the host. A host without a backend yields Supported false and no error. With a
// NoListError the overview holds everything but the updates.
func Read(ctx context.Context, env Env) (Overview, error) {
	be := Detect(env)
	if be == nil {
		return Overview{Updates: []Update{}}, nil
	}
	ups, listErr := be.Updates(ctx, env)
	var noList *NoListError
	if listErr != nil && !errors.As(listErr, &noList) {
		return Overview{}, listErr
	}
	reboot, err := be.Reboot(env)
	if err != nil {
		return Overview{}, err
	}
	SortUpdates(ups)
	o := Overview{Supported: true, Backend: be.Name(), Updates: append([]Update{}, ups...), Reboot: reboot, ListUpdated: be.ListUpdated(env)}
	if !o.ListUpdated.IsZero() {
		o.ListAge = max(0, env.Now().Sub(o.ListUpdated))
	}
	return o, listErr
}

// SortUpdates puts security updates first and held packages last, each group ordered by package name.
func SortUpdates(u []Update) {
	rank := func(x Update) int {
		switch {
		case x.Held:
			return 2
		case x.Security:
			return 0
		}
		return 1
	}
	sort.SliceStable(u, func(i, j int) bool {
		if ri, rj := rank(u[i]), rank(u[j]); ri != rj {
			return ri < rj
		}
		return u[i].Package < u[j].Package
	})
}

// osReleaseIDs returns the ID and ID_LIKE words of /etc/os-release, empty when unreadable.
func osReleaseIDs(fsys fs.FS) []string {
	data, err := fs.ReadFile(fsys, "etc/os-release")
	if err != nil {
		return nil
	}
	var ids []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if ok && (k == "ID" || k == "ID_LIKE") {
			ids = append(ids, strings.Fields(strings.ToLower(strings.Trim(v, `"'`)))...)
		}
	}
	return ids
}

// Installed returns the installed version of each named package that is installed, as the backend of the host
// sees it. A host without a backend is ErrUnsupported.
func Installed(ctx context.Context, env Env, names []string) (map[string]string, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	for _, n := range names {
		if err := validName(be.PackageName(), n); err != nil {
			return nil, err
		}
	}
	return be.Installed(ctx, env, names)
}
