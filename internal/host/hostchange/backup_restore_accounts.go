package hostchange

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// ActionBackupRestoreAccounts creates the groups and accounts of the old server that are missing here and stores the
// numbers of both servers: <target> <snapshot> [group:<name>]... [user:<name>]... [keys:<name>]... [numbers:old-to-new]
const ActionBackupRestoreAccounts = "backup.restore-accounts"

// The entries of the step. The numbers are stored with every run; the entry lets a run do nothing else.
const (
	RestoreGroupPrefix = "group:"
	RestoreUserPrefix  = "user:"
	RestoreKeysPrefix  = "keys:"
	RestoreNumbers     = "numbers:old-to-new"
)

const stepRestoreAccounts = "backup-restore-accounts"

// restoreNumbersDir holds the numbers of each snapshot that was restored here, readable by root only.
const restoreNumbersDir = "/var/lib/qhost-host/restore-accounts"

// restoreOwner is the number of root for the folders above a new home; tests replace it.
var restoreOwner uint32

func accountHost() oldaccounts.Host {
	return oldaccounts.Host{Root: restoreRoot, Owner: restoreOwner, AdminGroup: hostadmin.GroupAdmin}
}

// AccountChecks is what a restore finds for the accounts of a snapshot.
type AccountChecks struct {
	oldaccounts.Plan
	Keys []KeyCheck
	// NumbersStored says that the numbers of both servers are stored as they are now.
	NumbersStored bool
	// SetupAdmin is the administrator of the first setup, empty when that cannot be told.
	SetupAdmin string
}

// CheckRestoreAccounts reads the account databases and the SSH keys out of a snapshot of a backup target and says what a
// restore does with each account and group on this host. All of it is foreign input. It decrypts the key of the target,
// so only root may call it, and it changes nothing.
func CheckRestoreAccounts(ctx context.Context, target, snapshot string) (AccountChecks, error) {
	r, err := newAccountRestore(ctx, target, snapshot)
	if err != nil {
		return AccountChecks{}, err
	}
	var out AccountChecks
	if out.Plan, err = r.host.Plan(r.old); err != nil {
		return out, err
	}
	out.NumbersStored = r.stored(out.Numbers)
	out.SetupAdmin = r.admins.setup
	for _, a := range out.Accounts {
		if !a.Own() || !a.Here && !a.Creates() {
			continue
		}
		k, err := r.checkKeys(ctx, a)
		if err != nil {
			return out, err
		}
		if k != nil {
			out.Keys = append(out.Keys, *k)
		}
	}
	return out, nil
}

// RestoredNumbers returns which number each account and group of the old server has here, for the restore of the files
// of the same snapshot. backup.restore-accounts must have run for it; the numbers here are read anew, so an account that
// was changed or deleted since then never gives its files to another one.
func RestoredNumbers(target, snapshot string) (oldaccounts.Numbers, error) {
	name, t, snapshot, err := restoreSource("the restore of files", []string{target, snapshot})
	if err != nil {
		return oldaccounts.Numbers{}, err
	}
	n, err := oldaccounts.Load(numbersFile(name, t, snapshot))
	if errors.Is(err, fs.ErrNotExist) {
		return n, Refusef("the accounts of this snapshot are not restored yet: run 'sudo qhost backup restore-accounts %s %s' first", name, snapshot)
	}
	if err != nil {
		return n, err
	}
	here, err := accountHost().Read()
	if err != nil {
		return n, err
	}
	return n.At(here), nil
}

// numbersFile names the file by what the snapshot is, so a target that was set up anew for another repository never
// finds the numbers of the old one.
func numbersFile(name string, t backuptarget.Target, snapshot string) string {
	sum := sha256.Sum256([]byte(name + "\n" + t.Repository() + "\n" + snapshot))
	return path.Join(restoreRoot, restoreNumbersDir, hex.EncodeToString(sum[:16])+".json")
}

// accountRestore is one run of the step.
type accountRestore struct {
	name, snapshot string
	target         backuptarget.Target
	host           oldaccounts.Host
	old            oldaccounts.Databases
	// admins are read before the run creates any, so an account of the old server is never taken for one.
	admins setupAdmins
	out    []RestoreOutcome
}

