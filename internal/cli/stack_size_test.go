package cli

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// sizeEngine is a container engine with one volume and one image.
type sizeEngine struct{ mount string }

func (e sizeEngine) VolumeNames(context.Context, stacks.Stack) (map[string]string, error) {
	return map[string]string{"db": "plain-stack_db"}, nil
}
func (sizeEngine) ImageRefs(context.Context, stacks.Stack) ([]string, error) {
	return []string{"registry.example.test/demo/web:1"}, nil
}
func (e sizeEngine) VolumeMountpoint(context.Context, string) (string, error) { return e.mount, nil }
func (sizeEngine) ImageSize(context.Context, string) (int64, error)           { return 5000, nil }

// startSizes starts a service with a measurement of plain-stack: 300 bytes of data, a volume of 1000 bytes, an
// image of 5000 bytes, a last backup of 7000 bytes and free bytes as given.
func startSizes(t *testing.T, free uint64) {
	t.Helper()
	mount := t.TempDir()
	if err := os.WriteFile(filepath.Join(mount, "blob"), make([]byte, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &stacksize.Measurer{Engine: sizeEngine{mount}, BackupDir: t.TempDir(),
		Free: func(string) (uint64, error) { return free, nil },
		Backups: func(stack string) ([]backup.Meta, error) {
			return []backup.Meta{{ID: cliBackupID, Stack: stack, Created: time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC),
				Items: []backup.Item{{Kind: backup.KindPath, Name: "data/db", Size: 7000}}}}, nil
		}}
	old := testSizes
	testSizes = stacksize.New(m, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { testSizes = old })
	startBackupService(t)
}

func TestStackSizeTextShowsEveryPart(t *testing.T) {
	startSizes(t, 1<<30)
	code, stdout, stderr := run(t, "stack", "size", "plain-stack")
	if code != 0 || !strings.Contains(stderr, "--measure") {
		t.Fatalf("before a measurement: %d %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, "stack", "size", "plain-stack", "--measure")
	if code != 0 || stderr != "" {
		t.Fatalf("measure: %d %q", code, stderr)
	}
	wantAll(t, stdout, "volume db", "1000B", "image registry.example.test/demo/web:1", "4.9K", "expected backup", "last backup", "6.8K", "free", "measured")
}

func TestStackSizeJSONHasTheRawNumbers(t *testing.T) {
	startSizes(t, 1<<30)
	if code, _, stderr := run(t, "stack", "size", "plain-stack", "--measure"); code != 0 {
		t.Fatalf("measure: %d %q", code, stderr)
	}
	code, stdout, stderr := run(t, "stack", "size", "--output", "json")
	var got struct {
		Sizes []control.StackSize `json:"sizes"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); code != 0 || err != nil || len(got.Sizes) != 1 {
		t.Fatalf("stored: %d %q %q %v", code, stdout, stderr, err)
	}
	s := got.Sizes[0]
	if s.Stack != "plain-stack" || s.Volumes[0].Bytes != 1000 || s.Images[0].Bytes != 5000 || s.Expected.Bytes != 7000 {
		t.Fatalf("sizes = %+v", s)
	}
	if s.Expected.From != control.ExpectedFromBackup || s.Low || strings.Contains(stderr, "warning") {
		t.Fatalf("expected %+v, low %v, stderr %q", s.Expected, s.Low, stderr)
	}
}

func TestStackSizeMeasureNeedsAStack(t *testing.T) {
	startSizes(t, 1<<30)
	if code, _, stderr := run(t, "stack", "size", "--measure"); code == 0 || !strings.Contains(stderr, "--measure needs it") {
		t.Fatalf("measure without a stack: %d %q", code, stderr)
	}
}

func TestLittleSpaceWarnsInSizeAndCheckAndBlocksNothing(t *testing.T) {
	startSizes(t, 100)
	checkCode, _, _ := run(t, "stack", "check", "plain-stack")
	if code, _, stderr := run(t, "stack", "size", "plain-stack", "--measure"); code != 0 || !strings.Contains(stderr, "warning: little space for the backup of plain-stack") {
		t.Fatalf("size: %d %q", code, stderr)
	}
	code, stdout, _ := run(t, "stack", "check", "plain-stack")
	if code != checkCode {
		t.Fatalf("the exit code of check changed from %d to %d", checkCode, code)
	}
	wantAll(t, stdout, "size", "backup expected 6.8K", "backup-space", "warning", "little space for the backup")
	code, stdout, _ = run(t, "stack", "check", "plain-stack", "--output", "json")
	var got struct {
		Sizes []control.StackSize `json:"sizes"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); code != checkCode || err != nil || len(got.Sizes) != 1 || !got.Sizes[0].Low {
		t.Fatalf("check json: %d %q %v", code, stdout, err)
	}
}

func wantAll(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}
