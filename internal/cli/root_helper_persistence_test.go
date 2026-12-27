package cli

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
)

func TestOwnUnitFilesAreToldByContent(t *testing.T) {
	const system = "/etc/systemd/system/"
	env := pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}}}
	own := ownUnitFiles{env: env, backup: hostchange.BackupHost{Root: t.TempDir(), Env: env}}
	calendar := "Mon,Sun *-*-* 03:30:00 Europe/Berlin"
	files := fixedUnitFiles()
	files[backuprun.TimerPath] = backuprun.Timer(calendar)
	files[programcheck.TimerPath] = programcheck.Timer(calendar)
	files[filecheck.TimerPath] = filecheck.Timer(calendar)
	for _, f := range pkgmgr.Detect(env).AutoSpec().Files(pkgmgr.AutoSettings{Select: pkgmgr.SelectAll}, calendar) {
		if len(f.Path) > len(system) && f.Path[:len(system)] == system {
			files[f.Path] = f.Content
		}
	}
	files[stackFoldersDropIn] = addEntry(addEntry("", "/srv/stacks"), "/srv/more")
	instance := system + ownunits.Instance(ownunits.Deploy, "demo") + ".d/10-stack-folders.conf"
	files[instance] = addEntry("", "/srv/stacks")
	if len(files) < 14 {
		t.Fatalf("only %d files", len(files))
	}
	for p, content := range files {
		if !own.writes(p, []byte(content)) {
			t.Errorf("%s is not known as the own", p)
		}
		if own.writes(p, []byte(content+"ExecStartPre=/tmp/x\n")) {
			t.Errorf("%s with a further program counts as the own", p)
		}
		if own.writes(system+"other.service", []byte(content)) {
			t.Errorf("the content of %s counts at any path", p)
		}
	}
	for _, p := range []string{system + "qhost-evil.service", system + "qhost.service", system + "ssh.service.d/10-stack-folders.conf", backuprun.ServicePath} {
		if own.writes(p, []byte("[Service]\nReadWritePaths=-/srv \n")) {
			t.Errorf("the name %s is enough", p)
		}
	}
}

// Every unit that ships with qhost has to be known as the own, or the watch reports it after the setup.
func TestEveryShippedUnitIsKnownAsTheOwn(t *testing.T) {
	shipped, err := filepath.Glob("../../packaging/*.service")
	if err != nil || len(shipped) == 0 {
		t.Fatalf("units = %v, %v", shipped, err)
	}
	known := slices.Collect(maps.Values(fixedUnitFiles()))
	for _, p := range shipped {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(known, string(data)) {
			t.Errorf("%s is missing in fixedUnitFiles", filepath.Base(p))
		}
	}
}
