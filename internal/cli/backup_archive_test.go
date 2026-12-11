package cli

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func writeTestTar(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for n, c := range files {
		if err := tw.WriteHeader(&tar.Header{Name: n, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(c)), Uid: 7, Gid: 8}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(c))
	}
	_ = tw.Close()
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestBackupExportTakesTheTargetTheSnapshotTheFileAndAPath(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	if code, _, errOut := run(t, "backup", "export", "disk", "0123abcd", "/srv/out.zip", "--path", "/srv/app", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if want := []string{"disk", "0123abcd", "/srv/out.zip", "/srv/app"}; !slices.Equal(got[hostchange.ActionBackupExport], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupExport], want)
	}
	if code, _, _ := run(t, "backup", "export", "disk", "0123abcd", "--confirm"); code == 0 {
		t.Error("an export without a file ran")
	}
	if code, _, _ := run(t, "backup", "export", "disk", "0123abcd", "/srv/out.tar"); code != 2 {
		t.Errorf("without --confirm the exit code is %d, want 2", code)
	}
}

func TestBackupImportNamesThePlaceFirstAndTheOldPlaceByDefault(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	if code, _, errOut := run(t, "backup", "import", "/srv/in.tar", "/etc/hosts", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if want := []string{"/srv/in.tar", "/", "/etc/hosts"}; !slices.Equal(got[hostchange.ActionBackupImportFiles], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupImportFiles], want)
	}
	if code, _, errOut := run(t, "backup", "import", "/srv/in.tar", "/", "--to", "/srv/back", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if want := []string{"/srv/in.tar", "/srv/back", "/"}; !slices.Equal(got[hostchange.ActionBackupImportFiles], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupImportFiles], want)
	}
	if code, _, _ := run(t, "backup", "import", "/srv/in.tar", "--confirm"); code == 0 {
		t.Error("an import without a path ran")
	}
}

func TestBackupImportStackTakesThePartsFromTheDeployService(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	useRestoreParts(t, control.RestoreParts{Stack: "shop", Way: control.DumpWayDump, Folders: []string{"/srv/stacks/shop/data"},
		Dumps: []control.RestoreDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}}, nil)
	if code, _, errOut := run(t, "backup", "import-stack", "/srv/in.tar", "shop", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := []string{"/srv/in.tar", "shop", "way=dump", "folder=/srv/stacks/shop/data", "dump=postgresql/db/db.sql"}
	if !slices.Equal(got[hostchange.ActionBackupImportStack], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupImportStack], want)
	}
	useRestoreParts(t, control.RestoreParts{}, context.Canceled)
	got[hostchange.ActionBackupImportStack] = nil
	if code, _, _ := run(t, "backup", "import-stack", "/srv/in.tar", "shop", "--confirm"); code == 0 || got[hostchange.ActionBackupImportStack] != nil {
		t.Errorf("an import without parts ran: %d", code)
	}
}

func TestBackupArchiveListsTheEntriesWithoutRoot(t *testing.T) {
	useHostFixture(t, 1000)
	file := writeTestTar(t, "in.tar", map[string]string{"etc/hosts": "h"})
	code, out, errOut := run(t, "backup", "archive", file, "/etc/hosts")
	if code != 0 || !strings.Contains(out, "/etc/hosts") || !strings.Contains(out, "7:8") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, _ := run(t, "backup", "archive", file, "/missing"); code == 0 {
		t.Error("a path the archive lacks was accepted")
	}
	if code, _, _ := run(t, "backup", "archive", writeTestTar(t, "bad.tar", map[string]string{"../x": "x"})); code == 0 {
		t.Error("an archive that leads out was accepted")
	}
}
