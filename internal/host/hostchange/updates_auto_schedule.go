package hostchange

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// TimerDropIn is the drop-in of the run timer that qhost writes, with the root put in front of its path. ok is
// false on a host without a backend for automatic updates.
func (h AutoHost) TimerDropIn(calendar string) (f pkgmgr.AutoFile, spec pkgmgr.AutoSpec, ok bool) {
	be, err := h.backend()
	if err != nil {
		return f, spec, false
	}
	spec = be.AutoSpec()
	// The drop-in does not depend on the setting, so any valid one gives the same file.
	for _, f := range h.files(spec, pkgmgr.AutoSettings{Select: pkgmgr.SelectAll}, calendar) {
		if strings.Contains(f.Path, spec.RunTimer+".d/") {
			return f, spec, true
		}
	}
	return f, spec, false
}

// TimerDropInExists reports whether qhost has set up automatic updates: its drop-in of the run timer exists.
func (h AutoHost) TimerDropInExists() bool {
	f, _, ok := h.TimerDropIn("x")
	if !ok {
		return false
	}
	_, err := os.Lstat(f.Path)
	return err == nil
}

// Reschedule writes the drop-in of the run timer with the new time of the place, reloads systemd and restarts
// the timer. Without the drop-in nothing changes and set is false. The setting (selection, restart) lives in
// other files and stays as it is. It runs as root, from the command that changed the schedule.
func (h AutoHost) Reschedule(ctx context.Context, days []string, start int, zone string) (set bool, err error) {
	calendar, err := pkgmgr.OnCalendar(days, start, zone)
	if err != nil {
		return false, err
	}
	drop, spec, ok := h.TimerDropIn(calendar)
	if !ok {
		return false, nil
	}
	if _, err := os.Lstat(drop.Path); err != nil {
		return false, nil
	}
	return true, Retime(ctx, h.Env, drop.Path, drop.Content, spec.RunTimer, calendar)
}

// Retime writes the timer file at path that qhost wrote with content, reloads systemd, restarts the timer unit,
// so that it takes the new time, and checks that it runs at calendar. It runs as root.
func Retime(ctx context.Context, env pkgmgr.Env, path, content, unit, calendar string) error {
	if err := rewriteFile(path, content); err != nil {
		return err
	}
	if _, err := env.Run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	// systemd refuses the sixth start of a unit within ten seconds, so changes of the schedule in quick succession
	// need its counter cleared. This fails for a unit that is not loaded, which has no counter.
	_, _ = env.Run(ctx, "systemctl", "reset-failed", "--", unit)
	if _, err := env.Run(ctx, "systemctl", "restart", "--", unit); err != nil {
		return err
	}
	return timerAt(ctx, env, unit, calendar)
}

// timerAt checks that systemd runs the timer unit at calendar.
func timerAt(ctx context.Context, env pkgmgr.Env, unit, calendar string) error {
	out, err := env.Run(ctx, "systemctl", "show", "-p", "TimersCalendar", "--", unit)
	if err != nil {
		return err
	}
	if got := pkgmgr.TimersCalendar(string(out)); len(got) != 1 || !pkgmgr.SameCalendar(got[0], calendar) {
		return fmt.Errorf("%s runs at %q, not at %q as set", unit, got, calendar)
	}
	return nil
}
