package tui

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// sharedSnapshotsReport is the report of the snapshots of a repository that this host shares with the host db.
const sharedSnapshotsReport = `{"journal_id":"j2","action":"backup.list-snapshots","result":"applied","other_hosts":["db"],"snapshots":[` +
	`{"id":"89abcdef","time":"2026-03-03T01:00:00Z","host":"db","bytes":4096,"added":512},` +
	`{"id":"01234567","time":"2026-03-02T01:00:00Z","host":"web"}]}`

// existingModel is the Backups area whose root answers the set-up and then the list of the snapshots.
func existingModel(t *testing.T, lang i18n.Lang, width, rows int) (*Model, *fakeRoot) {
	t.Helper()
	m, f := backupModel(t, lang, width, rows, testBackupTargets(t), placeholderBackupKey)
	m.loc, m.now = time.UTC, func() time.Time { return regularNow }
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "snapshots") {
			return sharedSnapshotsReport
		}
		return appliedReport(hostchange.ActionBackupAttachTarget)
	}
	return m, f
}

func regularSource(res control.HostBackupResult) func(context.Context) (control.HostBackupResult, error) {
	return func(context.Context) (control.HostBackupResult, error) { return res, nil }
}

// toExistingKey leads through the forms to the key of an existing repository in a folder.
func toExistingKey() []string {
	return seq(keys("n"), typed("old"), keys("down", "down", "down", "pick:next", "ctrl+s"), typed("/srv/backup"), keys("ctrl+s"))
}

func TestBackupTargetWithAnExistingRepositoryAsksForItsKeyAndShowsItsSnapshots(t *testing.T) {
	key := randomSecret(t)
	m, f := existingModel(t, i18n.English, wideWidth, 40)
	send(m, toExistingKey()...)
	if m.set.form == nil || m.set.form.kind != formBackupAttachKey || strings.Contains(m.render(), placeholderBackupKey) {
		t.Fatalf("no form for the key, or a new key shows:\n%s", m.render())
	}
	send(m, seq(typed("short"), keys("ctrl+s"))...)
	if m.modal != nil || !strings.Contains(flat(m.render()), "8 to 4096 characters") {
		t.Fatalf("a short key went on:\n%s", m.render())
	}
	send(m, seq(keys("backspace", "backspace", "backspace", "backspace", "backspace"), typed(key), keys("ctrl+s"))...)
	if m.modal == nil || !strings.Contains(flat(m.render()), "regular backup is not switched on") {
		t.Fatalf("no question:\n%s", m.render())
	}
	noLeak(t, m.render(), key)
	send(m, "y")
	var in backuptarget.Input
	if len(f.stdins) == 0 || json.Unmarshal(f.stdins[0], &in) != nil || in.Key != key {
		t.Fatalf("the key is not on standard input: %d runs", len(f.stdins))
	}
	if args := f.bgs[0].Args; !slices.Contains(args, hostchange.ActionBackupAttachTarget) || strings.Contains(strings.Join(args, " "), key) {
		t.Fatalf("arguments %q", args)
	}
	send(m, "esc")
	screen := flat(m.render())
	for _, want := range []string{"Snapshots in the repository of the target old", "other hosts: db", "89abcdef db 2026-03-03", "01234567 web"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the page lacks %q:\n%s", want, m.render())
		}
	}
	noLeak(t, m.render(), key)
}

func TestSnapshotsReadFromATargetAreRestoredFromItUntilThePageIsReadAgain(t *testing.T) {
	m, f := existingModel(t, i18n.English, wideWidth, 40)
	m.bk.reg.src = regularSource(control.HostBackupResult{})
	send(m, "b", "y")
	if args := f.lastArgs(t); !slices.Equal(args, []string{"target", "snapshots", "--confirm", "--output", "json", "--", "disk"}) {
		t.Fatalf("arguments %q", args)
	}
	if target, id, ok := m.selectedSnapshot(); !ok || target != "disk" || id != "89abcdef" {
		t.Fatalf("selected %q %q %v:\n%s", target, id, ok, m.render())
	}
	send(m, "R")
	if _, _, ok := m.selectedSnapshot(); ok || strings.Contains(m.render(), "89abcdef") {
		t.Fatalf("the snapshots of the target stay:\n%s", m.render())
	}
	f.reports = func([]string) string { return `{"result":"failed","error":"repository does not exist"}` }
	send(m, "tab:backups/targets", "down", "b", "y")
	if m.modal == nil || !strings.Contains(flat(m.render()), "repository does not exist") {
		t.Fatalf("a failed read is not told:\n%s", m.render())
	}
}

func TestGoldenBackupExisting(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _ := existingModel(t, lang, dim[0], dim[1])
				m.bk.reg.src = regularSource(regularOn())
				send(m, toExistingKey()...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "backups.existingkey."+name+"."+size+".golden", screen+"\n")
				send(m, "esc", "b", "y")
				screen = m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "backups.targetsnapshots."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
