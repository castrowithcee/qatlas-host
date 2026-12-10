package cli

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
)

func TestBackupRestoreNamesThePlaceFirstAndTheOldPlaceByDefault(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	if code, _, errOut := run(t, "backup", "restore", "disk", "0123abcd", "/etc/hosts", "/srv/app", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if want := []string{"disk", "0123abcd", "/", "/etc/hosts", "/srv/app"}; !slices.Equal(got[hostchange.ActionBackupRestoreFiles], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupRestoreFiles], want)
	}
	if code, _, errOut := run(t, "backup", "restore", "disk", "0123abcd", "/etc/hosts", "--to", "/srv/back", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if want := []string{"disk", "0123abcd", "/srv/back", "/etc/hosts"}; !slices.Equal(got[hostchange.ActionBackupRestoreFiles], want) {
		t.Errorf("args %q, want %q", got[hostchange.ActionBackupRestoreFiles], want)
	}
}

func TestBackupRestoreNeedsAPathAndStopsWithoutConfirm(t *testing.T) {
	got, _ := useRegularBackupActions(t)
	if code, _, _ := run(t, "backup", "restore", "disk", "0123abcd", "--confirm"); code == 0 {
		t.Error("a restore without a path ran")
	}
	if code, _, _ := run(t, "backup", "restore", "disk", "0123abcd", "/etc/hosts"); code != 2 {
		t.Errorf("without --confirm the exit code is %d, want 2", code)
	}
	if code, _, errOut := run(t, "backup", "browse", "disk", "0123abcd", "/etc", "--confirm"); code != 0 {
		t.Fatalf("browse: %d %s", code, errOut)
	}
	if want := []string{"disk", "0123abcd", "/etc"}; !slices.Equal(got[hostchange.ActionBackupBrowse], want) {
		t.Errorf("browse args %q", got[hostchange.ActionBackupBrowse])
	}
}

func TestRestoreGuardPathsAreThoseOfTheVault(t *testing.T) {
	if hostchange.VaultDropIn != hostvault.DropInPath || hostchange.VaultKey != hostvault.MachineKeyPath {
		t.Error("the restore guards other paths than the vault uses")
	}
}
