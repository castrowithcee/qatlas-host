package hostchange

import (
	"context"
	"os"
	"path"
	"slices"
	"strings"
)

// Own units: the files and drop-ins of /etc/systemd/system are copied, the links that enabling made are not; what was
// enabled on the old server is enabled here with systemctl.

const unitDir = "/etc/systemd/system"

// enablementLink reports a link in a .wants, .requires or .upholds folder.
func enablementLink(p string) bool {
	dir := path.Dir(p)
	switch path.Ext(dir) {
	case ".wants", ".requires", ".upholds":
		return path.Dir(dir) == unitDir
	}
	return false
}

// templateOf is the template of an instance name, and the name itself without one.
func templateOf(name string) string {
	stem, rest, ok := strings.Cut(name, "@")
	if !ok {
		return name
	}
	return stem + "@" + path.Ext(rest)
}

// enabled are the units of the entry p that were enabled there: itself, or the instances of its template.
func (l servicesListing) enabled(p string) []string {
	if !l.units[p] {
		return nil
	}
	var out []string
	for _, w := range l.wants {
		if templateOf(w) == path.Base(p) && w != path.Base(p) || w == path.Base(p) {
			out = append(out, w)
		}
	}
	return unique(out)
}

// restoreUnits places every unit first, so that they can name each other, then enables and starts them.
func (s *serviceRestore) restoreUnits(ctx context.Context, entries []string) {
	if len(entries) == 0 {
		return
	}
	type unit struct {
		entry  string
		placed placement
		err    error
		notes  []string
	}
	var units []*unit
	changed := false
	for _, p := range entries {
		u := &unit{entry: p}
		u.placed, u.notes, u.err = s.placeUnit(ctx, p)
		changed = changed || len(u.placed.paths) > 0
		units = append(units, u)
	}
	if changed {
		if out, err := restoreRun(ctx, []string{"systemctl", "daemon-reload"}); err != nil {
			for _, u := range units {
				u.notes = append(u.notes, "systemd could not be reloaded: "+string(out)+" "+err.Error())
			}
		}
	}
	for _, u := range units {
		if u.err != nil || len(u.placed.conflicts) > 0 {
			if u.err == nil && s.listed.enabled(u.entry) != nil {
				u.notes = append(u.notes, "not enabled, since what is here differs")
			}
			s.report(u.entry, u.placed, u.err, u.notes...)
			continue
		}
		enabled, notes := s.enableUnits(ctx, u.entry, s.listed.enabled(u.entry))
		if enabled {
			u.placed.paths = append(u.placed.paths, u.entry)
		}
		s.report(u.entry, u.placed, nil, append(u.notes, notes...)...)
	}
}

// placeUnit adds the unit file, or mask, and the drop-ins of the entry. A link other than a mask came from enabling.
func (s *serviceRestore) placeUnit(ctx context.Context, p string) (placement, []string, error) {
	var all placement
	var notes []string
	for _, part := range []string{p, p + ".d"} {
		fi, err := os.Lstat(unpackStage + part)
		if err != nil {
			continue
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if target, _ := os.Readlink(unpackStage + part); target != "/dev/null" {
				notes = append(notes, "a link that enabling or a package made is not copied")
				continue
			}
			notes = append(notes, "masked, as it was there")
		}
		placed, err := s.takeOver(ctx, part, nil)
		all.paths = append(all.paths, placed.paths...)
		all.conflicts = append(all.conflicts, placed.conflicts...)
		if err != nil {
			return all, notes, err
		}
	}
	return all, notes, nil
}

// enableUnits enables and starts the units that were enabled; changed says that one was not before.
func (s *serviceRestore) enableUnits(ctx context.Context, entry string, units []string) (changed bool, notes []string) {
	for _, name := range units {
		if reason := unitMissing(path.Base(entry)); reason != "" {
			notes = append(notes, name+" stays off: "+reason)
			continue
		}
		if _, err := restoreRun(ctx, []string{"systemctl", "is-enabled", "--quiet", "--", name}); err == nil {
			continue
		}
		if out, err := restoreRun(ctx, []string{"systemctl", "enable", "--", name}); err != nil {
			notes = append(notes, name+" could not be enabled: "+oneLine(string(out)+" "+err.Error()))
			continue
		}
		changed = true
		out, err := restoreRun(ctx, []string{"systemctl", "start", "--", name})
		if err == nil {
			if _, failed := restoreRun(ctx, []string{"systemctl", "is-failed", "--quiet", "--", name}); failed != nil {
				notes = append(notes, name+" enabled and started")
				continue
			}
		}
		notes = append(notes, name+" enabled, but it did not start: "+oneLine(string(out))+"; see 'systemctl status "+name+"'")
	}
	return changed, notes
}

