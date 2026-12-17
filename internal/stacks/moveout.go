package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MoveScan is what the compose files of a stack hold that does not travel with the stack folder to another host.
// Every list is sorted and holds names and paths as written in the files, never a value of .env or of a volume
// option. An item names the service or section it belongs to: "service: path".
type MoveScan struct {
	// OutsideBinds are the bind-mount sources outside the stack folder: absolute paths, sources that leave the
	// folder with "..", sources that start with "~" and sources whose symbolic link leads out; also the named
	// volumes whose data lies elsewhere ("volume key: device"): an absolute device outside the folder or a
	// network type (nfs, cifs). A path written with a variable is given as written. Paths below the folder are
	// not listed, whatever way they are written.
	OutsideBinds []string
	// SystemBinds are the bind-mount sources that name a system path of the fixed list, see SystemPath, as "service:
	// path". They do not move and the other host must have them, but they hold no data of the stack.
	SystemBinds []string
	// OutsideFiles are the files the compose files need that lie outside the stack folder: env_file, label_file,
	// configs.file, secrets.file, build.context and build.dockerfile.
	OutsideFiles []string
	// InsideAbsBinds are the bind-mount sources written as absolute paths that lie in the stack folder.
	InsideAbsBinds []string
	// ExternalVolumes are the Docker names of the top-level volumes declared external.
	ExternalVolumes []string
	// AnonymousVolumes are the services that mount a volume without a name.
	AnonymousVolumes []string
	// Unresolved are the paths a variable without value makes unknown, as "service: $NAME".
	Unresolved []string
	// Skipped are the references the scan does not follow: a top-level include and extends with a file. What
	// they bring in is not checked.
	Skipped []string
	// Unreadable are the compose files that could not be read or parsed; nothing of them is in the lists.
	Unreadable []string
}

// scanner collects the sets of one ScanMove.
type scanner struct {
	s                                                               Stack
	outside, system, outFiles, insideAbs, anon, unresolved, skipped map[string]bool
	vols                                                            map[string]*volState
	// outsideOf tells whether the source of a bind mount or a file lies outside the stack folder, see outsideDir.
	outsideOf func(src string) (string, bool)
	// document, when set, replaces a compose file before it is scanned and may refuse it. visit, when set, sees every
	// service of it.
	document func(doc map[string]any, more bool) (map[string]any, error)
	visit    func(svc string, def map[string]any)
}

// volState is a top-level volume as the compose files merge it: a later file overrides what it sets.
type volState struct {
	external bool
	name     string
	opts     map[string]any
}

// ScanMove reads the volumes, the bind mounts and the files of the compose files of s. A path with an unset
// variable is reported in Unresolved and never guessed.
func ScanMove(s Stack) MoveScan { return newScanner(s).scan() }

func newScanner(s Stack) *scanner {
	sc := &scanner{s: s, vols: map[string]*volState{}, outsideOf: func(src string) (string, bool) { return outsideDir(s.Dir, src) }}
	for _, m := range []*map[string]bool{&sc.outside, &sc.system, &sc.outFiles, &sc.insideAbs, &sc.anon, &sc.unresolved, &sc.skipped} {
		*m = map[string]bool{}
	}
	return sc
}

func (sc *scanner) read(file string) (map[string]any, error) {
	data, err := readBounded(sc.s.Dir, file)
	if err != nil {
		return nil, err
	}
	var doc, next map[string]any
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if sc.document == nil {
		return doc, nil
	}
	return sc.document(doc, !errors.Is(dec.Decode(&next), io.EOF))
}

func (sc *scanner) scan() MoveScan {
	var res MoveScan
	for _, f := range sc.s.ComposeFiles {
		doc, err := sc.read(f)
		if err != nil {
			res.Unreadable = append(res.Unreadable, f)
			continue
		}
		sc.topVolumes(asMap(doc["volumes"]))
		sc.topFiles(doc)
		for svc, def := range asMap(doc["services"]) {
			sc.service(svc, asMap(def))
			if sc.visit != nil {
				sc.visit(svc, asMap(def))
			}
		}
	}
	ext := map[string]bool{}
	for key, v := range sc.vols {
		switch {
		case v.external:
			ext[cmpName(v.name, key)] = true
		case len(v.opts) > 0:
			sc.volumeOpts(key, v.opts)
		}
	}
	res.OutsideBinds, res.OutsideFiles, res.InsideAbsBinds = sortedKeys(sc.outside), sortedKeys(sc.outFiles), sortedKeys(sc.insideAbs)
	res.SystemBinds = sortedKeys(sc.system)
	res.ExternalVolumes, res.AnonymousVolumes = sortedKeys(ext), sortedKeys(sc.anon)
	res.Unresolved, res.Skipped = sortedKeys(sc.unresolved), sortedKeys(sc.skipped)
	sort.Strings(res.Unreadable)
	return res
}

