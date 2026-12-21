package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// useCompare makes 'backup compare' read the invented record and this invented server.
func useCompare(t *testing.T, rec hostchange.SnapshotRecord, readErr error) {
	t.Helper()
	oldRec, oldHere := compareRecord, compareHere
	t.Cleanup(func() { compareRecord, compareHere = oldRec, oldHere })
	compareRecord = func(_ context.Context, target, snapshot string) (hostchange.SnapshotRecord, error) {
		if target != "disk" || snapshot != "0123abcd" {
			return hostchange.SnapshotRecord{}, hostchange.Argf("there is no backup target %s", target)
		}
		return rec, readErr
	}
	mem := uint64(4 << 30)
	compareHere = func(context.Context) hostdescription.Description {
		return hostdescription.Description{Format: 1, System: hostdescription.System{Architecture: "amd64"},
			Hardware: hostdescription.Hardware{MemoryBytes: &mem}}
	}
}

func TestBackupCompareInEveryFormat(t *testing.T) {
	useHostFixture(t, 0)
	old := hostdescription.Description{Format: 1, System: hostdescription.System{Architecture: "arm64"}}
	data, _ := json.Marshal(old)
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	for _, format := range []string{"table", "compact", "toon", "json"} {
		code, stdout, stderr := run(t, "backup", "compare", "disk", "0123abcd", "--output", format)
		if code != 0 || stderr != "" || !strings.Contains(stdout, "arm64") || !strings.Contains(stdout, "possible-conflict") || !strings.Contains(stdout, "Machine ID") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", format, code, stdout, stderr)
		}
	}
}

func TestBackupCompareWithoutOrWithDamagedDescription(t *testing.T) {
	useHostFixture(t, 0)
	for name, rec := range map[string]hostchange.SnapshotRecord{
		"none":    {},
		"damaged": {Description: []byte("{not json")},
	} {
		useCompare(t, rec, nil)
		code, stdout, stderr := run(t, "backup", "compare", "disk", "0123abcd", "--output", "json")
		if code != 0 || !strings.Contains(stdout, "no description of its server") || !strings.Contains(stdout, "not known whether") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
	}
	useCompare(t, hostchange.SnapshotRecord{Description: []byte("x")}, hostchange.ErrSourceTooLarge)
	if code, stdout, _ := run(t, "backup", "compare", "disk", "0123abcd", "--output", "json"); code != 0 || !strings.Contains(stdout, "larger than the limit") {
		t.Errorf("too large: code %d, stdout %q", code, stdout)
	}
}

func TestBackupCompareRefusals(t *testing.T) {
	useCompare(t, hostchange.SnapshotRecord{}, nil)
	useHostFixture(t, 1000)
	if code, _, stderr := run(t, "backup", "compare", "disk", "0123abcd"); code == 0 || !strings.Contains(stderr, "root") {
		t.Errorf("without root: code %d, stderr %q", code, stderr)
	}
	useHostFixture(t, 0)
	if code, _, stderr := run(t, "backup", "compare", "nobody", "0123abcd"); code == 0 || !strings.Contains(stderr, "no backup target") {
		t.Errorf("unknown target: code %d, stderr %q", code, stderr)
	}
	useCompare(t, hostchange.SnapshotRecord{}, errors.New("connection lost"))
	if code, _, stderr := run(t, "backup", "compare", "disk", "0123abcd"); code == 0 || !strings.Contains(stderr, "could not be read") {
		t.Errorf("unreadable: code %d, stderr %q", code, stderr)
	}
}
