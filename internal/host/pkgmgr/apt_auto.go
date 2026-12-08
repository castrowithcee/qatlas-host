package pkgmgr

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"regexp"
	"strings"
)

const (
	aptAutoPackage = "unattended-upgrades"
	aptUpdateTimer = "apt-daily.timer"
	aptRunTimer    = "apt-daily-upgrade.timer"
	aptOwnConf     = "/etc/apt/apt.conf.d/52qhost-unattended-upgrades"
	aptDropIn      = "50-qhost.conf"
	aptHolder      = "qhost-heavy-turn@host-update.service"
)

func (apt) AutoSpec() AutoSpec {
	return AutoSpec{
		Package:  aptAutoPackage,
		Timers:   []string{aptUpdateTimer, aptRunTimer},
		RunTimer: aptRunTimer,
		Install:  aptAutoCommand(OpInstall),
		Remove:   aptAutoCommand(OpRemove),
		Files:    aptAutoFiles,
	}
}

// aptAutoCommand is the command line of op for the package of the automatic updates, the same as the package
// actions run: non-interactive and waiting for the lock of apt.
func aptAutoCommand(op Operation) []string {
	argv, _ := apt{}.Commands(op, []string{aptAutoPackage})
	return argv[0]
}

// The origins the automatic run may install from. Security covers Debian, Ubuntu and Ubuntu's extended
// security archives; all adds the regular and the updates archives.
var (
	aptSecurityOrigins = []string{
		"origin=Debian,codename=${distro_codename}-security,label=Debian-Security",
		"origin=Ubuntu,archive=${distro_codename}-security",
		"origin=UbuntuESMApps,codename=${distro_codename}-apps-security",
		"origin=UbuntuESM,codename=${distro_codename}-infra-security",
	}
	aptRegularOrigins = []string{
		"origin=Debian,codename=${distro_codename},label=Debian",
		"origin=Debian,codename=${distro_codename}-updates,label=Debian",
		"origin=Ubuntu,archive=${distro_codename}",
		"origin=Ubuntu,archive=${distro_codename}-updates",
	}
)

// aptAutoFiles returns the apt setting, which comes after the files of the system in the reading order of
// apt.conf.d and so decides over them, and the two drop-ins of the timer and its service.
func aptAutoFiles(set AutoSettings, calendar string) []AutoFile {
	origins := aptSecurityOrigins
	if set.Select == SelectAll {
		origins = append(append([]string{}, origins...), aptRegularOrigins...)
	}
	var conf strings.Builder
	conf.WriteString("// Written by qhost. select: " + set.Select + "\n")
	conf.WriteString("APT::Periodic::Update-Package-Lists \"1\";\nAPT::Periodic::Unattended-Upgrade \"1\";\n")
	conf.WriteString("#clear Unattended-Upgrade::Allowed-Origins;\n#clear Unattended-Upgrade::Origins-Pattern;\n")
	conf.WriteString("Unattended-Upgrade::Origins-Pattern {\n")
	for _, o := range origins {
		conf.WriteString("\t\"" + o + "\";\n")
	}
	conf.WriteString("};\n")
	if set.Reboot {
		conf.WriteString("Unattended-Upgrade::Automatic-Reboot \"true\";\nUnattended-Upgrade::Automatic-Reboot-Time \"now\";\n")
	} else {
		conf.WriteString("Unattended-Upgrade::Automatic-Reboot \"false\";\n")
	}
	return []AutoFile{
		{Path: aptOwnConf, Content: conf.String()},
		{Path: "/etc/systemd/system/" + aptRunTimer + ".d/" + aptDropIn,
			Content: "# Written by qhost.\n[Timer]\nOnCalendar=\nOnCalendar=" + calendar + "\nRandomizedDelaySec=0\nPersistent=false\n"},
		{Path: "/etc/systemd/system/apt-daily-upgrade.service.d/" + aptDropIn,
			Content: "# Written by qhost.\n[Unit]\nWants=" + aptHolder + "\nAfter=" + aptHolder + "\n"},
	}
}

