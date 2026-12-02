package stacksize

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// fakeEngine stands in for the container engine of the service.
type fakeEngine struct {
	volumes   map[string]string // key -> volume
	mounts    map[string]string // volume -> folder; a missing one cannot be inspected
	images    []string
	imageSize map[string]int64 // a missing one is not in the local store
	volErr    error
	imgErr    error
}

func (f *fakeEngine) VolumeNames(context.Context, stacks.Stack) (map[string]string, error) {
	return f.volumes, f.volErr
}
func (f *fakeEngine) ImageRefs(context.Context, stacks.Stack) ([]string, error) {
	return f.images, f.imgErr
}
func (f *fakeEngine) VolumeMountpoint(_ context.Context, v string) (string, error) {
	if m, ok := f.mounts[v]; ok {
		return m, nil
	}
	return "", errors.New("no such volume")
}
func (f *fakeEngine) ImageSize(_ context.Context, ref string) (int64, error) {
	if n, ok := f.imageSize[ref]; ok {
		return n, nil
	}
	return 0, errors.New("no such image")
}

func fixedFree(n uint64) func(string) (uint64, error) {
	return func(string) (uint64, error) { return n, nil }
}

func newStack(t *testing.T) stacks.Stack {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "data", "db", "file"), 1000)
	write(t, filepath.Join(dir, "data", "cache", "file"), 300)
	return stacks.Stack{Name: "demo-stack", Dir: dir}
}

func TestMeasureDataVolumesAndImages(t *testing.T) {
	st := newStack(t)
	vol := t.TempDir()
	write(t, filepath.Join(vol, "_data", "blob"), 4000)
	eng := &fakeEngine{
		volumes:   map[string]string{"db": "demo-stack_db", "gone": "demo-stack_gone"},
		mounts:    map[string]string{"demo-stack_db": filepath.Join(vol, "_data")},
		images:    []string{"example/web:1", "example/app:2", "example/web:1"},
		imageSize: map[string]int64{"example/web:1": 70_000},
	}
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	m := &Measurer{Engine: eng, BackupDir: t.TempDir(), Free: fixedFree(1 << 30), Now: func() time.Time { return now }}
	got := m.Measure(context.Background(), st)
	if got.Data == nil || got.Data.Bytes != 1300 || got.Data.AtLeast {
		t.Fatalf("data = %+v", got.Data)
	}
	wantVolumes := []control.VolumeSize{
		{Key: "db", Volume: "demo-stack_db", SizePart: control.SizePart{Bytes: 4000}},
		{Key: "gone", Volume: "demo-stack_gone", SizePart: control.SizePart{AtLeast: true}},
	}
	if !slices.Equal(got.Volumes, wantVolumes) {
		t.Fatalf("volumes = %+v", got.Volumes)
	}
	wantImages := []control.ImageSize{
		{Image: "example/app:2", SizePart: control.SizePart{AtLeast: true}},
		{Image: "example/web:1", SizePart: control.SizePart{Bytes: 70_000}},
	}
	if !slices.Equal(got.Images, wantImages) {
		t.Fatalf("images = %+v", got.Images)
	}
	if !got.Measured.Equal(now) || got.Low || len(got.Missing) != 0 {
		t.Fatalf("got = %+v", got)
	}
	if got.Free == nil || *got.Free != 1<<30 {
		t.Fatalf("free = %v", got.Free)
	}
}

func TestMeasureLeavesOutWhatTheEngineCannotAnswer(t *testing.T) {
	st := newStack(t)
	eng := &fakeEngine{volErr: errors.New("boom"), imgErr: errors.New("boom")}
	m := &Measurer{Engine: eng, BackupDir: t.TempDir(), Free: func(string) (uint64, error) { return 0, errors.New("no") }}
	got := m.Measure(context.Background(), st)
	want := []string{control.SizeMissingVolumes, control.SizeMissingImages, control.SizeMissingFree}
	if len(got.Missing) != 3 || got.Missing[0] != want[0] || got.Missing[1] != want[1] || got.Missing[2] != want[2] {
		t.Fatalf("missing = %v, want %v", got.Missing, want)
	}
	if got.Free != nil || got.Low || got.Data == nil || got.Data.Bytes != 1300 {
		t.Fatalf("got = %+v", got)
	}
}

func TestMeasureStackWithoutDataFolder(t *testing.T) {
	st := stacks.Stack{Name: "demo-stack", Dir: t.TempDir()}
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(10)}
	got := m.Measure(context.Background(), st)
	if got.Data != nil {
		t.Fatalf("data = %+v, want none", got.Data)
	}
}

func TestMeasureDataThroughALinkIsMissing(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "data")); err != nil {
		t.Fatal(err)
	}
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(10)}
	got := m.Measure(context.Background(), stacks.Stack{Name: "demo-stack", Dir: dir})
	if got.Data != nil || len(got.Missing) == 0 || got.Missing[0] != control.SizeMissingData {
		t.Fatalf("got = %+v", got)
	}
}

