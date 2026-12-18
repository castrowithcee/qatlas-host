package hostdescription

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/rootless"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

func (h Host) software(c *collector, s *Software) {
	env := h.packages()
	s.PackageManager = pkgmgr.BackendName(env)
	h.engines(c, s)
	s.Recipes, _ = value(c, "software.recipes", h.recipes)
	s.Sources, _ = value(c, "software.package_sources", func(context.Context) ([]pkgmgr.Source, error) { return pkgmgr.ForeignSources(env) })
	s.Packages, _ = value(c, "software.chosen_packages", func(ctx context.Context) ([]string, error) { return pkgmgr.Manual(ctx, env) })
	s.Units, _ = value(c, "software.own_units", h.units)
	s.CronFiles, _ = value(c, "software.cron_files", h.cronFiles)
}

// rootlessEngine starts the name of the engine of a user, as the deploy services name it; that of the system is
// control.EngineSystem.
const rootlessEngine = "rootless:"

func (h Host) engines(c *collector, s *Software) {
	s.Engines = []Engine{}
	if hostfirewall.DockerBackend(h.fs()) != "" {
		e, _ := value(c, "software.docker_engines."+control.EngineSystem, h.dockerInfo)
		e.ID = control.EngineSystem
		s.Engines = append(s.Engines, e)
	}
	users, ok := value(c, "software.docker_engines.rootless", func(context.Context) ([]rootless.User, error) { return rootless.SetUp(h.path("/etc/passwd")) })
	if !ok {
		return
	}
	for _, u := range users {
		id := rootlessEngine + u.Name
		// The socket of such an engine is open to its user alone, and the step has no right to pass that.
		c.lost("software.docker_engines."+id+".version", ReasonDenied)
		root, _ := value(c, "software.docker_engines."+id+".data_root", func(context.Context) (string, error) { return rootlessDataRoot(u.Home) })
		s.Engines = append(s.Engines, Engine{ID: id, DataRoot: root})
	}
}

// dockerInfo asks the engine of the system at its fixed socket.
func (h Host) dockerInfo(ctx context.Context) (Engine, error) {
	out, err := h.Run(ctx, "docker", "--host", "unix:///run/docker.sock", "info", "--format", "{{.ServerVersion}}\n{{.Driver}}\n{{.DockerRootDir}}")
	if err != nil {
		return Engine{}, err
	}
	f := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(f) != 3 || !word.MatchString(f[0]) || !word.MatchString(f[1]) || !dataRoot.MatchString(f[2]) {
		return Engine{}, errForm
	}
	return Engine{Version: f[0], Driver: f[1], DataRoot: f[2]}, nil
}

var dataRoot = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]{1,511}$`)

// maxUserFile bounds a file of a user that is read.
const maxUserFile = 256 << 10

// rootlessDataRoot is the storage of the rootless engine of the user with that home: the data-root of its
// configuration or the default. The file belongs to the user, so no link in it is followed, and only that key is read.
func rootlessDataRoot(home string) (string, error) {
	def := filepath.Join(home, ".local/share/docker")
	dir, err := nofollow.Open(home, ".config/docker")
	if errors.Is(err, fs.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = dir.Close() }()
	f, err := dir.OpenFile("daemon.json", unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", errForm
	}
	data, err := io.ReadAll(io.LimitReader(f, maxUserFile))
	if err != nil {
		return "", err
	}
	var cfg struct {
		DataRoot string `json:"data-root"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", errForm
	}
	if cfg.DataRoot == "" {
		return def, nil
	}
	return matched(dataRoot, cfg.DataRoot)
}

type packageReader struct{ env pkgmgr.Env }

func (r packageReader) Installed(ctx context.Context, names []string) (map[string]string, error) {
	return pkgmgr.Installed(ctx, r.env, names)
}

// recipes lists the tools of the recipes that are there, also those qhost does not lead. The settings of a recipe stay
// out, since an admin can have typed anything into them.
func (h Host) recipes(ctx context.Context) ([]Recipe, error) {
	data, err := os.ReadFile(h.path(recipe.StatePath))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	st, err := recipe.ParseState(data)
	if err != nil {
		return nil, err
	}
	reg := recipes.Default().For(pkgmgr.BackendName(h.packages()))
	out := []Recipe{}
	for _, name := range reg.Names() {
		r, _ := reg.Get(name)
		d, err := recipe.Detect(ctx, packageReader{h.packages()}, r, st)
		if err != nil {
			return nil, err
		}
		if d.Status != recipe.Missing {
			maps.DeleteFunc(d.Versions, func(_, v string) bool { return !word.MatchString(v) })
			out = append(out, Recipe{Name: name, Status: string(d.Status), Versions: d.Versions})
		}
	}
	return out, nil
}

// unitDirs hold the units an admin puts on the host; packages install theirs elsewhere.
var unitDirs = []string{"/etc/systemd/system", "/usr/local/lib/systemd/system"}

var (
	unitName  = regexp.MustCompile(`^[A-Za-z0-9:_.\\@-]{1,240}\.(service|timer|socket|path|mount|automount|target|slice|swap)$`)
	unitState = regexp.MustCompile(`^[a-z-]{1,40}$`)
)

// units lists the units of the admin, whose files are no links, by name and state. Those of qhost are left out, its
// setup writes them. The files are never opened: a unit can hold a secret.
func (h Host) units(ctx context.Context) ([]Unit, error) {
	boot, err := h.unitStates(ctx, 1, "list-unit-files")
	if err != nil {
		return nil, err
	}
	active, err := h.unitStates(ctx, 2, "list-units", "--all")
	if err != nil {
		return nil, err
	}
	out := []Unit{}
	for _, dir := range unitDirs {
		names, err := h.files(dir)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if unitName.MatchString(name) && !ownunits.Is(name) {
				out = append(out, Unit{Name: name, Boot: boot[name], Active: active[name]})
			}
		}
	}
	return out, nil
}

// unitStates maps each unit to the word in the column of a list of systemctl.
func (h Host) unitStates(ctx context.Context, column int, list ...string) (map[string]string, error) {
	raw, err := h.Run(ctx, "systemctl", append(list, "--plain", "--no-legend", "--no-pager")...)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, l := range strings.Split(string(raw), "\n") {
		if f := strings.Fields(l); len(f) > column && unitState.MatchString(f[column]) {
			out[f[0]] = f[column]
		}
	}
	return out, nil
}

// files lists the names of the regular files in a folder of the host, none when it does not exist.
func (h Host) files(dir string) ([]string, error) {
	entries, err := os.ReadDir(h.path(dir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// cronFiles lists the crontabs of the users, which Debian keeps one folder deeper than the RHEL family, and the files
// of /etc/cron.d. They are never opened.
func (h Host) cronFiles(context.Context) ([]string, error) {
	out := []string{}
	for _, dir := range []string{"/etc/cron.d", "/var/spool/cron", "/var/spool/cron/crontabs"} {
		names, err := h.files(dir)
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			if !strings.HasPrefix(n, ".") {
				out = append(out, dir+"/"+n)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}
