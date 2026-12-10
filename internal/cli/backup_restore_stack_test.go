package cli

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// The host part cannot import the dumps, so it names their folders itself.
func TestTheRestoreOfAStackFindsTheDumpsWhereTheDeployServiceKeepsThem(t *testing.T) {
	if hostchange.DeployDumpDir != filepath.Join(service.DefaultStateDir, dbdump.DirName) ||
		hostchange.DeployStageDir != filepath.Join(service.DefaultStateDir, dbdump.StageDirName) {
		t.Errorf("the host part names %s and %s", hostchange.DeployDumpDir, hostchange.DeployStageDir)
	}
}

func useRestoreParts(t *testing.T, p control.RestoreParts, err error) {
	t.Helper()
	old := restoreParts
	restoreParts = func(context.Context, string) (control.RestoreParts, error) { return p, err }
	t.Cleanup(func() { restoreParts = old })
}

func TestBackupRestoreStackTakesThePartsFromTheDeployService(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	useRestoreParts(t, control.RestoreParts{Stack: "shop", Way: control.DumpWayDump, Folders: []string{"/srv/stacks/shop/data"},
		Volumes: []control.RestoreVolume{{Name: "shop_db", Mountpoint: "/var/lib/docker/volumes/shop_db/_data"}},
		Dumps:   []control.RestoreDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}}, nil)
	if code, _, errOut := run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := []string{"disk", "0123abcd", "shop", "way=dump", "folder=/srv/stacks/shop/data", "volume=shop_db", "dump=postgresql/db/db.sql"}
	if !slices.Equal(got[hostchange.ActionBackupRestoreStack], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupRestoreStack], want)
	}
}

func TestBackupRestoreStackRefusesAStackTheSystemEngineDoesNotHave(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	useRestoreParts(t, control.RestoreParts{}, control.NewError(control.CodeNoSuchStack, "no such stack"))
	code, _, errOut := run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--confirm")
	if code == 0 || !strings.Contains(errOut, "rootless") || got[hostchange.ActionBackupRestoreStack] != nil {
		t.Errorf("code %d, stderr %q, args %q", code, errOut, got[hostchange.ActionBackupRestoreStack])
	}
	useRestoreParts(t, control.RestoreParts{Way: control.DumpWayFiles,
		Volumes: []control.RestoreVolume{{Name: "shop_db", Mountpoint: "/mnt/docker/shop_db"}}}, nil)
	if code, _, _ := run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--confirm"); code == 0 || got[hostchange.ActionBackupRestoreStack] != nil {
		t.Errorf("a volume outside the folder of the volumes was taken: %d", code)
	}
}

func TestBackupRestoreStackTakesAStackWithADumpOnly(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	useRestoreParts(t, control.RestoreParts{Stack: "shop", Way: control.DumpWayDump, AnonymousVolumes: true,
		Dumps: []control.RestoreDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}}, nil)
	if code, _, errOut := run(t, "backup", "restore-stack", "disk", "0123abcd", "shop", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := []string{"disk", "0123abcd", "shop", "way=dump", "dump=postgresql/db/db.sql", "anonymous=yes"}
	if !slices.Equal(got[hostchange.ActionBackupRestoreStack], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupRestoreStack], want)
	}
}
