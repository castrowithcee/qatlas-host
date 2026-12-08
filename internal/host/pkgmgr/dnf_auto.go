package pkgmgr

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"regexp"
	"strings"
)

// dnf-automatic is the same package, units and options on Rocky Linux and AlmaLinux 9 and 10 (dnf 4 in both).
// Its program takes the settings file as an argument, so qhost writes a settings file of its own and points the
// service at it with a drop-in. The file of the package is never changed: dnf4 reads one file only, no drop-ins.
const (
	dnfAutoPackage = "dnf-automatic"
	dnfAutoTimer   = "dnf-automatic.timer"
	dnfPackageConf = "/etc/dnf/automatic.conf"
	dnfOwnConf     = "/etc/dnf/qhost-automatic.conf"
	dnfDropIn      = "50-qhost.conf"
)

// dnfAutoVariants are the other timers of the package: each runs the same program with a command line option
// that forces its way (install, download only, notify only) over the settings file.
var dnfAutoVariants = []string{"dnf-automatic-install.timer", "dnf-automatic-download.timer", "dnf-automatic-notifyonly.timer"}

func (dnf) AutoSpec() AutoSpec {
	install, _ := dnf{}.Commands(OpInstall, []string{dnfAutoPackage})
	remove, _ := dnf{}.Commands(OpRemove, []string{dnfAutoPackage})
	return AutoSpec{
		Package:  dnfAutoPackage,
		Timers:   []string{dnfAutoTimer},
		RunTimer: dnfAutoTimer,
		Variants: dnfAutoVariants,
		Install:  install[0],
		Remove:   remove[0],
		Files:    dnfAutoFiles,
	}
}

// dnfAutoFiles returns the settings file, which lists only what qhost decides (the other settings keep the
// defaults of dnf-automatic, and the output goes to the journal instead of a mail), and the two drop-ins of the
// timer and the service. The timer and the settings file are written like the files of apt, so a file keeps
// the label of its folder.
func dnfAutoFiles(set AutoSettings, calendar string) []AutoFile {
	upgrade, reboot, command := "default", "never", ""
	if set.Select == SelectSecurity {
		upgrade = "security"
	}
	if set.Reboot {
		reboot = "when-needed"
		command = "reboot_command = shutdown -r now \"Rebooting after applying package updates\"\n"
	}
	conf := "# Written by qhost.\n[commands]\nupgrade_type = " + upgrade + "\nrandom_sleep = 0\ndownload_updates = yes\n" +
		"apply_updates = yes\nreboot = " + reboot + "\n" + command + "[emitters]\nemit_via = stdio\n"
	return []AutoFile{
		{Path: dnfOwnConf, Content: conf},
		{Path: "/etc/systemd/system/" + dnfAutoTimer + ".d/" + dnfDropIn,
			Content: "# Written by qhost.\n[Timer]\nOnCalendar=\nOnCalendar=" + calendar + "\nRandomizedDelaySec=0\nPersistent=false\n"},
		{Path: "/etc/systemd/system/dnf-automatic.service.d/" + dnfDropIn,
			Content: "# Written by qhost.\n[Unit]\nWants=" + aptHolder + "\nAfter=" + aptHolder + "\n" +
				"[Service]\nExecStart=\nExecStart=/usr/bin/dnf-automatic " + dnfOwnConf + " --timer\n"},
	}
}

var dnfValueRe = regexp.MustCompile(`^\s*(upgrade_type|reboot|apply_updates)\s*=\s*(\S+)\s*$`)

// readDnfConf reads the three settings qhost shows from a dnf-automatic file; comment lines never match.
func readDnfConf(fsys fs.FS, path string) (values map[string]string, found bool) {
	values = map[string]string{}
	data, err := fs.ReadFile(fsys, strings.TrimPrefix(path, "/"))
	if err != nil {
		return values, false
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if m := dnfValueRe.FindStringSubmatch(sc.Text()); m != nil {
			values[m[1]] = m[2]
		}
	}
	return values, true
}

func (dnf) AutoUpdates(ctx context.Context, env Env) (AutoUpdates, error) {
	spec := dnf{}.AutoSpec()
	a := AutoUpdates{Package: spec.Package, Timers: []TimerState{}, Periodic: map[string]string{}}
	_, err := env.Run(ctx, "rpm", "-q", "--queryformat", "%{NAME}\n", spec.Package)
	a.Installed = err == nil
	for _, unit := range spec.Timers {
		a.Timers = append(a.Timers, readTimer(ctx, env, unit))
	}
	for _, unit := range spec.Variants {
		a.Variants = append(a.Variants, readTimer(ctx, env, unit))
	}
	pkg, found := readDnfConf(env.FS, dnfPackageConf)
	a.PackageConfig = found
	if v, ok := pkg["apply_updates"]; ok {
		a.Periodic["apply_updates"] = v
	}
	if own, found := readDnfConf(env.FS, dnfOwnConf); found {
		a.Own = &AutoSettings{Select: SelectAll, Reboot: own["reboot"] == "when-needed" || own["reboot"] == "when-changed"}
		if own["upgrade_type"] == "security" {
			a.Own.Select = SelectSecurity
		}
		if v, ok := own["apply_updates"]; ok {
			a.Periodic["apply_updates"] = v
		}
	}
	_, err = fs.Stat(env.FS, "etc/systemd/system/"+dnfAutoTimer+".d/"+dnfDropIn)
	a.OwnTimer = err == nil
	on, _ := a.RunSwitch()
	a.Active = a.Installed && a.Timers[0].Active == "active" && on
	if a.Own == nil && a.Installed {
		// Without qhost's file, a running variant is the existing setup.
		for _, v := range a.Variants {
			a.Active = a.Active || v.Active == "active"
		}
	}
	return a, nil
}

var dnfAutoSpec = dnf{}.AutoSpec()
