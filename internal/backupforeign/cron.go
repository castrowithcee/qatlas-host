package backupforeign

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var cronPeriods = []string{"hourly", "daily", "weekly", "monthly"}

// runPartsName is what run-parts accepts as a script name.
var runPartsName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// cron finds backup commands in the system crontab, /etc/cron.d, the period folders and the crontab of root. The
// crontab of root belongs to root alone: a caller without that right gets it listed as unreadable.
func (d *detector) cron() {
	d.cronFile("etc/crontab")
	for _, n := range d.names("etc/cron.d") {
		if runPartsName.MatchString(n) {
			d.cronFile("etc/cron.d/" + n)
		}
	}
	d.cronFile("var/spool/cron/crontabs/root")
	d.cronFile("var/spool/cron/root")
	for _, p := range cronPeriods {
		for _, n := range d.names("etc/cron." + p) {
			if runPartsName.MatchString(n) {
				d.cronFile("etc/cron." + p + "/" + n)
			}
		}
	}
}

func (d *detector) cronFile(rel string) {
	if lines, ok := d.read(rel); ok {
		d.cronLines("/"+rel, lines)
	}
}

// IsCronFile reports whether p is one of the cron files that Detect reads.
func IsCronFile(p string) bool {
	switch p {
	case "/etc/crontab", "/var/spool/cron/crontabs/root", "/var/spool/cron/root":
		return true
	}
	dir, name := path.Split(p)
	return runPartsName.MatchString(name) && (dir == "/etc/cron.d/" || slices.ContainsFunc(cronPeriods, func(period string) bool {
		return dir == "/etc/cron."+period+"/"
	}))
}

// CronLine returns the index of the line of the cron file source whose command is the finding id, or -1. Lines are
// taken as they are: a command continued over several lines is not found.
func CronLine(source string, lines []string, id string) int {
	for i, l := range lines {
		d := &detector{}
		d.cronLines(source, []string{l})
		if slices.ContainsFunc(d.found, func(f Finding) bool { return f.ID == id }) {
			return i
		}
	}
	return -1
}

// cronLines reads one cron file: a script of a period folder, the crontab of root, which has no user field, or a
// crontab of the system, which has one.
func (d *detector) cronLines(source string, lines []string) {
	if period, ok := strings.CutPrefix(path.Dir(source), "/etc/cron."); ok && period != "d" {
		d.script(source, "@"+period, lines)
		return
	}
	d.crontab(source, !strings.HasPrefix(source, "/var/spool/"), lines)
}

// crontab reads one crontab; withUser tells that its lines have a user field.
func (d *detector) crontab(shown string, withUser bool, lines []string) {
	env := map[string]string{}
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' {
			continue
		}
		if envAssign.MatchString(l) {
			k, v, _ := strings.Cut(l, "=")
			env[k] = strings.Trim(strings.TrimSpace(v), `"'`)
			continue
		}
		n := 5
		if strings.HasPrefix(l, "@") {
			n = 1
		}
		f := strings.Fields(l)
		skip := n
		if withUser {
			skip++
		}
		if len(f) <= skip {
			continue
		}
		cmd := f[skip:]
		d.cronCommand(shown, strings.Join(f[:n], " "), cmd, l, env)
	}
}

// script reads a script of a period folder; every line that starts a backup tool is one finding.
func (d *detector) script(shown, schedule string, lines []string) {
	env := map[string]string{}
	for _, l := range lines {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "export "))
		if l == "" || l[0] == '#' {
			continue
		}
		if envAssign.MatchString(l) {
			k, v, _ := strings.Cut(l, "=")
			env[k] = strings.Trim(strings.TrimSpace(v), `"'`)
			continue
		}
		d.cronCommand(shown, schedule, splitCommand(l), l, env)
	}
}

func (d *detector) cronCommand(source, schedule string, cmd []string, line string, env map[string]string) {
	cmd = splitCommand(strings.Join(cmd, " "))
	tool, _ := toolIn(cmd)
	if tool == "" {
		return
	}
	cred := map[string]bool{}
	local := map[string]string{}
	for k, v := range env {
		local[k] = v
	}
	repo := parseCommand(tool, cmd, local, cred)
	d.add(Finding{Tool: tool, Trigger: TriggerCron, Source: source, Repository: repo, Schedule: schedule}, strings.Join(strings.Fields(line), " "), cred)
}
