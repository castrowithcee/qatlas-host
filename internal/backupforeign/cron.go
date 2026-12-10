package backupforeign

import (
	"regexp"
	"strings"
)

var cronPeriods = []string{"hourly", "daily", "weekly", "monthly"}

// runPartsName is what run-parts accepts as a script name.
var runPartsName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// cron finds backup commands in the system crontab, /etc/cron.d, the period folders and the crontab of root. The
// crontab of root belongs to root alone: a caller without that right gets it listed as unreadable.
func (d *detector) cron() {
	d.crontab("etc/crontab", "/etc/crontab", true)
	for _, n := range d.names("etc/cron.d") {
		if runPartsName.MatchString(n) {
			d.crontab("etc/cron.d/"+n, "/etc/cron.d/"+n, true)
		}
	}
	d.crontab("var/spool/cron/crontabs/root", "/var/spool/cron/crontabs/root", false)
	d.crontab("var/spool/cron/root", "/var/spool/cron/root", false)
	for _, p := range cronPeriods {
		for _, n := range d.names("etc/cron." + p) {
			if runPartsName.MatchString(n) {
				d.script("etc/cron."+p+"/"+n, "/etc/cron."+p+"/"+n, "@"+p)
			}
		}
	}
}

// crontab reads one crontab; withUser tells that its lines have a user field.
func (d *detector) crontab(rel, shown string, withUser bool) {
	lines, ok := d.read(rel)
	if !ok {
		return
	}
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
func (d *detector) script(rel, shown, schedule string) {
	lines, ok := d.read(rel)
	if !ok {
		return
	}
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
