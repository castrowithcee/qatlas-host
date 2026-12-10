package backupforeign

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// ownUnitPrefix marks the units qhost writes for its own backup; they are no finding.
const ownUnitPrefix = "qhost-backup"

var unitDirs = []string{"etc/systemd/system", "usr/lib/systemd/system"}

// unitValues returns the values of the keys of a unit file, in order of appearance.
func unitValues(lines []string, keys ...string) [][2]string {
	var out [][2]string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' || l[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		for _, want := range keys {
			if strings.HasPrefix(k, want) {
				out = append(out, [2]string{k, strings.TrimSpace(v)})
			}
		}
	}
	return out
}

// readUnit finds a unit in the folders of the administrator first; a template serves its instances.
func (d *detector) readUnit(name string) ([]string, string, bool) {
	names := []string{name}
	if i := strings.IndexByte(name, '@'); i >= 0 {
		names = append(names, name[:i+1]+name[strings.LastIndexByte(name, '.'):])
	}
	for _, dir := range unitDirs {
		for _, n := range names {
			if lines, ok := d.read(dir + "/" + n); ok {
				return lines, dir, true
			}
		}
	}
	return nil, "", false
}

// systemd finds the timers whose service starts a backup tool. A timer shipped by a package counts only when it is
// enabled; a timer of the administrator always counts. Drop-in files of a unit are not read.
func (d *detector) systemd() {
	seen := map[string]bool{}
	for _, dir := range unitDirs {
		for _, name := range d.names(dir) {
			if !strings.HasSuffix(name, ".timer") || seen[name] || strings.HasPrefix(name, ownUnitPrefix) {
				continue
			}
			seen[name] = true
			d.timer(dir, name)
		}
	}
}

func (d *detector) timer(dir, name string) {
	lines, ok := d.read(dir + "/" + name)
	if !ok {
		return
	}
	if dir != unitDirs[0] && !d.enabled(name) {
		return
	}
	svc := strings.TrimSuffix(name, ".timer") + ".service"
	if u := unitValues(lines, "Unit"); len(u) > 0 && u[0][0] == "Unit" {
		svc = u[0][1]
	}
	if strings.HasPrefix(svc, ownUnitPrefix) {
		return
	}
	svcLines, _, ok := d.readUnit(svc)
	if !ok {
		return
	}
	env, cred := map[string]string{}, map[string]bool{}
	for _, e := range unitValues(svcLines, "Environment", "EnvironmentFile") {
		if e[0] == "EnvironmentFile" {
			cred["EnvironmentFile "+strings.TrimLeft(e[1], "-")] = true
			continue
		}
		for _, f := range splitEnv(e[1]) {
			if envAssign.MatchString(f) {
				k, v, _ := strings.Cut(f, "=")
				env[k] = v
			}
		}
	}
	for _, e := range unitValues(svcLines, "ExecStart") {
		fields := splitCommand(e[1])
		tool, _ := toolIn(fields)
		if tool == "" {
			continue
		}
		repo := parseCommand(tool, fields, env, cred)
		d.add(Finding{Tool: tool, Trigger: TriggerTimer, Source: name, Repository: repo, Schedule: timerSchedule(lines),
			LastRun: d.modTime("var/lib/systemd/timers/stamp-" + name)}, "", cred)
		return
	}
}

// splitEnv splits the value of Environment= into assignments; quoting is only removed, not interpreted.
func splitEnv(s string) []string {
	var out []string
	for _, f := range strings.Fields(s) {
		out = append(out, strings.Trim(f, `"'`))
	}
	return out
}

// enabled tells whether the timer is linked into timers.target.wants.
func (d *detector) enabled(name string) bool {
	dir, err := nofollow.Open(d.root, "etc/systemd/system/timers.target.wants")
	if err != nil {
		d.note(err)
		return false
	}
	defer dir.Close()
	_, err = dir.Lstat(name)
	return err == nil
}

func timerSchedule(lines []string) string {
	var parts []string
	for _, v := range unitValues(lines, "On") {
		if strings.HasPrefix(v[0], "OnCalendar") {
			parts = append(parts, v[1])
		}
	}
	if len(parts) == 0 {
		for _, v := range unitValues(lines, "OnBoot", "OnUnit", "OnActive", "OnStartup") {
			parts = append(parts, v[0]+"="+v[1])
		}
	}
	return strings.Join(parts, "; ")
}
