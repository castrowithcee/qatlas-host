package routefound

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// proxy is a Traefik of this host as far as it can be read: the one of qhost from the files of its stack, another one
// from its arguments or its configuration file. The files are read with the rights of the person who asks.
type proxy struct {
	name, engine string
	own          bool
	running      bool
	static       static
	networks     []string
	hostNetwork  bool
	// newest says its rules have the syntax of version 3.
	newest bool
	// unread says that its configuration could not be read, entryNames the entry points known all the same.
	unread     bool
	entryNames []string
	// outdated says it runs without the socket of the labels that its files name; stale that its configuration is newer
	// than the container.
	outdated, stale bool
	// files are its routes from files, moreRoutes says that there are others which could not be read.
	files      definition
	moreRoutes bool
}

var errUnread = errors.New("cannot be read")

// ownProxy reads the Traefik that qhost installed; nil when there is none. d is its running container, if any.
func ownProxy(d *control.ContainerDetail) *proxy {
	dir := recipe.StackDir(recipe.TraefikRecipeName)
	if data, err := routes.ReadFile(filepath.Join(dir, "compose.yaml")); err == nil && data == nil {
		return nil
	}
	p := &proxy{own: true, newest: true, engine: control.EngineSystem, name: recipe.TraefikRecipeName}
	if d != nil {
		p.container(*d)
	}
	p.configFile(filepath.Join(dir, "traefik.yml"), d)
	p.routeFiles(filepath.Join(dir, "dynamic"))
	if on, err := routes.LabelsOn(dir); err == nil && !on {
		p.static.docker = false
	}
	p.outdated = d != nil && !slices.ContainsFunc(d.Mounts, func(m control.ContainerMount) bool { return m.Destination == routes.LabelsSocketDir })
	return p
}

// isOwnProxy says the container is the Traefik that qhost installed.
func isOwnProxy(d control.ContainerDetail) bool {
	return d.Labels["com.docker.compose.project.working_dir"] == recipe.StackDir(recipe.TraefikRecipeName) &&
		d.Labels[serviceLabel] == recipe.TraefikRecipeName && engineOf(d.Engine) == control.EngineSystem
}

func engineOf(engine string) string {
	if engine == "" {
		return control.EngineSystem
	}
	return engine
}

func (p *proxy) container(d control.ContainerDetail) {
	p.name, p.engine, p.running = d.Name, engineOf(d.Engine), true
	for _, n := range d.Networks {
		p.networks = append(p.networks, n.Name)
		p.hostNetwork = p.hostNetwork || n.Name == "host"
	}
}

var versionThree = regexp.MustCompile(`:v?3(\.\d+)*(-[a-z0-9.]+)?(@|$)`)

// otherProxy reads a Traefik that qhost did not install.
func otherProxy(d control.ContainerDetail) *proxy {
	p := &proxy{newest: versionThree.MatchString(d.Image)}
	p.container(d)
	if d.Traefik == nil || d.Traefik.Other {
		p.unread = true
		return p
	}
	args := argEntries(d.Traefik.Args)
	file, err := configPath(d, args)
	switch {
	case err != nil:
		p.unread = true
	case file != "":
		p.configFile(file, &d)
	case len(args) > 0:
		p.static = readStatic(args)
	case slices.ContainsFunc(d.EnvNames, func(n string) bool { return strings.HasPrefix(n, "TRAEFIK_") }):
		p.unread, p.entryNames = true, envEntryPoints(d.EnvNames)
	}
	if p.unread {
		return p
	}
	p.unread = p.static.docker && !p.readsEngine(d)
	for _, inside := range []string{p.static.fileDir, p.static.fileName} {
		if inside == "" {
			continue
		}
		if dir, ok := hostPath(d.Mounts, inside); ok {
			p.routeFiles(dir)
		} else {
			p.moreRoutes = true
		}
	}
	p.moreRoutes = p.moreRoutes || p.static.others
	return p
}

// readsEngine says the proxy asks the engine it runs in, which the socket it mounts shows.
func (p *proxy) readsEngine(d control.ContainerDetail) bool {
	socket := p.static.hostSocket()
	if socket == "" {
		return socketProxy.MatchString(p.static.endpoint)
	}
	source, ok := hostPath(d.Mounts, socket)
	if p.engine != control.EngineSystem {
		return ok && strings.HasPrefix(source, "/run/user/")
	}
	return ok && (source == "/var/run/docker.sock" || source == "/run/docker.sock")
}