var (
	aptValueRe  = regexp.MustCompile(`^\s*APT::Periodic::(Update-Package-Lists|Unattended-Upgrade)\s+"([^"]*)"\s*;`)
	aptRebootRe = regexp.MustCompile(`^\s*Unattended-Upgrade::Automatic-Reboot\s+"([^"]*)"\s*;`)
	aptSelectRe = regexp.MustCompile(`^// Written by qhost\. select: (\w+)$`)
)

func (apt) AutoUpdates(ctx context.Context, env Env) (AutoUpdates, error) {
	spec := aptAutoSpec
	a := AutoUpdates{Package: spec.Package, Timers: []TimerState{}}
	a.Installed = aptInstalled(env.FS, spec.Package)
	for _, unit := range spec.Timers {
		a.Timers = append(a.Timers, readTimer(ctx, env, unit))
	}
	a.Periodic = readPeriodic(env.FS, "etc/apt/apt.conf.d/20auto-upgrades")
	_, err := fs.Stat(env.FS, "etc/apt/apt.conf.d/50unattended-upgrades")
	a.PackageConfig = err == nil
	own := readPeriodicValues(env.FS, strings.TrimPrefix(aptOwnConf, "/"))
	if own.found {
		a.Own = &AutoSettings{Select: own.sel, Reboot: own.reboot}
		if v, ok := own.values["Unattended-Upgrade"]; ok {
			a.Periodic["Unattended-Upgrade"] = v
		}
	}
	_, err = fs.Stat(env.FS, "etc/systemd/system/"+aptRunTimer+".d/"+aptDropIn)
	a.OwnTimer = err == nil
	run := a.Timers[len(a.Timers)-1]
	a.Active = a.Installed && run.Active == "active" && a.Periodic["Unattended-Upgrade"] != "" && a.Periodic["Unattended-Upgrade"] != "0"
	return a, nil
}

var aptAutoSpec = apt{}.AutoSpec()

func readTimer(ctx context.Context, env Env, unit string) TimerState {
	t := TimerState{Unit: unit}
	out, err := env.Run(ctx, "systemctl", "show", "-p", "ActiveState", "-p", "UnitFileState", "--", unit)
	if err != nil {
		return t // no systemd: the state stays unknown
	}
	for _, line := range strings.Split(string(out), "\n") {
		switch k, v, _ := strings.Cut(line, "="); k {
		case "ActiveState":
			t.Active = v
		case "UnitFileState":
			t.Enabled = v
		}
	}
	return t
}

func aptInstalled(fsys fs.FS, pkg string) bool {
	f, err := fsys.Open("var/lib/dpkg/status")
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	current := ""
	for sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "Package: "); ok {
			current = name
		} else if st, ok := strings.CutPrefix(line, "Status: "); ok && current == pkg {
			return strings.HasSuffix(st, " installed") && !strings.HasPrefix(st, "deinstall") && !strings.HasPrefix(st, "purge")
		}
	}
	return false
}

type aptValues struct {
	found, reboot bool
	sel           string
	values        map[string]string
}

func readPeriodic(fsys fs.FS, path string) map[string]string {
	return readPeriodicValues(fsys, path).values
}

// readPeriodicValues reads the settings of one apt.conf.d file that qhost shows. Comment lines never match.
func readPeriodicValues(fsys fs.FS, path string) aptValues {
	v := aptValues{values: map[string]string{}}
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return v
	}
	v.found = true
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if m := aptValueRe.FindStringSubmatch(line); m != nil {
			v.values[m[1]] = m[2]
		}
		if m := aptRebootRe.FindStringSubmatch(line); m != nil {
			v.reboot = m[1] == "true"
		}
		if m := aptSelectRe.FindStringSubmatch(line); m != nil {
			v.sel = m[1]
		}
	}
	return v
}
