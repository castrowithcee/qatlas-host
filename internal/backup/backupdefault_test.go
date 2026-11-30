package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const defaultCompose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_APP_VERSION}\n    volumes: [pgdata:/db]\nvolumes:\n  pgdata: {}\n"

func defaultEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, "version: 1\n")
	if err := os.WriteFile(filepath.Join(e.dir, "compose.yaml"), []byte(defaultCompose), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDefaultBackupSavesDataAndVolumesAndRestores(t *testing.T) {
	e := defaultEnv(t)
	res, err := e.create()
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, it := range res.Meta.Items {
		kinds = append(kinds, it.Kind+":"+it.Name)
	}
	if strings.Join(kinds, " ") != "path:data volume:pgdata" {
		t.Fatalf("items = %v", kinds)
	}
	if _, err := e.m.Restore(context.Background(), e.stack(), res.Meta.ID, e.log); err != nil {
		t.Fatalf("restore: %v", err)
	}
}

func TestDefaultBackupWithoutDataFolderSavesOnlyVolumes(t *testing.T) {
	e := defaultEnv(t)
	if err := os.RemoveAll(filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}
	res, err := e.create()
	if err != nil || len(res.Meta.Items) != 1 || res.Meta.Items[0].Kind != KindVolume {
		t.Fatalf("items = %+v, %v", res.Meta.Items, err)
	}
}

func TestBackupOfAStackWithNothingToSaveHasNoRules(t *testing.T) {
	e := newEnv(t, "version: 1\n")
	if err := os.RemoveAll(filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.create(); err != ErrNoRules {
		t.Fatalf("err = %v", err)
	}
}

func TestExistingBackupStaysRestorableAfterTheStackSwitchedOff(t *testing.T) {
	e := defaultEnv(t)
	res, err := e.create()
	if err != nil {
		t.Fatal(err)
	}
	writeSettings(t, e.dir, "version: 1\nbackup:\n  enabled: false\n")
	if _, err := e.m.Restore(context.Background(), e.stack(), res.Meta.ID, e.log); err != nil {
		t.Fatalf("restore: %v", err)
	}
	// Even after data/ is gone the default still lists it, so the backup is not refused.
	if err := os.RemoveAll(filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Restore(context.Background(), e.stack(), res.Meta.ID, e.log); err != nil {
		t.Fatalf("restore without data/: %v", err)
	}
}

func TestStackWithoutSettingsGetsTheDefaultBackupAndRestore(t *testing.T) {
	e := defaultEnv(t)
	if err := os.Remove(filepath.Join(filepath.Dir(e.dir), filepath.FromSlash(stacks.SettingsPath("demo")))); err != nil {
		t.Fatal(err)
	}
	if e.stack().Rules != nil {
		t.Fatal("the stack still has settings")
	}
	res, err := e.create()
	if err != nil || len(res.Meta.Items) != 2 {
		t.Fatalf("create: %+v, %v", res.Meta.Items, err)
	}
	if _, err := e.m.Restore(context.Background(), e.stack(), res.Meta.ID, e.log); err != nil {
		t.Fatalf("restore: %v", err)
	}
}