// unitSettings are the values of the keys of a unit file and its drop-ins here; an empty value resets a key.
func unitSettings(name string) map[string][]string {
	files := []string{unitDir + "/" + name}
	drops, _ := os.ReadDir(path.Join(restoreRoot, unitDir, name+".d"))
	for _, d := range drops {
		if strings.HasSuffix(d.Name(), ".conf") {
			files = append(files, unitDir+"/"+name+".d/"+d.Name())
		}
	}
	out := map[string][]string{}
	for _, f := range files {
		data, _ := hostFile(f)
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\\\n", " "), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok || strings.HasPrefix(k, "#") {
				continue
			}
			if k, v = strings.TrimSpace(k), strings.TrimSpace(v); v == "" {
				delete(out, k)
			} else {
				out[k] = append(out[k], v)
			}
		}
	}
	return out
}

// unitMissing says what the unit needs that this server lacks, empty when nothing. A timer, socket or path unit needs
// what the service it starts needs.
func unitMissing(name string) string {
	set := unitSettings(name)
	switch path.Ext(name) {
	case ".timer", ".socket", ".path":
		service := strings.TrimSuffix(name, path.Ext(name)) + ".service"
		if u := set["Unit"]; u != nil {
			service = u[len(u)-1]
		}
		if path.Base(service) == service && path.Ext(service) == ".service" {
			return unitMissing(service)
		}
		return ""
	}
	if reason := fileMissing(set); reason != "" {
		return reason
	}
	return ownerMissing(set)
}

// fileMissing says which program or environment file of a service is not here.
func fileMissing(set map[string][]string) string {
	for _, line := range set["ExecStart"] {
		if f := strings.Fields(strings.TrimLeft(line, "-@:+!")); len(f) > 0 && !programHere(strings.Trim(f[0], `"'`)) {
			return "its program " + f[0] + " is not here"
		}
	}
	for _, file := range set["EnvironmentFile"] {
		if path.IsAbs(file) && !strings.ContainsAny(file, "%*?[") {
			if _, err := os.Stat(path.Join(restoreRoot, file)); err != nil {
				return "its environment file " + file + " is not here"
			}
		}
	}
	return ""
}

// ownerMissing says which account or group of a service is not here; numbers and variables cannot be told and count.
func ownerMissing(set map[string][]string) string {
	if set["DynamicUser"] != nil {
		return ""
	}
	for _, k := range []struct{ key, file, what string }{{"User", "/etc/passwd", "account"}, {"Group", "/etc/group", "group"}} {
		if v := set[k.key]; v != nil && !strings.ContainsAny(v[len(v)-1], "%0123456789") && !slices.Contains(accountNames(k.file), v[len(v)-1]) {
			return "its " + k.what + " " + v[len(v)-1] + " is not here"
		}
	}
	return ""
}

// programHere reports a program of a unit that is here; one that holds a variable cannot be told and counts.
func programHere(program string) bool {
	if strings.ContainsAny(program, "%$") {
		return true
	}
	places := []string{program}
	if !path.IsAbs(program) {
		places = nil
		for _, dir := range []string{"/usr/local/sbin", "/usr/local/bin", "/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
			places = append(places, dir+"/"+program)
		}
	}
	return slices.ContainsFunc(places, func(p string) bool {
		_, err := os.Stat(path.Join(restoreRoot, p))
		return err == nil
	})
}

// restoreWireGuard brings the configuration and enables the interfaces that came up at start there.
func (s *serviceRestore) restoreWireGuard(ctx context.Context, p string) {
	placed, err := s.takeOver(ctx, p, nil)
	var notes []string
	prefix := "wg-quick" + "@"
	for _, name := range unique(s.listed.wants) {
		iface, ok := strings.CutPrefix(name, prefix)
		if !ok || err != nil || len(placed.conflicts) > 0 {
			continue
		}
		if _, ok := hostFile(p + "/" + strings.TrimSuffix(iface, ".service") + ".conf"); !ok {
			continue
		}
		if _, e := restoreRun(ctx, []string{"systemctl", "is-enabled", "--quiet", "--", name}); e == nil {
			continue
		}
		if out, e := restoreRun(ctx, []string{"systemctl", "enable", "--now", "--", name}); e != nil {
			notes = append(notes, name+" could not be started: "+oneLine(string(out)+" "+e.Error()))
			continue
		}
		placed.paths = append(placed.paths, name)
		notes = append(notes, name+" enabled and started")
	}
	s.report(p, placed, err, notes...)
}
