package hostchange

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

func TestReadSnapshotRecord(t *testing.T) {
	restoreTargets(t)
	old := sourceOutput
	t.Cleanup(func() { sourceOutput = old })
	withFile := true
	sourceOutput = func(_ context.Context, argv []string) ([]byte, error) {
		line := strings.Join(argv, " ")
		switch {
		case strings.Contains(line, " ls ") || strings.Contains(line, " list "):
			if withFile && strings.Contains(line, backuprun.StagingDir[1:]) {
				return []byte("-rw- 0 0 9 " + backuprun.DescriptionPath[1:] + "\n"), nil
			}
			return []byte("\n"), nil
		case strings.Contains(line, "host.json"):
			return []byte(`{"format":1}`), nil
		}
		return nil, errors.New("unexpected " + line)
	}
	rec, err := ReadSnapshotRecord(context.Background(), "disk", "0123abcd")
	if err != nil || string(rec.Description) != `{"format":1}` {
		t.Fatalf("%q, %v", rec.Description, err)
	}
	withFile = false
	if rec, err = ReadSnapshotRecord(context.Background(), "disk", "0123abcd"); err != nil || rec.Description != nil {
		t.Fatalf("a snapshot without a description: %q, %v", rec.Description, err)
	}
	if _, err = ReadSnapshotRecord(context.Background(), "nobody", "0123abcd"); err == nil {
		t.Error("a target that does not exist")
	}
	if _, err = ReadSnapshotRecord(context.Background(), "disk", "--bad"); err == nil {
		t.Error("a snapshot that is no ID")
	}
}

func TestSourceOutputStopsAtItsLimit(t *testing.T) {
	_, err := sourceOutput(context.Background(), []string{"head", "-c", "9000000", "/dev/zero"})
	if !errors.Is(err, ErrSourceTooLarge) {
		t.Fatalf("%v", err)
	}
	out, err := sourceOutput(context.Background(), []string{"echo", "ok"})
	if err != nil || string(out) != "ok\n" {
		t.Fatalf("%q, %v", out, err)
	}
}
