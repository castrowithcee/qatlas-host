package hostchange

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// stepBackupTarget changes the list of the backup targets (backuptarget.FilePath) by one entry: Argv is the step,
// "set" with the name, the kind and the settings of the target, or "delete" with the name. The file is read and
// written in place like every file step, so it keeps root:qhost and its mode, a new one takes them from its folder,
// and a link is never followed. Deleting a target that is not listed changes nothing.
const stepBackupTarget = "backup-target"

// The verbs of stepBackupTarget.
const (
	backupTargetSet    = "set"
	backupTargetDelete = "delete"
)

func runBackupTargetStep(c Command, ops fileOps) error {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", stepBackupTarget)
	if len(c.Argv) < 3 || !backuptarget.ValidName(c.Argv[2]) {
		return bad
	}
	name := c.Argv[2]
	st, err := readBackupTargets()
	if err != nil {
		return err
	}
	switch {
	case c.Argv[1] == backupTargetDelete && len(c.Argv) == 3:
		if _, ok := st.Targets[name]; !ok {
			return nil
		}
		st = st.With(name, nil)
	case c.Argv[1] == backupTargetSet && len(c.Argv) >= 4:
		t, err := backuptarget.ParseArgs(c.Argv[3], c.Argv[4:])
		if err != nil {
			return err
		}
		st = st.With(name, &t)
	default:
		return bad
	}
	data, err := st.Marshal()
	if err != nil {
		return err
	}
	return writeFile(backupTargetsPath, data, ops)
}

// readBackupTargets reads the list without following a link; a missing file is an empty list.
func readBackupTargets() (backuptarget.State, error) {
	cur, err := captureFile(backupTargetsPath)
	if err != nil {
		return backuptarget.State{}, err
	}
	return backuptarget.ParseState(cur.Content)
}
