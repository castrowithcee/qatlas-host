package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestHostSwitchRoundTripAndMissingFileMeansOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etc", "backup.json")
	if off, ok, err := ReadHostSwitch(path); off || ok || err != nil {
		t.Fatalf("missing = %v %v %v", off, ok, err)
	}
	if err := WriteHostSwitch(path, false); err != nil {
		t.Fatal(err)
	}
	if !HostOff(path, nil) {
		t.Fatal("off was not read")
	}
	b, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if !strings.Contains(string(b), `"schema": 1`) || info.Mode().Perm() != 0o644 {
		t.Fatalf("file = %s, mode %v", b, info.Mode())
	}
	if err := WriteHostSwitch(path, true); err != nil || HostOff(path, nil) {
		t.Fatalf("on: %v", err)
	}
}

func TestHostSwitchWithAnUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", hostSchema, `"backups":false`) {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "etc", "backup.json")
			formatnumtest.Seed(t, path, doc)
			formatnumtest.Refused(t, WriteHostSwitch(path, true), path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestAnUnusableHostSwitchLeavesBackupsOnAndWarns(t *testing.T) {
	for _, doc := range []string{`{"schema":1}`, `{"schema":1,"backups":false,"x":1}`, `{"schema":1,"backups":"no"}`} {
		path := filepath.Join(t.TempDir(), "etc", "backup.json")
		formatnumtest.Seed(t, path, doc)
		var warned error
		if HostOff(path, func(err error) { warned = err }) || !errors.Is(warned, ErrHostFile) {
			t.Fatalf("%s: warned = %v", doc, warned)
		}
		if err := WriteHostSwitch(path, false); !errors.Is(err, ErrHostFile) {
			t.Fatalf("%s: write err = %v", doc, err)
		}
		formatnumtest.Unchanged(t, path, doc)
	}
}
