package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// standInRestoreStack replaces the plan of the restore of a stack and the parts the deploy service names.
func standInRestoreStack(t *testing.T, m *Model, parts []string, err error) {
	t.Helper()
	r := hostchange.NewRegistry()
	if rerr := r.Register(hostchange.Definition{ID: hostchange.ActionBackupRestoreStack, Plan: func([]string, []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Sentence: "demo", Commands: []hostchange.Command{{Argv: []string{"stack-restore-stop", "shop"}, Builtin: true}},
			NotReversible: "demo"}, nil
	}}); rerr != nil {
		t.Fatal(rerr)
	}
	m.hostReg = r
	m.bk.reg.stackArgs = func(_ context.Context, target, snapshot, stack string) ([]string, error) {
		return append([]string{target, snapshot, stack}, parts...), err
	}
}

func TestRegularBackupRestoreStackNamesEveryPlaceAndDatabase(t *testing.T) {
	m, f := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInRestoreStack(t, m, []string{"way=dump", "folder=/srv/stacks/shop/data", "volume=shop_db", "dump=postgresql/db/db.sql"}, nil)
	f.report = appliedReport(hostchange.ActionBackupRestoreStack)
	send(m, "s")
	if m.set.form == nil || m.set.form.kind != formBackupRestoreStack {
		t.Fatalf("no form: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	send(m, seq(typed("shop"), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"Restore the stack shop from the snapshot a1b2c3d4", "/srv/stacks/shop/data, the volume shop_db", "postgresql in db", "stays stopped"} {
		if m.modal == nil || !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	args := f.lastArgs(t)
	want := []string{hostchange.ActionBackupRestoreStack, "disk", "a1b2c3d4", "shop", "way=dump", "folder=/srv/stacks/shop/data", "volume=shop_db", "dump=postgresql/db/db.sql"}
	if !slices.Equal(args[len(args)-len(want):], want) {
		t.Fatalf("arguments %q", args)
	}
}

func TestRegularBackupRestoreStackSaysWhyThereIsNoDumpAndShowsARefusal(t *testing.T) {
	m, _ := regularModel(t, i18n.German, wideWidth, 40, regularOn())
	standInRestoreStack(t, m, []string{"way=" + control.DumpWayCommand, "volume=shop_db"}, nil)
	send(m, "s")
	send(m, seq(typed("shop"), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "mit eigenem Befehl, darum gibt es keinen Dump") {
		t.Fatalf("the question does not say why there is no dump:\n%s", screen)
	}
	m, _ = regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInRestoreStack(t, m, []string{"way=dump", "dump=postgresql/db/db.sql", "anonymous=yes"}, nil)
	send(m, "s")
	send(m, seq(typed("shop"), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "no volume of its own") ||
		!strings.Contains(screen, "postgresql in db") || !strings.Contains(screen, "volumes are not restored") {
		t.Fatalf("the question of a stack with a dump only:\n%s", screen)
	}
	m, _ = regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInRestoreStack(t, m, nil, errors.New("the deploy service of the system engine has no stack shop"))
	send(m, "s")
	send(m, seq(typed("shop"), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal != nil || m.set.form == nil || !strings.Contains(screen, "has no stack shop") {
		t.Fatalf("the refusal is not shown in the form:\n%s", screen)
	}
}