func newAccountRestore(ctx context.Context, target, snapshot string) (*accountRestore, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreAccounts, []string{target, snapshot})
	if err != nil {
		return nil, err
	}
	f, err := snapshotFolder(ctx, name, t, snapshot, "/etc", "passwd", "group", "shadow", "gshadow", "subuid", "subgid")
	if err != nil {
		return nil, err
	}
	if f["passwd"] == nil || f["group"] == nil {
		return nil, errors.New("the snapshot does not hold /etc/passwd and /etc/group of its server")
	}
	admins, err := readSetupAdmins()
	if err != nil {
		return nil, err
	}
	return &accountRestore{name: name, snapshot: snapshot, target: t, host: accountHost(), admins: admins, old: oldaccounts.Parse(oldaccounts.Files{
		Passwd: f["passwd"], Group: f["group"], Shadow: f["shadow"], GShadow: f["gshadow"], SubUID: f["subuid"], SubGID: f["subgid"]})}, nil
}

func (r *accountRestore) stored(n oldaccounts.Numbers) bool {
	want, err := n.Encode()
	if err != nil {
		return false
	}
	have, err := os.ReadFile(numbersFile(r.name, r.target, r.snapshot))
	return err == nil && bytes.Equal(have, want)
}

func (r *accountRestore) done(id, status, reason string) {
	r.out = append(r.out, RestoreOutcome{ID: id, Status: status, Reason: reason})
}

// accountEntries are the entries of a run by their kind.
type accountEntries struct{ groups, users, keys []string }

func restoreAccountEntries(args []string) (accountEntries, error) {
	var e accountEntries
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return e, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	for _, a := range args {
		if a == RestoreNumbers {
			continue
		}
		prefix, name, _ := strings.Cut(a, ":")
		list := map[string]*[]string{RestoreGroupPrefix: &e.groups, RestoreUserPrefix: &e.users, RestoreKeysPrefix: &e.keys}[prefix+":"]
		if list == nil || !accountName.MatchString(name) || name == "root" {
			return e, Argf("%q is no entry; name %s<name>, %s<name>, %s<name> or %s, but not root", a, RestoreGroupPrefix, RestoreUserPrefix, RestoreKeysPrefix, RestoreNumbers)
		}
		*list = append(*list, name)
	}
	e.groups, e.users, e.keys = unique(e.groups), unique(e.users), unique(e.keys)
	return e, nil
}

func planBackupRestoreAccounts(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreAccounts, args)
	if err != nil {
		return Plan{}, err
	}
	e, err := restoreAccountEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	var what []string
	if len(e.groups) > 0 {
		what = append(what, "create the groups "+strings.Join(e.groups, ", "))
	}
	if len(e.users) > 0 {
		what = append(what, "create the accounts "+strings.Join(e.users, ", ")+", each with its old number where that is free, its old password, and its old groups that are here, "+
			"THE GROUPS OF ADMINISTRATORS INCLUDED as the list of the entries shows")
	}
	if len(e.keys) > 0 {
		what = append(what, "add the old SSH keys of "+strings.Join(e.keys, ", ")+" to those they have here, so whoever holds an old key can log in")
	}
	what = append(what, "store which number each account and group of the old server has here, for its files")
	return Plan{
		Sentence: fmt.Sprintf("From the snapshot %s of the backup target %s at %s, %s. Accounts and groups that are here keep their number, password, "+
			"groups and home, root and the administrator of the first setup are never changed, and one that fails does not hold back the others.",
			snapshot, name, t.Repository(), strings.Join(what, ", then ")),
		Commands:      []Command{{Argv: append([]string{stepRestoreAccounts, name, snapshot}, args[2:]...), Builtin: true}},
		NotReversible: "created accounts are not taken back automatically; delete one with user.delete, a group with group.delete, a key with user.remove-key",
		Live:          true,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// runRestoreAccountsStep creates the groups, then the accounts, then adds the keys, and stores the numbers at the end,
// also when something failed on the way; each entry gets its outcome.
func runRestoreAccountsStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	e, err := restoreAccountEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	r, err := newAccountRestore(ctx, c.Argv[1], c.Argv[2])
	if err != nil {
		return nil, err
	}
	err = errors.Join(r.run(ctx, e), r.storeNumbers())
	return formatOutcomes(r.out), err
}

func (r *accountRestore) run(ctx context.Context, e accountEntries) error {
	for _, step := range []struct {
		names []string
		do    func(ctx context.Context, name string) error
	}{{e.groups, r.group}, {e.users, r.user}, {e.keys, r.keys}} {
		for _, n := range step.names {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := step.do(ctx, n); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *accountRestore) storeNumbers() error {
	plan, err := r.host.Plan(r.old)
	if err != nil {
		return err
	}
	if r.stored(plan.Numbers) {
		r.done(RestoreNumbers, RestorePresent, "")
		return nil
	}
	if err := plan.Numbers.Save(numbersFile(r.name, r.target, r.snapshot)); err != nil {
		return because("store the numbers of the accounts of both servers", err)
	}
	r.done(RestoreNumbers, RestoreApplied, "")
	return nil
}
