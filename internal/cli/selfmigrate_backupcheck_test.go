package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func TestBackupCheckTransitionLeavesAHostWithoutTheBackupAlone(t *testing.T) {
	root := t.TempDir()
	old := backupCheckHost
	t.Cleanup(func() { backupCheckHost = old })
	var calls []string
	backupCheckHost = func() hostchange.BackupHost {
		return hostchange.BackupHost{Env: pkgmgr.Env{Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil, nil
		}}}
	}
	if done, err := backupCheckTransition.done(context.Background(), root); !done || err != nil {
		t.Fatalf("done = %v, %v without the regular backup", done, err)
	}
	timer := filepath.Join(root, backuprun.TimerPath)
	if err := os.MkdirAll(filepath.Dir(timer), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(timer, []byte("timer"), 0o644); err != nil {
		t.Fatal(err)
	}
	if done, err := backupCheckTransition.done(context.Background(), root); done || err != nil {
		t.Fatalf("done = %v, %v with the backup and without the check", done, err)
	}
	if len(calls) != 0 {
		t.Errorf("calls = %q", calls)
	}
}
