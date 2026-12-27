package hostchange

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func backupCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"backup.add-target": func(t *testing.T) cutHost {
			_, in := backupInput(t, "", backuptarget.Access{})
			return backupCut(t, ActionBackupAddTarget, in)
		},
		"backup.attach-target": func(t *testing.T) cutHost {
			key, _ := backupInput(t, "", backuptarget.Access{})
			in, err := json.Marshal(backuptarget.Input{Key: key})
			if err != nil {
				t.Fatal(err)
			}
			return backupCut(t, ActionBackupAttachTarget, in)
		},
		"backup.adopt, cron": func(t *testing.T) cutHost {
			f := newAdoptFixture(t)
			f.write(t, "/etc/cron.d/restic", cronFile)
			return adoptCut(t, f)
		},
		"backup.adopt, timer": func(t *testing.T) cutHost {
			f := newAdoptFixture(t)
			f.write(t, "/etc/systemd/system/nightly.timer", "[Timer]\nOnCalendar=daily\n")
			f.write(t, "/etc/systemd/system/nightly.service", "[Service]\nExecStart=/usr/bin/borg create "+borgRepo+"::old-{now} /etc\n")
			f.w.enabled["nightly.timer"] = true
			return adoptCut(t, f)
		},
		"updates.auto-setup":                  func(t *testing.T) cutHost { return autoCut(t, true) },
		"updates.auto-setup, package missing": func(t *testing.T) cutHost { return autoCut(t, false) },
		"route.add, stack":                    routeCut(false, ActionRouteAdd, "b.example.org", "internal", "stack", "blog", "app", "80"),
		"route.add, host":                     routeCut(false, ActionRouteAdd, "b.example.org", "internal", "host", "8080"),
		"route.add, firewalld":                routeCut(true, ActionRouteAdd, "b.example.org", "internal", "host", "8080"),
		"route.remove, stack":                 routeCut(false, ActionRouteRemove, appHost),
		"route.remove, host":                  routeCut(false, ActionRouteRemove, "host.example.org"),
		"route.remove, firewalld":             routeCut(true, ActionRouteRemove, "host.example.org"),
		"route.sync":                          routeCut(false, ActionRouteSync),
	}
}

// listed is the list of the targets, which stays empty as a file.
func listed(t *testing.T) string {
	t.Helper()
	st, err := readBackupTargets()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%+v\n", st.Targets)
}

func backupCut(t *testing.T, action string, input []byte) cutHost {
	f := newBackupFixture(t)
	h := voluntary(f.runner, f.dir, action, string(input), "disk", string(backuptarget.KindLocal), "path=/srv/restic-repo")
	h.state = func(t *testing.T) string { return listed(t) + files(t, f.w.credDir) }
	return h
}

// adoptCut leaves the settings of the regular backup out, which the undo keeps.
func adoptCut(t *testing.T, f *adoptFixture) cutHost {
	in, err := json.Marshal(backuptarget.Input{Key: f.w.repoKey})
	if err != nil {
		t.Fatal(err)
	}
	args := BackupAdoptArgs(f.finding(t), "old", []string{"mon"}, 90, "UTC", backuptarget.Target{Kind: backuptarget.KindLocal, Path: borgRepo})
	h := voluntary(f.runner, f.w.root, ActionBackupAdopt, string(in), args...)
	h.state = func(t *testing.T) string {
		out := listed(t) + files(t, f.w.credDir)
		for _, d := range []string{"/etc/systemd/system", "/etc/cron.d"} {
			out += files(t, f.host.path(d))
		}
		return out + fmt.Sprintln(f.w.enabled["nightly.timer"], f.w.enabled[backuprun.TimerUnit], f.w.enabled[backuprun.CheckTimerUnit])
	}
	return h
}

func autoCut(t *testing.T, installed bool) cutHost {
	f := newAutoFixture(t, installed)
	f.write(t, aptConf, "// an older file of qhost, longer than the one that comes, with a line more\n// and another line\n")
	f.timers["apt-daily.timer"] = [2]string{"active", "enabled"}
	r := weekdays
	r.Install = !installed
	h := voluntary(f.runner, f.root, ActionUpdatesAutoSetup, "", AutoSetupArgs(r)...)
	h.state = func(t *testing.T) string {
		status, _ := f.read(statusFile)
		return folders(t, f.path("/etc")) + files(t, f.path("/etc")) + fmt.Sprint(f.timers, status == pkgStatus)
	}
	return h
}

// routeCut is a host with a route to a stack and one to the host, on which the action runs.
func routeCut(firewalld bool, action string, args ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		w := newRouteWorld(t, true)
		SetRouteGateway(routes.ProxyGateway)
		state := func() string { return w.ufw.rules() }
		if firewalld {
			f := w.useFirewalld()
			state = func() string { return files(t, f.root) + fmt.Sprint(f.rich) }
		}
		w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
		w.mustApply(ActionRouteAdd, "host.example.org", "internal", "host", "9090")
		h := voluntary(w.runner, w.f.root, action, "", args...)
		if action == ActionRouteSync { // a file that the sync writes again
			if err := os.Remove(w.f.root + "/" + appFile); err != nil {
				t.Fatal(err)
			}
		}
		h.state = func(t *testing.T) string {
			if action == ActionRouteSync {
				return state()
			}
			return files(t, w.f.root) + state() + fmt.Sprint(len(w.f.dirty("traefik")))
		}
		return h
	}
}