func cmpName(name, key string) string {
	if name != "" {
		return name
	}
	return key
}

// topVolumes merges the top-level volumes of one file by key, as Compose does.
func (sc *scanner) topVolumes(defs map[string]any) {
	for key, d := range defs {
		def := asMap(d)
		v := sc.vols[key]
		if v == nil {
			v = &volState{opts: map[string]any{}}
			sc.vols[key] = v
		}
		switch e := def["external"].(type) {
		case bool:
			v.external = e
		case map[string]any:
			v.external = true
			if n, ok := e["name"].(string); ok && n != "" {
				v.name = n
			}
		}
		if n, ok := def["name"].(string); ok && n != "" {
			v.name = n
		}
		maps.Copy(v.opts, asMap(def["driver_opts"]))
	}
}

// networkTypes are the file system types whose data lies on another machine.
var networkTypes = map[string]bool{"nfs": true, "nfs4": true, "cifs": true}

// volumeOpts reports a named volume whose data lies outside the stack folder: a network type or an absolute
// device elsewhere. The option o is never read, as it may hold credentials.
func (sc *scanner) volumeOpts(key string, opts map[string]any) {
	device, _ := opts["device"].(string)
	typ, _ := opts["type"].(string)
	item := "volume " + key + ": " + device
	if networkTypes[typ] {
		if device == "" {
			item = "volume " + key + ": type " + typ
		}
		sc.outside[item] = true
		return
	}
	if device == "" {
		return
	}
	src, missing := interpolate(device, sc.s.Env)
	if missing != "" {
		sc.unresolved[fmt.Sprintf("volume %s: $%s", key, missing)] = true
		return
	}
	if filepath.IsAbs(src) {
		if _, out := sc.outsideOf(src); out {
			sc.outside[item] = true
		}
	}
}

// service scans the volumes, the files and the extends of one service.
func (sc *scanner) service(svc string, def map[string]any) {
	for _, v := range list(def["volumes"]) {
		sc.volume(svc, v)
	}
	if ext := asMap(def["extends"]); ext["file"] != nil {
		sc.skipped[fmt.Sprintf("%s: extends %v", svc, ext["file"])] = true
	}
	for _, key := range []string{"env_file", "label_file"} {
		for _, e := range list(def[key]) {
			switch v := e.(type) {
			case string:
				sc.file(svc, v)
			case map[string]any:
				if p, ok := v["path"].(string); ok && v["required"] != false {
					sc.file(svc, p)
				}
			}
		}
	}
	sc.build(svc, def["build"])
}

// topFiles scans the top-level configs, secrets and include.
func (sc *scanner) topFiles(doc map[string]any) {
	for _, section := range []string{"configs", "secrets"} {
		for name, d := range asMap(doc[section]) {
			if p, ok := asMap(d)["file"].(string); ok {
				sc.file(section+"."+name, p)
			}
		}
	}
	for _, inc := range list(doc["include"]) {
		switch v := inc.(type) {
		case string:
			sc.skipped["include "+v] = true
		case map[string]any:
			for _, p := range list(v["path"]) {
				sc.skipped[fmt.Sprintf("include %v", p)] = true
			}
		default:
			sc.skipped["include"] = true
		}
	}
}

// build checks the context and the Dockerfile of a build; a remote context is not a file.
func (sc *scanner) build(svc string, b any) {
	context, dockerfile := ".", ""
	switch v := b.(type) {
	case string:
		context = v
	case map[string]any:
		if s, ok := v["context"].(string); ok {
			context = s
		}
		dockerfile, _ = v["dockerfile"].(string)
	default:
		return
	}
	if remoteContext(context) {
		return
	}
	sc.file(svc+" build.context", context)
	if dockerfile == "" {
		return
	}
	if filepath.IsAbs(dockerfile) {
		sc.file(svc+" build.dockerfile", dockerfile)
	} else if ctx, missing := interpolate(context, sc.s.Env); missing == "" {
		sc.file(svc+" build.dockerfile", filepath.Join(ctx, dockerfile))
	}
}

