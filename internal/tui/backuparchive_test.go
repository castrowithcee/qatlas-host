package tui

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// standInArchive replaces the plans of the export and the import, which read the list of the targets and the archive.
func standInArchive(t *testing.T, m *Model, parts []string) {
	t.Helper()
	r := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionBackupExport, hostchange.ActionBackupImportFiles, hostchange.ActionBackupImportStack} {
		if err := r.Register(hostchange.Definition{ID: id, Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "demo", Commands: []hostchange.Command{{Argv: []string{"demo", id}}}, NotReversible: "demo"}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	m.hostReg = r
	m.bk.reg.stackArgs = func(_ context.Context, target, snapshot, stack string) ([]string, error) {
		return append([]string{target, snapshot, stack}, parts...), nil
	}
}

func testArchive(t *testing.T, files ...string) string {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, n := range files {
		if err := tw.WriteHeader(&tar.Header{Name: n, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte("x"))
	}
	_ = tw.Close()
	file := filepath.Join(t.TempDir(), "in.tar")
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestRegularBackupExportAsksWithTheFileAndSaysWhatTheArchiveHolds(t *testing.T) {
	m, f := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInArchive(t, m, nil)
	f.report = appliedReport(hostchange.ActionBackupExport)
	send(m, "X")
	if m.set.form == nil || m.set.form.kind != formBackupExport || !strings.Contains(flat(m.render()), "0600") {
		t.Fatalf("no form or no word on the mode: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	send(m, seq(typed("/srv/out.zip"), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"Export all of it of the snapshot a1b2c3d4", "/srv/out.zip", "secrets of the host", "scp"} {
		if m.modal == nil || !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionBackupExport, "disk", "a1b2c3d4", "/srv/out.zip"}; !slices.Equal(args[len(args)-len(want):], want) {
		t.Fatalf("arguments %q", args)
	}
	m, _ = regularModel(t, i18n.English, wideWidth, 40, regularOn())
	send(m, "X")
	send(m, keys("ctrl+s")...)
	if m.modal != nil || m.set.form == nil {
		t.Errorf("an export without a file was asked:\n%s", m.render())
	}
	m, _ = regularModel(t, i18n.English, wideWidth, 40, control.HostBackupResult{})
	send(m, "X")
	if m.set.form != nil {
		t.Error("an export was offered without a snapshot")
	}
}

func TestRegularBackupImportShowsWhatTheArchiveHoldsThenAsksTheRestore(t *testing.T) {
	file := testArchive(t, "etc/hosts", "srv/app/a")
	m, f := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInArchive(t, m, nil)
	f.report = appliedReport(hostchange.ActionBackupImportFiles)
	send(m, "I")
	if m.set.form == nil || m.set.form.kind != formBackupImport {
		t.Fatalf("no form: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	send(m, seq(typed(file), keys("ctrl+s"))...)
	tall(m)
	screen := shown(m)
	if m.set.form == nil || m.set.form.kind != formBackupImportPick || !strings.Contains(screen, "2 files") {
		t.Fatalf("the archive is not summarised:\n%s", screen)
	}
	send(m, "enter")
	if screen = shown(m); !strings.Contains(screen, "/etc/hosts (file)") || !strings.Contains(screen, "/srv/app/a (file)") {
		t.Fatalf("the entries are not offered:\n%s", screen)
	}
	send(m, seq(keys("enter"), keys("ctrl+s"))...)
	screen = shown(m)
	if m.modal == nil || !strings.Contains(screen, "Restore all of the archive from the archive file") || !strings.Contains(screen, "overwritten") {
		t.Fatalf("no question:\n%s", screen)
	}
}

func TestRegularBackupImportRefusesAnArchiveThatIsNoneAndAStackWithoutPlanner(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInArchive(t, m, nil)
	send(m, "I")
	send(m, seq(typed(filepath.Join(t.TempDir(), "gone.tar")), keys("ctrl+s"))...)
	if m.set.form == nil || m.set.form.kind != formBackupImport || m.modal != nil {
		t.Fatalf("a missing file went on:\n%s", m.render())
	}
	if screen := flat(m.render()); !strings.Contains(screen, "archive") {
		t.Errorf("no cause shown:\n%s", screen)
	}
}

func TestRegularBackupImportStackNamesTheStackPartsAndPassesTheFile(t *testing.T) {
	file := testArchive(t, "srv/stacks/shop/data/a")
	m, f := regularModel(t, i18n.German, wideWidth, 40, regularOn())
	standInArchive(t, m, []string{"way=files", "folder=/srv/stacks/shop/data"})
	f.report = appliedReport(hostchange.ActionBackupImportStack)
	send(m, "I")
	send(m, seq(typed(file), keys("ctrl+s"))...)
	if m.set.form == nil || m.set.form.kind != formBackupImportPick {
		t.Fatalf("no choice:\n%s", m.render())
	}
	send(m, seq(keys("tab", "tab"), typed("shop"), keys("ctrl+s"))...)
	screen := flat(m.render())
	if m.modal == nil || !strings.Contains(screen, "Den Stack shop aus der Archivdatei") || !strings.Contains(screen, "/srv/stacks/shop/data") {
		t.Fatalf("the question lacks the stack or its folder:\n%s", screen)
	}
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionBackupImportStack, file, "shop", "way=files", "folder=/srv/stacks/shop/data"}; !slices.Equal(args[len(args)-len(want):], want) {
		t.Fatalf("arguments %q", args)
	}
}
