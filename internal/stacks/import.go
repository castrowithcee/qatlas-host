package stacks

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// ImportScan is what the compose files of a stack from another host ask of this host. The files are not trusted, so
// what cannot be told for certain is named in Unresolved, Skipped or Unreadable and never left out. A path that comes
// from .env is shown as it resolves, a value from secrets.env never.
type ImportScan struct {
	// MoveScan is read as on the old host, but for the folder the stack gets and without trust in any link.
	MoveScan
	// Mounts are the folders and files of the host outside the stack folder that a container gets.
	Mounts []HostMount
	Rights []HostRight
	// Volumes are the Docker names of the named volumes that are not external, by their key.
	Volumes map[string]string
	// Images are the images of the services that are not built on the host; Builds are the services that are.
	Images, Builds []string
}

// HostMount is a bind mount that leads out of the stack folder. Target is the place it leads to when that is not Path
// itself, because of a link in the stack folder. Socket says it gives control over the container engine.
type HostMount struct {
	Service  string `json:"service"`
	Path     string `json:"path"`
	Target   string `json:"target,omitempty"`
	ReadOnly bool   `json:"read_only,omitempty"`
	Socket   bool   `json:"socket,omitempty"`
}

// HostRight is a setting that gives a service more of the host than a plain container has: the key of the compose
// file and its value. Service is "volume <key>" for a top-level volume.
type HostRight struct {
	Service string `json:"service"`
	Key     string `json:"key"`
	Value   string `json:"value"`
}

// ImportSource is the place and the surroundings of a stack that ScanImport reads.
type ImportSource struct {
	// Folder is the folder the stack will have; Stack.Dir is only where its files were unpacked to be read.
	Folder string
	// Links are the symbolic links of the stack, by their path relative to its folder, with the target as written.
	Links map[string]string
	// SecretNames are the variables secrets.env sets, which win over .env. SecretsUnclear says it may set others.
	SecretNames    []string
	SecretsUnclear bool
}

// ScanImport reads what the compose files of s ask of the host.
func ScanImport(s Stack, src ImportSource) ImportScan {
	x := &importScanner{scanner: newScanner(s), src: src, env: s.Env, images: map[string]string{}, builds: map[string]bool{}}
	x.allUnknown = s.EnvErr != nil || src.SecretsUnclear
	// document leaves no variable that can be resolved.
	x.s.Env = nil
	x.outsideOf = func(p string) (string, bool) { _, out := x.leadsTo(p); return path.Clean(p), out }
	x.document, x.visit = x.resolved, x.service
	res := ImportScan{MoveScan: x.scan(), Volumes: map[string]string{}}
	for key, v := range x.vols {
		if name := v.name; !v.external {
			if name == "" {
				name = s.Name + "_" + key
			}
			res.Volumes[key] = name
		}
	}
	for svc, img := range x.images {
		if !x.builds[svc] && !slices.Contains(res.Images, img) {
			res.Images = append(res.Images, img)
		}
	}
	slices.Sort(res.Images)
	res.Builds = sortedKeys(x.builds)
	slices.SortFunc(x.mounts, func(a, b HostMount) int { return strings.Compare(a.Service+"\x00"+a.Path, b.Service+"\x00"+b.Path) })
	slices.SortFunc(x.rights, func(a, b HostRight) int {
		return strings.Compare(a.Service+"\x00"+a.Key+"\x00"+a.Value, b.Service+"\x00"+b.Key+"\x00"+b.Value)
	})
	res.Mounts, res.Rights = slices.Compact(x.mounts), slices.Compact(x.rights)
	return res
}

type importScanner struct {
	*scanner
	src        ImportSource
	env        map[string]string
	allUnknown bool
	mounts     []HostMount
	rights     []HostRight
	images     map[string]string
	builds     map[string]bool
}

// resolved gives the document the values Compose will see. It refuses a second document, which Compose merges and the
// other readers of the stack do not see.
func (x *importScanner) resolved(doc map[string]any, more bool) (map[string]any, error) {
	if more {
		return nil, errors.New("more than one YAML document")
	}
	out, _ := x.values(doc).(map[string]any)
	for _, kind := range []string{"volume", "network"} {
		for key, d := range asMap(out[kind+"s"]) {
			x.object(kind, key, asMap(d))
		}
	}
	return out, nil
}

