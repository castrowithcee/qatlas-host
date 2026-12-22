package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// The actions that read a snapshot of a backup target: they list its files and bring files and folders back. Both
// decrypt the key of the target, so neither can be proposed; restoring overwrites files and is decided by a person.
const (
	// ActionBackupBrowse lists the files of a snapshot: <target> <snapshot> [path].
	ActionBackupBrowse = "backup.browse"
	// ActionBackupRestoreFiles restores paths of a snapshot: <target> <snapshot> <to> <path>..., where <to> is "/" for
	// the old place or a folder, below which each path comes back with its full path.
	ActionBackupRestoreFiles = "backup.restore-files"
)

// RestoreStage is the private folder a restore extracts into and checks before it touches anything else.
const RestoreStage = "/var/lib/qhost-host/restore"

// The machine key of the vault and the systemd drop-in that hands it to the host service (hostvault.MachineKeyPath and
// hostvault.DropInPath, which this package cannot import; a test of the command surface holds them together). The key
// is never in a backup, so a restored drop-in without it would keep the host service from starting.
const (
	// VaultDropIn and VaultKey are the paths of the drop-in and of the key file.
	VaultDropIn = "/etc/systemd/system/qhost.service.d/20-vault-machine-key.conf"
	VaultKey    = "/var/lib/qhost-host/vault/machine-key"
)

// vaultKeyPath is where the machine key lies; tests replace it.
var vaultKeyPath = VaultKey

// The jobs that read a snapshot. Only a run that holds the lock of the journal reads as jobBrowse, so it may end a unit
// of that name as one that was cut off. jobRead can belong to a check or a comparison, which take no lock.
const (
	jobBrowse = "browse"
	jobRead   = "read"
)

// maxRestorePaths bounds the paths of one restore, so that the question stays readable.
const maxRestorePaths = 50

