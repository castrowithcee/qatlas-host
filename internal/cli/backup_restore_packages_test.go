package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

func TestBackupRestorePackagesShowsTheEntriesAndChangesNothingUnconfirmed(t *testing.T) {
	useHostFixture(t, 0)
	data, _ := json.Marshal(hostdescription.Description{Format: 1,
		Software: hostdescription.Software{PackageManager: "apt", Packages: []string{"htop", "cloud-init"}}})
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	old := restoreHere
	t.Cleanup(func() { restoreHere = old })
	restoreHere = func() pkgmgr.Env {
		return pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}},
			Run: func(context.Context, string, ...string) ([]byte, error) { return nil, nil }}
	}
	code, stdout, _ := run(t, "backup", "restore-packages", "disk", "0123abcd", "--skip", "package:htop", "--output", "json")
	if code != 0 || !strings.Contains(stdout, "left out by you") || !strings.Contains(stdout, "belong to this server") {
		t.Errorf("nothing chosen: code %d, stdout %q", code, stdout)
	}
	if code, stdout, stderr := run(t, "backup", "restore-packages", "disk", "0123abcd", "--add", "package:cloud-init"); code != 2 {
		t.Errorf("adding what is never taken: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