// object adds what a top-level volume or network takes from the host: one that exists already, or a driver of its own.
func (x *importScanner) object(kind, key string, def map[string]any) {
	if set(def["external"]) {
		name := def["name"]
		if old := asMap(def["external"])["name"]; old != nil {
			name = old
		}
		if name == nil {
			name = key
		}
		x.right(kind+" "+key, "external", text(name))
	}
	if driver := def["driver"]; set(driver) && driver != "local" && driver != "bridge" {
		x.right(kind+" "+key, "driver", text(driver))
	}
	// The option o may hold a password.
	for _, opt := range []string{"device", "type"} {
		if v := asMap(def["driver_opts"])[opt]; set(v) {
			x.right(kind+" "+key, "driver_opts."+opt, text(v))
		}
	}
}

func (x *importScanner) values(v any) any {
	switch t := v.(type) {
	case string:
		return x.value(t)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = x.values(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = x.values(e)
		}
		return out
	}
	return v
}

var anyVar = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)

// value resolves the variables of s. One whose value is not certain makes the whole value "$NAME", which the scan
// reports as unresolved, also when the file has a default for it.
func (x *importScanner) value(s string) string {
	for _, m := range anyVar.FindAllStringSubmatch(s, -1) {
		if x.unknown(m[1]) {
			return "$" + m[1]
		}
	}
	out, missing := interpolate(s, x.env)
	if missing != "" {
		return "$" + missing
	}
	return out
}

// unknown tells whether the value .env gives the variable may not be the one Compose uses: secrets.env and the
// environment of the deploy service win over it, and Compose resolves variables in it.
func (x *importScanner) unknown(name string) bool {
	return x.allUnknown || slices.Contains(x.src.SecretNames, name) || strings.Contains(x.env[name], "$") ||
		slices.Contains([]string{"PATH", "HOME", "LC_ALL", "PWD"}, name) || strings.HasPrefix(name, "DOCKER_") || strings.HasPrefix(name, "QHOST_")
}

func (x *importScanner) right(svc, key, value string) {
	x.rights = append(x.rights, HostRight{Service: svc, Key: key, Value: value})
}

func set(v any) bool { return v != nil && v != false && v != "false" && v != "" }

// text is a value of a compose file on one line.
func text(v any) string {
	if m := asMap(v); m != nil {
		parts := make([]string, 0, len(m))
		for k, e := range m {
			parts = append(parts, k+"="+text(e))
		}
		slices.Sort(parts)
		return strings.Join(parts, " ")
	}
	if l, ok := v.([]any); ok {
		parts := make([]string, len(l))
		for i, e := range l {
			parts[i] = text(e)
		}
		return strings.Join(parts, " ")
	}
	return fmt.Sprint(v)
}

// The keys of a service that give it more of the host: those of listKeys by each item, those of valueKeys always, and
// those of spaceKeys when they name the host, another container or something unresolved.
var (
	listKeys  = []string{"cap_add", "devices", "device_cgroup_rules", "security_opt", "gpus", "group_add"}
	valueKeys = []string{"privileged", "use_api_socket", "provider", "cgroup_parent", "runtime"}
	spaceKeys = []string{"network_mode", "pid", "ipc", "uts", "userns_mode", "cgroup"}
)

func (x *importScanner) service(svc string, def map[string]any) {
	for _, key := range listKeys {
		for _, v := range list(def[key]) {
			x.right(svc, key, text(v))
		}
	}
	for _, key := range valueKeys {
		if set(def[key]) {
			x.right(svc, key, text(def[key]))
		}
	}
	for _, key := range spaceKeys {
		if v := text(def[key]); v == "host" || strings.HasPrefix(v, "container:") || strings.Contains(v, "$") {
			x.right(svc, key, v)
		}
	}
	x.other(svc, def)
	for _, v := range list(def["volumes"]) {
		x.mount(svc, v)
	}
	x.image(svc, def)
}