// file records a file or folder the compose files need when it lies outside the stack folder.
func (sc *scanner) file(where, raw string) {
	src, missing := interpolate(raw, sc.s.Env)
	if missing != "" {
		sc.unresolved[fmt.Sprintf("%s: $%s", where, missing)] = true
		return
	}
	if p, out := sc.outsideOf(src); out {
		if strings.Contains(raw, "$") {
			p = raw // a value of .env never shows
		}
		sc.outFiles[where+": "+p] = true
	}
}

// volumeEntry reads one volume entry of a service: the source as written and the type. anon is set for an entry
// without a source that makes an anonymous volume; skip for one that is no volume of the host.
func volumeEntry(v any) (raw, typ string, anon, skip bool) {
	switch m := v.(type) {
	case string:
		parts := splitTop(m, ':')
		if len(parts) == 1 {
			return "", "", true, false
		}
		raw = parts[0]
	case map[string]any:
		typ, _ = m["type"].(string)
		raw, _ = m["source"].(string)
	default:
		return "", "", false, true
	}
	switch typ {
	case "tmpfs", "npipe", "image", "cluster":
		return "", typ, false, true
	}
	return raw, typ, raw == "" && typ == "volume", raw == "" && typ != "volume"
}

// volume sorts one volume entry of a service into the sets.
func (sc *scanner) volume(svc string, v any) {
	raw, typ, anon, skip := volumeEntry(v)
	if anon {
		sc.anon[svc] = true
	}
	if skip || anon {
		return
	}
	src, missing := interpolate(raw, sc.s.Env)
	if missing != "" {
		sc.unresolved[fmt.Sprintf("%s: $%s", svc, missing)] = true
		return
	}
	if typ != "bind" && (typ != "" || !strings.HasPrefix(src, ".") && !strings.HasPrefix(src, "/") && !strings.HasPrefix(src, "~")) {
		return
	}
	p, out := sc.outsideOf(src)
	switch {
	case out:
	case filepath.IsAbs(src):
		p = filepath.Clean(src)
	default:
		return
	}
	if strings.Contains(raw, "$") {
		p = raw // a value of .env never shows
	}
	sc.bucket(out, src)[svc+": "+p] = true
}

// bucket is the set a bind source belongs to: inside the folder as an absolute path, a system path of the list, or outside.
func (sc *scanner) bucket(out bool, src string) map[string]bool {
	switch {
	case out && SystemPath(src):
		return sc.system
	case out:
		return sc.outside
	}
	return sc.insideAbs
}

// outsideDir tells whether the bind source src lies outside dir, and returns it cleaned (a "~" source as written).
// A source inside dir counts as outside when a symbolic link on its way leads out; a source that does not exist
// is judged by its path alone.
func outsideDir(dir, src string) (string, bool) {
	if strings.HasPrefix(src, "~") {
		return src, true
	}
	p := src
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	p = filepath.Clean(p)
	if !within(dir, p) {
		return p, true
	}
	realDir, err1 := filepath.EvalSymlinks(dir)
	realP, err2 := filepath.EvalSymlinks(p)
	if err1 == nil && err2 == nil && !within(realDir, realP) {
		return p, true
	}
	return "", false
}

func within(dir, p string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// systemPaths are the files of the host that every host has and that hold no data of a stack; a folder below systemTrees
// counts too.
var (
	systemPaths = []string{"/var/run/docker.sock", "/run/docker.sock", "/etc/localtime", "/etc/timezone"}
	systemTrees = []string{"/proc", "/sys", "/dev"}
)

// SystemPath tells whether src, an absolute path, is on the fixed list of system paths. The cleaned path is compared, and
// a path with ".." never counts, so it cannot lead into the list.
func SystemPath(src string) bool {
	if !filepath.IsAbs(src) || slices.Contains(strings.Split(src, "/"), "..") {
		return false
	}
	p := filepath.Clean(src)
	return slices.Contains(systemPaths, p) || slices.ContainsFunc(systemTrees, func(t string) bool { return p == t || strings.HasPrefix(p, t+"/") })
}
