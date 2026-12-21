package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// stageWorld runs the private-folder commands of a restore on unpackStage, the built-in steps for real, and fails
// the step named by failStep ("extract" is the program that fetches from the repository, otherwise a built-in step).
type stageWorld struct {
	failStep string
	fill     func() error
}

func (w *stageWorld) Run(_ context.Context, c Command) ([]byte, error) {
	if c.Builtin {
		if c.Argv[0] == w.failStep {
			return nil, errors.New("exit status 1")
		}
		switch c.Argv[0] {
		case stepBackupOrigin:
			return runBackupOriginStep(c)
		case stepBackupUnpack:
			return nil, runBackupUnpackStep(c)
		}
		return nil, nil
	}
	switch c.Argv[0] {
	case "rm":
		if c.Argv[len(c.Argv)-1] == RestoreStage {
			return nil, os.RemoveAll(unpackStage)
		}
	case "mkdir":
		if c.Argv[len(c.Argv)-1] == RestoreStage {
			return nil, os.MkdirAll(unpackStage, 0o700)
		}
	case "systemd-run":
		if w.failStep == "extract" {
			return []byte("Fatal: cannot fetch"), errors.New("exit status 1")
		}
		return nil, w.fill()
	}
	return nil, nil
}

// TestRestoreAndImportOfFilesRemoveThePrivateFolderAfterAFailedStep runs the plans through the runner: a failed fetch
// and a refusal of the origin check leave the files of another host nowhere.
func TestRestoreAndImportOfFilesRemoveThePrivateFolderAfterAFailedStep(t *testing.T) {
	fstab := "/etc/fstab"
	for name, c := range map[string]struct {
		failStep string
		restore  bool
	}{
		"restore, fetch fails":    {failStep: "extract", restore: true},
		"restore, origin refuses": {restore: true},
		"import, unpack fails":    {failStep: stepBackupUnpack},
		"import, origin refuses":  {},
	} {
		t.Run(name, func(t *testing.T) {
			f := newBackupFixture(t)
			restoreTargets(t)
			stage, _ := useUnpackStage(t)
			oldID, oldRoot := hostMachineID, hostRoot
			hostMachineID, hostRoot = filepath.Join(t.TempDir(), "machine-id"), t.TempDir()
			t.Cleanup(func() { hostMachineID, hostRoot = oldID, oldRoot })
			writeOrigin(t, hostMachineID, idHere+"\n")

			w := &stageWorld{failStep: c.failStep, fill: func() error {
				writeOrigin(t, stage+fstab, "foreign\n")
				writeOrigin(t, stage+machineIDPath, idOther+"\n")
				return nil
			}}
			f.runner.Exec = w
			action, args := ActionBackupRestoreFiles, []string{"disk", "0123abcd", "/", fstab}
			if !c.restore {
				file := archiveFile(t, testTar(t, [2]string{"etc/fstab", "foreign\n"}, [2]string{"etc/machine-id", idOther + "\n"}))
				action, args = ActionBackupImportFiles, []string{file, "/", fstab}
			}
			res, err := f.runner.Apply(context.Background(), action, args, nil)
			if err == nil && res.Entry.Result != ResultFailed {
				t.Fatalf("result %q, want failed", res.Entry.Result)
			}
			if _, err := os.Lstat(stage); !os.IsNotExist(err) {
				t.Errorf("the private folder is still there (%v)", err)
			}
		})
	}
}
