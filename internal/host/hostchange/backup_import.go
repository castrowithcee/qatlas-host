package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// The actions that bring files, folders or a stack back from an archive file (tar or zip) on the host instead of from a
// snapshot. They follow the restore from a target step by step, with an unpacking in the private folder in place of the
// extract of the tool. Both overwrite files and are decided by a person, so neither can be proposed.
const (
	// ActionBackupImportFiles restores paths of an archive: <file> <to> <path>..., where <to> is "/" for the old place or
	// a folder, below which each path comes back with its full path. The path "/" takes the whole archive into a folder.
	ActionBackupImportFiles = "backup.import-files"
	// ActionBackupImportStack restores a stack from an archive: <file> <stack> followed by the parts
	// RestoreStackParts makes of the answer of the deploy service, as ActionBackupRestoreStack takes them.
	ActionBackupImportStack = "backup.import-stack"

	// stepBackupUnpack checks the archive Argv[1] and unpacks the paths Argv[2:] (all without) into the private folder.
	stepBackupUnpack = "backup-unpack"
	// stepBackupUnpackACLs is stepBackupUnpack with the ACLs of a tar archive.
	stepBackupUnpackACLs = "backup-unpack-acls"
)

// unpackStage is the folder an archive is unpacked into; tests replace it.
var unpackStage = RestoreStage

// unpackChown gives an unpacked entry its owner; nil is os.Lchown, tests replace it.
var unpackChown func(name string, uid, gid int) error

// unpackLimits are the limits of an archive: the data half of the free space where the private folder lies.
var unpackLimits = func() (backuptarget.Limits, error) {
	free, err := backuptarget.FreeSpaceLimit(unpackStage)
	return backuptarget.Limits{MaxBytes: free, MaxEntries: backuptarget.MaxEntries}, err
}

