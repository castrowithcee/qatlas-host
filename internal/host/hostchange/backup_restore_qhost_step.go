package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// qhostNext is where the new state and configuration are prepared: the state in "state", the configuration below its own
// paths. Only root enters it.
const qhostNext = "/var/lib/qhost-host/qhost-next"

// restoreQhostAccount is the account of the host service on this server; tests replace it.
var restoreQhostAccount = func() (hostadmin.Account, error) { return systemAccount(qhostAccount) }

// qhostRestore is one run of the step. It prepares everything in the folder next before the host service stops, so that
// what is foreign or wrong is refused while nothing has changed.
type qhostRestore struct {
	restoreFrom
	in       RestoreVaultInput
	uid, gid int
	next     string
	// names are the entries of the state folder that are exchanged, files the files of the configuration.
	names, files []string
	// taken are the entries that this run takes over, with what the person has to know about each.
	taken map[string]string
	// vaultLeft says that the snapshot has a vault that was not chosen; the one of this server stays then.
	vaultLeft bool
	// newKey says that the machine key of this host changes with the vault, to machineKey or to none.
	newKey     bool
	machineKey []byte
	undo       []func(ctx context.Context) error
	out        []RestoreOutcome
}

func (r *qhostRestore) done(id, status, reason string) {
	r.out = append(r.out, RestoreOutcome{ID: id, Status: status, Reason: reason})
}

func runRestoreQhostStep(ctx context.Context, c Command) (_ []byte, err error) {
	if len(c.Argv) < 4 {
		return nil, wrongStepArgs(c)
	}
	entries, err := restoreQhostEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	name, t, snapshot, err := restoreSource(ActionBackupRestoreQhost, c.Argv[1:3])
	if err != nil {
		return nil, err
	}
	if qhostRestorer == nil {
		return nil, errors.New("this program cannot reach the host service")
	}
	r := &qhostRestore{restoreFrom: restoreFrom{name: name, snapshot: snapshot, target: t}, next: path.Join(restoreRoot, qhostNext), taken: map[string]string{}}
	if slices.Contains(entries, RestoreQhostVault) {
		if r.in, err = parseVaultInput(c.Secret); err != nil {
			return nil, err
		}
	}
	defer func() { err = errors.Join(err, os.RemoveAll(r.next)) }()
	if err := r.prepare(ctx, entries); err != nil {
		return formatOutcomes(r.out), fmt.Errorf("%w; nothing was changed, so the step can run again", err)
	}
	if len(r.names)+len(r.files) > 0 {
		if err := r.exchange(ctx); err != nil {
			return nil, err
		}
	}
	for id, note := range r.taken {
		r.done(id, RestoreApplied, note)
	}
	if slices.Contains(entries, RestoreQhostJournal) {
		r.archiveJournal(ctx)
	}
	return formatOutcomes(r.out), because("remove the private folder of the restore", os.RemoveAll(unpackStage))
}

// prepare makes the new state and configuration ready in the folder next. An entry that was taken over before is left.
func (r *qhostRestore) prepare(ctx context.Context, entries []string) error {
	acc, err := restoreQhostAccount()
	if err != nil {
		return because("find the account "+qhostAccount+" of the host service", err)
	}
	r.uid, r.gid = acc.UID, acc.GID
	if err := errors.Join(os.RemoveAll(r.next), os.MkdirAll(r.next+"/state", 0o700)); err != nil {
		return err
	}
	has := func(id string) bool { return slices.Contains(entries, id) }
	fresh := func(id string) bool {
		if !has(id) || !exists(takenPath(r.snapshot, id)) {
			return has(id)
		}
		r.done(id, RestorePresent, "taken over from this snapshot before; what changed here since stays")
		return false
	}
	state := fresh(RestoreQhostState)
	switch vault := fresh(RestoreQhostVault); {
	case state:
		if err := r.prepareState(ctx, vault); err != nil {
			return err
		}
	case vault:
		r.done(RestoreQhostVault, RestoreSkipped, "it comes only together with "+RestoreQhostState)
	}
	if fresh(RestoreQhostMetrics) {
		if err := r.prepareMetrics(ctx); err != nil {
			r.done(RestoreQhostMetrics, RestoreSkipped, err.Error())
		}
	}
	for _, p := range entries {
		if _, ok := configFiles[p]; ok && fresh(p) {
			if err := r.prepareFile(ctx, p); err != nil {
				r.done(p, RestoreSkipped, err.Error())
			}
		}
	}
	return nil
}

// plainFiles leaves out what is no file or folder: a link of the old server could lead the service anywhere.
func plainFiles(_ string, mode fs.FileMode) string {
	if !mode.IsRegular() && !mode.IsDir() {
		return "a link never comes back here"
	}
	return ""
}

// stateRules leave everything out but what comes back, and note a vault that was not chosen.
func (r *qhostRestore) stateRules(vault bool) copyRules {
	return copyRules{noRights: func(string) bool { return true }, leaveOut: func(p string, mode fs.FileMode) string {
		top := stateName(p)
		r.vaultLeft = r.vaultLeft || top == "vault" && !vault
		switch {
		case p == qhostStateDir || slices.Contains(qhostStateNames, top) && top != "profile-source" || top == "vault" && vault:
			return plainFiles(p, mode)
		case p == qhostStateDir+"/profile-source" || p == qhostStateDir+"/profile-source/known_hosts":
			// The copy of the source is made anew: the settings of a git folder can name programs that run.
			return plainFiles(p, mode)
		}
		return "it belongs to the old server"
	}}
}