func registerBackupRestoreActions(r *Registry) error {
	for _, d := range []Definition{
		{ID: ActionBackupBrowse, Plan: planBackupBrowse},
		{ID: ActionBackupRestoreFiles, Plan: planBackupRestoreFiles},
		{ID: ActionBackupRestoreStack, Plan: planBackupRestoreStack},
		{ID: ActionBackupRestorePackages, Plan: planBackupRestorePackages},
		{ID: ActionBackupRestoreRecipes, Plan: planBackupRestoreRecipes},
		{ID: ActionBackupRestoreAccounts, Plan: planBackupRestoreAccounts},
		{ID: ActionBackupRestoreData, Plan: planBackupRestoreData},
		{ID: ActionBackupRestoreServices, Plan: planBackupRestoreServices},
		{ID: ActionBackupRestoreQhost, WantsSecret: true, PreviewSecret: []byte(`{"passphrase":"preview"}`), Plan: planBackupRestoreQhost},
		{ID: ActionBackupRestoreDeploy, Plan: planBackupRestoreDeploy},
		{ID: ActionBackupRestoreStacks, Plan: planBackupRestoreStacks},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	return registerBackupImportActions(r)
}

// restoreSource reads the target and the snapshot of the first two arguments.
func restoreSource(action string, args []string) (string, backuptarget.Target, string, error) {
	if len(args) < 2 || !backuptarget.ValidName(args[0]) || !backuptarget.ValidSnapshot(args[1]) {
		return "", backuptarget.Target{}, "", Argf("%s takes the name of a backup target and a snapshot as 'qhost backup snapshots' lists it", action)
	}
	t, err := listedTarget(args[0])
	return args[0], t, args[1], err
}

// checkRestorePath is the lexical check of a path of a snapshot. restic reads a wildcard in --include as a pattern,
// so none is allowed, and the private folder of the restore is never a path.
func checkRestorePath(p string) error {
	if err := checkCleanPath(p); err != nil {
		return err
	}
	if strings.ContainsAny(p, `*?[\`) {
		return Argf("the path %s holds a wildcard or a backslash; name the file or folder itself", p)
	}
	if lexicallyUnder(RestoreStage, p) {
		return Argf("the path %s lies in the private folder of the restore", p)
	}
	return nil
}

func planBackupBrowse(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupBrowse, args)
	if err != nil {
		return Plan{}, err
	}
	where := "/"
	if len(args) > 3 {
		return Plan{}, Argf("%s takes at most one path", ActionBackupBrowse)
	}
	if len(args) == 3 {
		if where = args[2]; where != "/" {
			if err := checkRestorePath(where); err != nil {
				return Plan{}, err
			}
		}
	}
	return Plan{
		Sentence: fmt.Sprintf("List the files of the snapshot %s of the backup target %s at %s below %s: the %s reads the repository with the key and prints them.",
			snapshot, name, t.Repository(), where, t.Program()),
		Commands: []Command{
			// A listing whose login died runs on and holds the name of the unit.
			{Argv: backuptarget.StopArgv(jobBrowse)},
			{Argv: backuptarget.UnitArgv(name, t, jobBrowse, func(r backuptarget.Repo) []string { return r.List(snapshot, where) })},
		},
		Live: true, NotReversible: "it only reads the target and changes nothing",
		Capture: func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// restoreItem is one path of a snapshot and the place it comes back to.
type restoreItem struct{ Path, Dest string }

// restoreItems chooses where each path of the snapshot goes: below the folder to ("/" is the old place) with its full
// path. It refuses a relative or unclean path, a wildcard, a path twice, a place that holds the journal of the host
// changes and the private folder of the restore.
func restoreItems(to string, paths []string) ([]restoreItem, error) {
	if to != "/" {
		if err := checkRestorePath(to); err != nil {
			return nil, err
		}
	}
	if len(paths) == 0 || len(paths) > maxRestorePaths {
		return nil, Argf("name 1 to %d paths of the snapshot", maxRestorePaths)
	}
	var items []restoreItem
	seen := map[string]bool{}
	for _, p := range paths {
		if err := checkRestorePath(p); err != nil {
			return nil, err
		}
		if seen[p] {
			return nil, Argf("the path %s is named twice", p)
		}
		seen[p] = true
		dest := path.Join(to, p)
		if reason := lockedReason(dest); reason != "" {
			return nil, Refusef("%s is locked: %s", dest, reason)
		}
		items = append(items, restoreItem{Path: p, Dest: dest})
	}
	return items, nil
}

// checkRestoreParents refuses a place whose folders lead through a link, which the copy would follow out of the place
// the person named. A folder that does not exist yet is checked by its nearest folder that does.
func checkRestoreParents(items []restoreItem) error {
	for _, it := range items {
		dir := path.Dir(it.Dest)
		for {
			if _, err := os.Lstat(dir); err == nil {
				break
			}
			dir = path.Dir(dir)
		}
		if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
			return Refusef("%s leads through a link (%s); name the real folder", it.Dest, real)
		}
	}
	return nil
}

// restoresDropIn tells whether an item that comes back to its old place holds the drop-in of the machine key: the
// drop-in itself or a folder above it. Paths are clean and absolute, so a prefix test on whole names is exact.
func restoresDropIn(items []restoreItem) bool {
	for _, it := range items {
		if it.Dest == it.Path && lexicallyUnder(it.Path, VaultDropIn) {
			return true
		}
	}
	return false
}

// itemsNameDropIn tells whether an item is the drop-in itself, which has nothing left to restore without the key.
func itemsNameDropIn(items []restoreItem) bool {
	for _, it := range items {
		if it.Dest == VaultDropIn {
			return true
		}
	}
	return false
}

func planBackupRestoreFiles(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreFiles, args)
	if err != nil {
		return Plan{}, err
	}
	if len(args) < 4 {
		return Plan{}, Argf("%s takes the target, the snapshot, the place (/ or a folder) and at least one path", ActionBackupRestoreFiles)
	}
	to := args[2]
	items, err := restoreItems(to, args[3:])
	if err != nil {
		return Plan{}, err
	}
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	place := "to the old place"
	if to != "/" {
		place = "below " + to + ", each with its full path"
	}
	guard, note, err := dropInNote(items)
	if err != nil {
		return Plan{}, err
	}
	note += originNote(items)
	return Plan{
		Sentence: fmt.Sprintf("Restore %s from the snapshot %s of the backup target %s at %s %s. The %s first restores them into the private folder %s "+
			"and reads them again against the repository; only when all of them are there and intact are they copied over what exists, "+
			"which is overwritten file by file with the owner and mode of the snapshot. Files that are not in the snapshot stay.%s",
			strings.Join(paths, ", "), snapshot, name, t.Repository(), place, t.Program(), RestoreStage, note),
		Commands:      restoreFilesCommands(name, t, snapshot, items, guard),
		NotReversible: "the files that are overwritten are not kept",
		// The parts held back from another server are named as the step runs, so the output is shown.
		Live: len(originPaths(items)) > 0,
		Seal: sealRestoreStage,
		Capture: func(context.Context) (json.RawMessage, error) {
			if err := requireListedTarget(name); err != nil {
				return nil, err
			}
			return nil, checkRestoreParents(items)
		},
	}, nil
}

// dropInNote says whether the items bring the drop-in of the machine key back, and what the sentence adds then: the
// drop-in comes back only while the key file exists. A restore that names the drop-in itself without the key is refused.
func dropInNote(items []restoreItem) (guard bool, note string, err error) {
	if !restoresDropIn(items) {
		return false, "", nil
	}
	_, keyErr := os.Lstat(vaultKeyPath)
	if keyErr != nil && itemsNameDropIn(items) {
		return false, "", Refusef("%s is not restored: the machine key %s that it hands to the host service is not on this host and is never in a backup", VaultDropIn, vaultKeyPath)
	}
	note = " The drop-in " + VaultDropIn + " comes back only while the machine key " + vaultKeyPath + " exists, which is never in a backup; "
	if keyErr != nil {
		return true, note + "it is not on this host now, so the drop-in is left out.", nil
	}
	return true, note + "it is checked again just before the copy.", nil
}

// restoreFilesCommands extract the paths into the private folder, check that each came back, copy each over its place and
// delete the folder. The copy starts only after the extract, which checks what it wrote, has ended well.
func restoreFilesCommands(name string, t backuptarget.Target, snapshot string, items []restoreItem, guardDropIn bool) []Command {
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	paths, idExtract := originExtract(name, t, snapshot, paths, items)
	extract := Command{Argv: backuptarget.UnitArgv(name, t, "restore", func(r backuptarget.Repo) []string { return r.Extract(snapshot, RestoreStage, paths...) })}
	return stagedRestore(extract, items, guardDropIn, idExtract...)
}

// stagedRestore makes the private folder anew, runs the command that fills it and the commands after it, looks for each item in it,
// copies each over its place and deletes the folder.
func stagedRestore(extract Command, items []restoreItem, guardDropIn bool, afterExtract ...Command) []Command {
	cmds := append(freshStage(RestoreStage), extract)
	cmds = append(cmds, afterExtract...)
	for _, it := range items {
		// The tools report success for a path that is not in the snapshot, so each one is looked for.
		cmds = append(cmds, Command{Argv: []string{"find", path.Join(RestoreStage, it.Path), "-maxdepth", "0"}})
	}
	cmds = append(cmds, originSteps(items)...)
	if guardDropIn {
		// Decided just before the copy: without the key file the extracted drop-in is dropped from the private folder.
		cmds = append(cmds, Command{Argv: []string{"sh", "-c", `[ -e "$1" ] || rm -f -- "$2"`, "sh", vaultKeyPath, RestoreStage + VaultDropIn}})
	}
	for _, it := range items {
		cmds = append(cmds, Command{Argv: []string{"mkdir", "-p", "--", path.Dir(it.Dest)}}, restoreCopy(it))
	}
	return append(cmds, Command{Argv: []string{"rm", "-rf", "--", RestoreStage}})
}

// sealRestoreStage removes the private folder after a restore of files, also after a failed step such as a refusal of
// the origin check, so that the files of another host never stay behind.
func sealRestoreStage(ctx context.Context) (json.RawMessage, error) {
	return nil, because("remove the private folder of the restore", dropStage(ctx))
}
