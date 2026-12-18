package hostchange

import (
	"context"
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

func TestServicesOfAnEarlierReleaseAreRenewedToKeepToTheOwnHost(t *testing.T) {
	f := newRegularFixture(t)
	ctx := context.Background()
	if missing, err := f.host.OwnHostMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v while the backup is off", missing, err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	service, check := f.read(t, backuprun.ServicePath), f.read(t, backuprun.CheckServicePath)
	if missing, err := f.host.OwnHostMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v for a new service", missing, err)
	}
	const old = "[Service]\nExecStart=/bin/true\n"
	for _, p := range []string{backuprun.ServicePath, backuprun.CheckServicePath} {
		if err := os.WriteFile(f.host.path(p), []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if missing, err := f.host.OwnHostMissing(); !missing || err != nil {
		t.Fatalf("missing = %v, %v for an old service", missing, err)
	}
	undo, err := f.host.RenewServices(ctx)
	if err != nil || f.read(t, backuprun.ServicePath) != service || f.read(t, backuprun.CheckServicePath) != check {
		t.Fatalf("renew: %v", err)
	}
	if err := undo(ctx); err != nil || f.read(t, backuprun.ServicePath) != old || f.read(t, backuprun.CheckServicePath) != old {
		t.Fatalf("undo: %v", err)
	}
}

func TestServicesOfAnEarlierReleaseAreRenewedToKeepTheCredentials(t *testing.T) {
	f := newRegularFixture(t)
	if missing, err := f.host.KeptCredentialsMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v while the backup is off", missing, err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	for _, p := range []string{backuprun.ServicePath, backuprun.CheckServicePath} {
		if missing, err := f.host.KeptCredentialsMissing(); missing || err != nil {
			t.Fatalf("missing = %v, %v for new services", missing, err)
		}
		if err := os.WriteFile(f.host.path(p), []byte("[Service]\nExecStart=/bin/true\nExecStart=/bin/true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if missing, err := f.host.KeptCredentialsMissing(); !missing || err != nil {
			t.Fatalf("missing = %v, %v for an old %s", missing, err, p)
		}
		if _, err := f.host.RenewServices(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}
