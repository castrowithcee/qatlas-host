package hostchange

import (
	"context"
	"os"
	"strings"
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

// The service of the release before the description keeps its credentials and has the settings of a person, which stay.
func TestAServiceOfAnEarlierReleaseIsRenewedToDescribeTheHost(t *testing.T) {
	f := newRegularFixture(t)
	ctx := context.Background()
	if missing, err := f.host.DescriptionMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v while the backup is off", missing, err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	s := backuprun.NewSettings()
	s.Include, s.Exclude = []string{"/data"}, []string{"/srv/scratch"}
	f.apply(t, ActionBackupSettings, s.Args()...)
	want := f.read(t, backuprun.ServicePath)
	if missing, err := f.host.DescriptionMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v for a new service", missing, err)
	}
	old := strings.Replace(want, "ExecStartPre=-+"+strings.Join(backuprun.DescribeCommand, " ")+"\n", "", 1)
	old = strings.Replace(old, " /usr/local /var/spool/cron ", " ", 1)
	if old == want || os.WriteFile(f.host.path(backuprun.ServicePath), []byte(old), 0o644) != nil {
		t.Fatal("the service of the earlier release could not be made")
	}
	if missing, err := f.host.DescriptionMissing(); !missing || err != nil {
		t.Fatalf("missing = %v, %v for an old service", missing, err)
	}
	undo, err := f.host.RenewService(ctx)
	if got := f.read(t, backuprun.ServicePath); err != nil || got != want || !strings.Contains(got, " /data ") || !strings.Contains(got, "--exclude=/srv/scratch ") {
		t.Fatalf("renew: %v\n%s", err, got)
	}
	if err := undo(ctx); err != nil || f.read(t, backuprun.ServicePath) != old {
		t.Fatalf("undo: %v", err)
	}
}

// The package list of a release before runcon leaves a denial of SELinux; the service is renewed once and keeps the
// settings of a person, and a host without the backup is left alone.
func TestAServiceOfAnEarlierReleaseIsRenewedOnceToListPackagesWithoutADenial(t *testing.T) {
	f := newRegularFixture(t)
	ctx := context.Background()
	if missing, err := f.host.PackageDomainMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v while the backup is off", missing, err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	s := backuprun.NewSettings()
	s.Include, s.Exclude = []string{"/data"}, []string{"/srv/scratch"}
	f.apply(t, ActionBackupSettings, s.Args()...)
	want := f.read(t, backuprun.ServicePath)
	old := want + "ExecStartPre=/bin/sh -c x packages /out rpm --query --all\n"
	if err := os.WriteFile(f.host.path(backuprun.ServicePath), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if missing, err := f.host.PackageDomainMissing(); !missing || err != nil {
		t.Fatalf("missing = %v, %v for an old service", missing, err)
	}
	if _, err := f.host.RenewService(ctx); err != nil || f.read(t, backuprun.ServicePath) != want {
		t.Fatalf("renew: %v", err)
	}
	if missing, err := f.host.PackageDomainMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v after the renewal", missing, err)
	}
}

func TestTheOwnBackupServicesAreToldByTheirContent(t *testing.T) {
	f := newRegularFixture(t)
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	for _, p := range []string{backuprun.ServicePath, backuprun.CheckServicePath} {
		got := f.read(t, p)
		if !f.host.WritesService(p, []byte(got)) || f.host.WritesService(p, []byte(got+"ExecStartPre=/tmp/x\n")) || f.host.WritesService(p+".d/x.conf", []byte(got)) {
			t.Errorf("%s is not told from a changed one", p)
		}
	}
}