// other adds the rights that stand deeper in a service than one key, and the optional files outside the folder.
func (x *importScanner) other(svc string, def map[string]any) {
	for _, v := range list(def["volumes_from"]) {
		if s := text(v); strings.HasPrefix(s, "container:") || strings.Contains(s, "$") {
			x.right(svc, "volumes_from", s)
		}
	}
	for _, key := range []string{"post_start", "pre_stop"} {
		for _, h := range list(def[key]) {
			if set(asMap(h)["privileged"]) {
				x.right(svc, key, text(h))
			}
		}
	}
	if d := asMap(asMap(asMap(def["deploy"])["resources"])["reservations"])["devices"]; d != nil {
		x.right(svc, "deploy.resources.reservations.devices", text(d))
	}
	// An optional file outside the folder is read when this host has it.
	for _, e := range list(def["env_file"]) {
		if p, ok := asMap(e)["path"].(string); ok {
			x.file(svc, p)
		}
	}
}

func (x *importScanner) image(svc string, def map[string]any) {
	if b := def["build"]; b != nil {
		x.builds[svc] = true
		for _, key := range []string{"privileged", "entitlements", "network", "ssh"} {
			if v := asMap(b)[key]; set(v) {
				x.right(svc, "build."+key, text(v))
			}
		}
	}
	img, _ := def["image"].(string)
	switch {
	case strings.Contains(img, "$"):
		x.unresolved[svc+": image "+img] = true
	case img != "":
		x.images[svc] = img
	}
}

// mount adds a bind mount that leads out of the stack folder.
func (x *importScanner) mount(svc string, v any) {
	if s := text(v); strings.Contains(s, "$") {
		x.unresolved[svc+": "+s] = true
		return
	}
	raw, typ, anon, skip := volumeEntry(v)
	if anon || skip || typ != "bind" && (typ != "" || !strings.ContainsAny(raw[:1], "./~")) {
		return
	}
	target, out := x.leadsTo(raw)
	if !out {
		return
	}
	b, _ := volumeBind(v, nil)
	m := HostMount{Service: svc, Path: raw, ReadOnly: b.readOnly, Socket: givesSocket(target)}
	if path.IsAbs(raw) {
		m.Path = path.Clean(raw)
	}
	if target != m.Path {
		m.Target = target
	}
	x.mounts = append(x.mounts, m)
}

// maxLinks bounds the links followed for one path, as the kernel does.
const maxLinks = 40

// leadsTo follows the path src of a compose file through the links of the stack folder, as the engine will once the
// folder is in its place. It returns the place in the folder, or outside of it the first one the path reaches; a path
// with too many links counts as outside.
func (x *importScanner) leadsTo(src string) (place string, out bool) {
	if strings.HasPrefix(src, "~") {
		return src, true
	}
	p := src
	if !path.IsAbs(p) {
		p = path.Join(x.src.Folder, p)
	}
	p = path.Clean(p)
	if !within(x.src.Folder, p) {
		return p, true
	}
	cur, links := x.src.Folder, 0
	parts := strings.Split(strings.TrimPrefix(p, x.src.Folder), "/")
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			cur = path.Dir(cur)
		default:
			cur = path.Join(cur, part)
		}
		if !within(x.src.Folder, cur) {
			return path.Join(append([]string{cur}, parts...)...), true
		}
		target, linked := x.src.Links[strings.TrimPrefix(cur, x.src.Folder+"/")]
		if !linked {
			continue
		}
		if links++; links > maxLinks {
			return src, true
		}
		if path.IsAbs(target) {
			if target = path.Clean(target); !within(x.src.Folder, target) {
				return path.Join(append([]string{target}, parts...)...), true
			}
			cur, target = x.src.Folder, strings.TrimPrefix(target, x.src.Folder)
		} else {
			cur = path.Dir(cur)
		}
		parts = append(strings.Split(target, "/"), parts...)
	}
	return cur, false
}

// givesSocket tells whether the place of the host is the socket of a container engine or a folder such a socket lies in.
func givesSocket(p string) bool {
	return slices.Contains([]string{"/", "/run", "/var", "/var/run"}, p) || slices.Contains([]string{"docker.sock", "podman.sock", "containerd.sock"}, path.Base(p)) ||
		slices.Contains([]string{"/run/podman", "/run/containerd", "/var/run/podman", "/var/run/containerd"}, p)
}