func backups(list ...backup.Meta) func(string) ([]backup.Meta, error) {
	return func(string) ([]backup.Meta, error) { return list, nil }
}

func TestExpectedSizeIsTheLastCompleteBackup(t *testing.T) {
	st := newStack(t)
	created := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(1000), Backups: backups(
		backup.Meta{ID: "newer-broken", Incomplete: true},
		backup.Meta{ID: "20300101T000000Z-aaaaaaaa", Created: created, Items: []backup.Item{{Size: 1500}, {Size: 500}}},
		backup.Meta{ID: "older", Items: []backup.Item{{Size: 1}}},
	)}
	got := m.Measure(context.Background(), st)
	if got.LastBackup == nil || got.LastBackup.ID != "20300101T000000Z-aaaaaaaa" || got.LastBackup.Bytes != 2000 || !got.LastBackup.Created.Equal(created) {
		t.Fatalf("last backup = %+v", got.LastBackup)
	}
	if got.Expected.From != control.ExpectedFromBackup || got.Expected.Bytes != 2000 || !got.Low {
		t.Fatalf("expected = %+v, low %v; want the last backup and low space", got.Expected, got.Low)
	}
}

func TestExpectedSizeFromTheBackupSettings(t *testing.T) {
	st := newStack(t)
	vol := t.TempDir()
	write(t, filepath.Join(vol, "blob"), 4000)
	st.Rules = &stacks.Rules{Backup: &stacks.Backup{Paths: []string{"data/db", "data/missing"}, Volumes: []string{"db"}}}
	eng := &fakeEngine{volumes: map[string]string{"db": "v_db"}, mounts: map[string]string{"v_db": vol}}
	m := &Measurer{Engine: eng, BackupDir: t.TempDir(), Free: fixedFree(5000), Backups: backups()}
	got := m.Measure(context.Background(), st)
	if got.LastBackup != nil || got.Expected.From != control.ExpectedFromSettings || got.Expected.Bytes != 5000 || got.Expected.AtLeast {
		t.Fatalf("expected = %+v", got.Expected)
	}
	if got.Low {
		t.Fatal("free equals the expected size, that is not low")
	}
	// A listed volume that was not measured makes the sum a lower bound.
	st.Rules.Backup.Volumes = []string{"db", "other"}
	got = m.Measure(context.Background(), st)
	if !got.Expected.AtLeast || got.Expected.Bytes != 5000 {
		t.Fatalf("expected = %+v, want at least 5000", got.Expected)
	}
}

func TestExpectedSizeOfTheDefaultBackup(t *testing.T) {
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(1000)}
	got := m.Measure(context.Background(), newStack(t))
	if got.Expected.From != control.ExpectedFromDefault || got.Expected.Bytes != 1300 || !got.Low {
		t.Fatalf("expected = %+v, low %v; want the default backup of data/ and low space", got.Expected, got.Low)
	}
}

func TestNoBackupNeverMeansLowSpace(t *testing.T) {
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(0)}
	got := m.Measure(context.Background(), stacks.Stack{Name: "demo-stack", Dir: t.TempDir()})
	if got.Expected.From != control.ExpectedFromNone || got.Low {
		t.Fatalf("nothing to save: got = %+v", got)
	}
}

func TestSwitchedOffBackupsExpectNone(t *testing.T) {
	off := newStack(t)
	off.Rules = &stacks.Rules{BackupOff: true}
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(0), Backups: backups(backupOf(5000))}
	if got := m.Measure(context.Background(), off); got.Expected.From != control.ExpectedFromNone || got.Low || got.LastBackup == nil {
		t.Fatalf("stack switch off: got = %+v", got)
	}
	m.HostBackupOff = func() bool { return true }
	if got := m.Measure(context.Background(), newStack(t)); got.Expected.From != control.ExpectedFromNone || got.Low {
		t.Fatalf("host switch off: got = %+v", got)
	}
}

func TestFreeBytesUsesTheNearestExistingFolder(t *testing.T) {
	n, err := freeBytes(filepath.Join(t.TempDir(), "not", "yet", "there"))
	if err != nil || n == 0 {
		t.Fatalf("freeBytes = %d, %v", n, err)
	}
}

func backupOf(n int64) backup.Meta {
	return backup.Meta{ID: "20300101T000000Z-aaaaaaaa", Items: []backup.Item{{Size: n}}}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMeasureAddsUpAllDataFolders(t *testing.T) {
	st := newStack(t)
	write(t, filepath.Join(st.Dir, "local-files", "file"), 50)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	if out, err := exec.Command("git", "-C", st.Dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	st.BindMounts = []string{"local-files"}
	m := &Measurer{BackupDir: t.TempDir(), Free: fixedFree(1 << 30)}
	got := m.Measure(context.Background(), st)
	if got.Data == nil || got.Data.Bytes != 1350 {
		t.Fatalf("data = %+v, want data/ and local-files together", got.Data)
	}
}