func registerBackupImportActions(r *Registry) error {
	for _, d := range []Definition{
		{ID: ActionBackupExport, Plan: planBackupExport},
		{ID: ActionBackupImportFiles, Plan: planBackupImportFiles},
		{ID: ActionBackupImportStack, Plan: planBackupImportStack},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	return nil
}

// InspectArchive checks an archive file the way an import does and returns what it holds, without writing anything or
// needing root beyond reading the file. paths are the absolute paths a restore would take; those the archive does not
// hold come back in Unmatched. An archive that is not safe, too big for the disk or not a tar or zip archive is an error.
func InspectArchive(file string, paths ...string) (backuptarget.Listing, error) {
	if err := checkArchiveFile(file); err != nil {
		return backuptarget.Listing{}, err
	}
	lim, err := unpackLimits()
	if err != nil {
		return backuptarget.Listing{}, fmt.Errorf("read the free space: %w", err)
	}
	l, err := backuptarget.InspectArchive(file, lim, paths...)
	if err != nil {
		return l, fmt.Errorf("the archive %s is not safe to restore: %w", file, err)
	}
	return l, nil
}

// checkImportSource refuses an archive that cannot be unpacked or lacks one of the paths.
func checkImportSource(file string, paths []string) error {
	l, err := InspectArchive(file, paths...)
	if err != nil {
		return Refusef("%v", err)
	}
	if len(l.Unmatched) > 0 {
		return Refusef("the archive %s holds nothing at %s; 'qhost backup archive' lists what it holds", file, strings.Join(l.Unmatched, ", "))
	}
	return nil
}

// importItems chooses the places like restoreItems; the path "/" takes the whole archive into a folder.
func importItems(to string, paths []string) ([]restoreItem, error) {
	if len(paths) == 1 && paths[0] == "/" && to != "/" {
		if err := checkRestorePath(to); err != nil {
			return nil, err
		}
		if reason := lockedReason(to); reason != "" {
			return nil, Refusef("%s is locked: %s", to, reason)
		}
		return []restoreItem{{Path: "/", Dest: to}}, nil
	}
	return restoreItems(to, paths)
}

// unpackCommand is the step that unpacks the paths of the archive into the private folder; "/" stands for all of it.
func unpackCommand(file string, paths []string) Command {
	argv := []string{stepBackupUnpack, file}
	for _, p := range paths {
		if p != "/" {
			argv = append(argv, p)
		}
	}
	return Command{Argv: argv, Builtin: true}
}

const unpackRules = "qhost first checks the whole archive and unpacks what is asked for into the private folder " + RestoreStage + ": no entry may lie outside it " +
	"(a name with .., a link in the path of another entry, a device or a pipe are refused), the data must fit on the disk, and the setuid and setgid bits are dropped. "

func planBackupImportFiles(args []string, _ []byte) (Plan, error) {
	if len(args) < 3 {
		return Plan{}, Argf("%s takes the archive file, the place (/ or a folder) and at least one path", ActionBackupImportFiles)
	}
	file, to := args[0], args[1]
	if err := checkArchiveFile(file); err != nil {
		return Plan{}, err
	}
	items, err := importItems(to, args[2:])
	if err != nil {
		return Plan{}, err
	}
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	guard, note, err := dropInNote(items)
	if err != nil {
		return Plan{}, err
	}
	note += originNote(items)
	place := "to the old place"
	if to != "/" {
		place = "below " + to + ", each with its full path"
	}
	return Plan{
		Sentence: fmt.Sprintf("Restore %s from the archive file %s %s. %sOnly when all of them are there are they copied over what exists, "+
			"which is overwritten file by file with the owner and mode of a tar archive (a zip archive has no owners, so its files belong to root). "+
			"Files that are not in the archive stay.%s", strings.Join(paths, ", "), file, place, unpackRules, note),
		Commands:      stagedRestore(unpackCommand(file, paths), items, guard),
		Live:          len(originPaths(items)) > 0,
		NotReversible: "the files that are overwritten are not kept",
		Seal:          sealRestoreStage,
		Capture: func(context.Context) (json.RawMessage, error) {
			if err := checkImportSource(file, paths); err != nil {
				return nil, err
			}
			return nil, checkRestoreParents(items)
		},
	}, nil
}

func planBackupImportStack(args []string, _ []byte) (Plan, error) {
	if len(args) < 1 {
		return Plan{}, Argf("%s takes the archive file, the name of a stack and the parts the deploy service names", ActionBackupImportStack)
	}
	file := args[0]
	if err := checkArchiveFile(file); err != nil {
		return Plan{}, err
	}
	src := stackSource{
		from: "the archive file " + file,
		first: func(what string) string {
			return unpackRules + "Asked for are " + what + ", and qhost checks that each is there"
		},
		extract: func(paths []string, owners bool) Command {
			c := unpackCommand(file, paths)
			if owners {
				c.Argv[0] = stepBackupUnpackACLs
			}
			return c
		},
		check: func(paths []string) error { return checkImportSource(file, paths) },
		files: func(context.Context) (originFiles, error) { return archiveFiles(file) },
	}
	return planStackRestore(ActionBackupImportStack, src, args[1:])
}

// runBackupUnpackStep unpacks the archive into the private folder, which must be a folder only root enters.
func runBackupUnpackStep(c Command) error {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	if len(c.Argv) < 2 || checkArchiveFile(c.Argv[1]) != nil {
		return bad
	}
	for _, p := range c.Argv[2:] {
		if checkRestorePath(p) != nil {
			return bad
		}
	}
	if info, err := os.Lstat(unpackStage); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return fmt.Errorf("%s is not the private folder (0700) of the restore", unpackStage)
	}
	lim, err := unpackLimits()
	if err != nil {
		return fmt.Errorf("read the free space: %w", err)
	}
	u := backuptarget.Unpack{Dest: unpackStage, Selected: c.Argv[2:], Limits: lim, Chown: unpackChown, ACLs: c.Argv[0] == stepBackupUnpackACLs}
	if len(u.Selected) > 0 {
		u.Optional = []string{machineIDPath} // tells the origin of the archive; the restore does not take it
	}
	if err := backuptarget.UnpackArchive(c.Argv[1], u); err != nil {
		return fmt.Errorf("the archive %s could not be unpacked: %w", c.Argv[1], err)
	}
	return nil
}
