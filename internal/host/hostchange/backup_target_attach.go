package hostchange

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// Neither action can be proposed: both use the key of the backups and the access to the target.
const (
	// ActionBackupAttachTarget sets up a target at a repository that exists, such as that of a lost host:
	// <name> <kind> [key=value]..., the input as backuptarget.ParseExistingInput reads it.
	ActionBackupAttachTarget = "backup.attach-target"
	// ActionBackupListSnapshots prints the snapshots of every host in the repository of a target as the JSON of its tool,
	// which backuprun.ParseSnapshotOutput reads.
	ActionBackupListSnapshots = "backup.list-snapshots"
)

// planBackupAttach opens the repository with the key before anything lists the target; when that fails, the encrypted
// files are removed again.
func planBackupAttach(args []string, secret []byte) (Plan, error) {
	n, err := parseNewTarget(ActionBackupAttachTarget, args, secret, backuptarget.ParseExistingInput)
	if err != nil {
		return Plan{}, err
	}
	open := "restic cat config"
	if n.target.Program() == backuptarget.ToolBorg {
		open = "borg list, which opens only a repository that keeps its key inside and is encrypted (repokey)"
	}
	return n.plan(fmt.Sprintf("Set up the backup target %s at %s with the repository that exists there: encrypt %s with systemd-creds "+
		"into %s, open the repository with %s to check the key you typed and add the target to %s. No repository is created and "+
		"its snapshots stay. If the repository does not open, the encrypted files are removed again and nothing else changes. The "+
		"regular backup is not switched on. Nothing secret is written in plain text.",
		n.name, n.target.Repository(), n.what(), backuptarget.CredentialDir, open, backuptarget.FilePath), "adopt", openToAdopt)
}

func planBackupListSnapshots(name string) (Plan, error) {
	t, err := listedTarget(name)
	if err != nil {
		return Plan{}, err
	}
	list := func(r backuptarget.Repo) []string {
		r.ReadOnly = true
		return r.Snapshots()
	}
	return Plan{
		Sentence: fmt.Sprintf("List the snapshots of every host in the repository of the backup target %s at %s: %s reads the repository with the key and prints them.",
			name, t.Repository(), t.Program()),
		Commands: []Command{{Argv: backuptarget.UnitArgv(name, t, "snapshots", list)}},
		Live:     true, NotReversible: "it only reads the target and changes nothing",
		Capture: func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}
