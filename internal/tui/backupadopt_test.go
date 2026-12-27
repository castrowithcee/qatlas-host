package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func adoptModel(t *testing.T, lang i18n.Lang, res control.HostBackupResult) (*Model, *fakeRoot) {
	t.Helper()
	m, f := regularModel(t, lang, wideWidth, 40, res)
	m.bk.reg.foreignSrc = func() backupforeign.Result {
		return backupforeign.Result{Findings: []backupforeign.Finding{
			{ID: "aa0123456789", Tool: "restic", Trigger: backupforeign.TriggerCron, Source: "/etc/cron.d/backup", Repository: "/srv/repo"},
			{ID: "bb0123456789", Tool: "borg", Trigger: backupforeign.TriggerTimer, Source: "borg.timer"}}}
	}
	send(m, "R")
	return m, f
}

func TestAdoptTakesOverAFoundBackupWithTheKeyOnStandardInputOnly(t *testing.T) {
	key := randomSecret(t)
	m, f := adoptModel(t, i18n.English, control.HostBackupResult{})
	f.report = appliedReport(hostchange.ActionBackupAdopt)
	send(m, "W")
	if m.set.form == nil || m.set.form.kind != formBackupAdopt {
		t.Fatalf("no form: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	send(m, seq(keys("down"), typed("old"), keys("ctrl+s"))...)
	if m.set.form == nil || m.set.form.kind != formBackupAccess {
		t.Fatalf("no access form:\n%s", m.render())
	}
	send(m, seq(typed("/srv/repo"), keys("ctrl+s"))...)
	if m.set.form == nil || m.set.form.kind != formBackupAdoptKey {
		t.Fatalf("no key form:\n%s", m.render())
	}
	send(m, seq(typed(key), keys("ctrl+s"))...)
	screen := flat(m.render())
	if m.modal == nil || !strings.Contains(screen, "Take over the backup aa0123456789") || !strings.Contains(screen, "starts it again") {
		t.Fatalf("no question: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	noLeak(t, m.render(), key)
	send(m, "y")
	if len(f.stdins) != 1 {
		t.Fatalf("runs %d:\n%s", len(f.stdins), m.render())
	}
	var in backuptarget.Input
	if err := json.Unmarshal(f.stdins[0], &in); err != nil || in.Key != key {
		t.Fatalf("the key is not on standard input: %v", err)
	}
	if args := f.bgs[0].Args; slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, key) }) || !slices.Contains(args, hostchange.ActionBackupAdopt) {
		t.Fatalf("arguments %q", args)
	}
	noLeak(t, m.render(), key)
}

func TestAdoptGivesBorgItsToolAndRefusesItOnS3AndASwitchedOnBackup(t *testing.T) {
	key := randomSecret(t)
	m, f := adoptModel(t, i18n.English, control.HostBackupResult{})
	f.report = appliedReport(hostchange.ActionBackupAdopt)
	send(m, "W", "pick:next", "down")
	send(m, seq(typed("old"), keys("down", "pick:next", "pick:next", "pick:next", "ctrl+s"))...)
	if m.set.form == nil || m.set.form.kind != formBackupAdopt || !strings.Contains(flat(m.render()), "taken over by a folder on this host or an SSH server") {
		t.Fatalf("borg went on to S3:\n%s", m.render())
	}
	send(m, seq(keys("pick:prev", "pick:prev", "pick:prev", "ctrl+s"), typed("/srv/borg"), keys("ctrl+s"), typed(key), keys("ctrl+s"))...)
	send(m, "y")
	if len(f.bgs) != 1 || !slices.Contains(f.bgs[0].Args, "tool=borg") || !slices.Contains(f.bgs[0].Args, "bb0123456789") {
		t.Fatalf("runs %+v:\n%s", f.bgs, m.render())
	}
	m, _ = adoptModel(t, i18n.English, regularOn())
	send(m, "W")
	if m.set.form != nil || !strings.Contains(toldNotice(m), "Switch it off first") {
		t.Fatalf("form while on: %q", toldNotice(m))
	}
}