func (r *qhostRestore) prepareState(ctx context.Context, vault bool) error {
	if _, err := r.fetch(ctx, qhostStateDir, r.stateRules(vault)); err != nil {
		return err
	}
	dir := unpackStage + qhostStateDir
	if err := closeTree(dir, os.Geteuid(), os.Getegid()); err != nil {
		return err
	}
	if err := because("the state of qhost in the snapshot cannot be used here", qhostRestorer.CheckState(dir)); err != nil {
		return err
	}
	r.names = append(slices.Clone(qhostStateNames), qhostAnewNames...)
	r.taken[RestoreQhostState] = "with the account " + qhostAccount + " of this server as its owner; what was here is kept below " + path.Join(replacedDir, r.snapshot, qhostStateDir)
	if vault {
		if err := r.openVault(dir); err != nil {
			return err
		}
	}
	if vault || !r.vaultLeft {
		r.names, r.newKey = append(r.names, "vault"), true
	}
	if err := closeTree(dir, r.uid, r.gid); err != nil {
		return err
	}
	return errors.Join(os.Remove(r.next+"/state"), os.Rename(dir, r.next+"/state"))
}

// openVault opens the vault of the snapshot in dir for a new machine key.
func (r *qhostRestore) openVault(dir string) (err error) {
	if !lstatOK(dir + "/vault") {
		return errors.New("the snapshot does not hold the vault")
	}
	if r.machineKey, err = qhostRestorer.OpenVault(dir, r.in); err != nil {
		return because("the vault of the snapshot was not opened", err)
	}
	r.taken[RestoreQhostVault] = "the host service opens it by itself at each start, with a new machine key"
	if r.machineKey == nil {
		r.taken[RestoreQhostVault] = "stays locked after each start of the service until you open it, as on the old server"
	}
	return nil
}

// closeTree gives everything in dir the owner and takes every right of others.
func closeTree(dir string, uid, gid int) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o600)
		if d.IsDir() {
			mode = 0o700
		}
		return errors.Join(restoreChown(p, uid, gid), os.Chmod(p, mode))
	})
}

func (r *qhostRestore) prepareMetrics(ctx context.Context) error {
	if _, err := r.fetch(ctx, metricsCopyPath, copyRules{leaveOut: plainFiles, noRights: func(string) bool { return true }}); err != nil {
		return err
	}
	file := unpackStage + metricsCopyPath
	if _, err := os.Lstat(file); err != nil {
		return errors.New("the snapshot holds it as no plain file")
	}
	if err := errors.Join(closeTree(file, r.uid, r.gid), os.Rename(file, r.next+"/state/metrics.db")); err != nil {
		return err
	}
	r.names = append(r.names, metricsNames...)
	r.taken[RestoreQhostMetrics] = ""
	return nil
}

// prepareFile reads one file of the configuration and checks it with its reader. One that is here with the same content
// stays.
func (r *qhostRestore) prepareFile(ctx context.Context, p string) error {
	data, ok, err := snapshotFile(ctx, r.name, r.target, r.snapshot, p)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the snapshot does not hold it")
	}
	if here, ok := hostFile(p); ok && string(here) == string(data) {
		r.done(p, RestorePresent, "")
		return nil
	}
	full := r.next + p
	if err := errors.Join(os.MkdirAll(path.Dir(full), 0o700), os.WriteFile(full, data, 0o600)); err != nil {
		return err
	}
	if err := because("it cannot be used here", qhostRestorer.CheckConfig(r.next, p)); err != nil {
		return err
	}
	gid, mode := r.gid, fs.FileMode(0o640)
	if configFiles[p].shared {
		gid, mode = 0, 0o644
	}
	if err := errors.Join(restoreChown(full, 0, gid), os.Chmod(full, mode)); err != nil {
		return err
	}
	r.files = append(r.files, p)
	r.taken[p] = ""
	if strings.HasPrefix(p, qhostConfigDir+"/profile/") {
		r.taken[p] = "it changes nothing by itself: see the differences with 'qhost profile compare'"
	}
	return nil
}

// archiveJournal keeps the journal of the old server where no command looks for changes to show or to undo.
func (r *qhostRestore) archiveJournal(ctx context.Context) {
	dest := path.Join(oldJournalDir, r.snapshot)
	if exists(dest) {
		r.done(RestoreQhostJournal, RestorePresent, "archived in "+dest)
		return
	}
	_, err := r.fetch(ctx, DefaultJournalDir, copyRules{leaveOut: plainFiles, noRights: func(string) bool { return true }})
	if err == nil {
		err = closeTree(unpackStage+DefaultJournalDir, 0, 0)
	}
	if err == nil {
		_, err = relocate(ctx, unpackStage+DefaultJournalDir, path.Join(restoreRoot, dest))
	}
	if err != nil {
		r.done(RestoreQhostJournal, RestoreSkipped, err.Error())
		return
	}
	r.done(RestoreQhostJournal, RestoreApplied, "archived in "+dest+", readable by root only")
}