// configPath finds the configuration file of Traefik on the host: the one its arguments name, else the first of its
// usual places that is there. It is empty when Traefik has none.
func configPath(d control.ContainerDetail, args []entry) (string, error) {
	for _, a := range args {
		if a.key(0) == "configfile" {
			if file, ok := hostPath(d.Mounts, a.value); ok {
				return file, nil
			}
			return "", errUnread
		}
	}
	if slices.Contains(d.EnvNames, "XDG_CONFIG_HOME") {
		return "", errUnread
	}
	for _, base := range []string{"/etc/traefik/traefik", "/root/.config/traefik", "/traefik"} {
		for _, ext := range []string{".toml", ".yaml", ".yml"} {
			file, ok := hostPath(d.Mounts, base+ext)
			if !ok {
				continue
			}
			_, err := os.Lstat(file)
			if err == nil {
				return file, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return "", errUnread
			}
		}
	}
	return "", nil
}

// hostPath is where a path inside the container is on the host, when a mount holds it.
func hostPath(mounts []control.ContainerMount, inside string) (string, bool) {
	if !path.IsAbs(inside) {
		inside = "/" + inside
	}
	inside = path.Clean(inside)
	best, found := control.ContainerMount{}, false
	for _, m := range mounts {
		under := inside == m.Destination || strings.HasPrefix(inside, strings.TrimSuffix(m.Destination, "/")+"/")
		if under && len(m.Destination) > len(best.Destination) {
			best, found = m, true
		}
	}
	if !found || best.Source == "" {
		return "", false
	}
	return filepath.Join(best.Source, strings.TrimPrefix(inside, strings.TrimSuffix(best.Destination, "/"))), true
}

// configFile reads the configuration Traefik starts with. d is the running container, nil when there is none.
func (p *proxy) configFile(file string, d *control.ContainerDetail) {
	data, err := routes.ReadFile(file)
	if err != nil || data == nil || strings.HasSuffix(file, ".toml") {
		p.unread = true
		return
	}
	entries, err := flattenYAML(data)
	if err != nil {
		p.unread = true
		return
	}
	p.static = readStatic(entries)
	if info, err := os.Stat(file); err == nil && d != nil {
		started := time.Now().Add(-time.Duration(d.UptimeSeconds) * time.Second)
		p.stale = info.ModTime().After(started.Add(startSlack))
	}
}

// startSlack covers that the age of a container is known in full seconds only.
const startSlack = 2 * time.Second

const maxRouteFiles = 1000

// routeFiles reads the files of routes at a path, a folder or one file. What it cannot read may hold any route.
func (p *proxy) routeFiles(root string) {
	n := 0
	var all []entry
	err := filepath.WalkDir(root, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !slices.Contains([]string{".yml", ".yaml", ".toml"}, filepath.Ext(file)) {
			return nil
		}
		if n++; n > maxRouteFiles {
			return errUnread
		}
		all = append(all, p.routeFile(file)...)
		return nil
	})
	if err != nil && !(p.own && errors.Is(err, fs.ErrNotExist)) {
		p.moreRoutes = true
	}
	p.files = define(all, true)
}

// routeFile returns the entries for HTTP of one file. Traefik fills in a file with {{ }} itself.
func (p *proxy) routeFile(file string) []entry {
	data, err := routes.ReadFile(file)
	if err != nil || filepath.Ext(file) == ".toml" || strings.Contains(string(data), "{{") {
		p.moreRoutes = true
		return nil
	}
	entries, err := flattenYAML(data)
	p.moreRoutes = p.moreRoutes || err != nil
	var out []entry
	for _, e := range entries {
		switch {
		case strings.EqualFold(e.path[0], "tcp"):
			// A router for TCP comes before those for HTTP.
			p.moreRoutes = true
		case strings.EqualFold(e.path[0], "http") && len(e.path) > 1:
			out = append(out, entry{e.path[1:], e.value})
		}
	}
	return out
}

// caddyLeads says that qhost runs Caddy as its reverse proxy.
func caddyLeads() bool {
	data, err := routes.ReadFile(filepath.Join(recipe.StackDir(recipe.CaddyRecipeName), "compose.yaml"))
	return err == nil && data != nil
}
