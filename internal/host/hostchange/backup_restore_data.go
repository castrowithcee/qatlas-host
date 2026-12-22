package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// ActionBackupRestoreData brings the data of the old server back: <target> <snapshot> <path>..., each path a folder or
// file right below /home, /srv, /opt, /usr/local or /root.
const ActionBackupRestoreData = "backup.restore-data"

const stepRestoreData = "backup-restore-data"

// maxNamedConflicts is how many files that differ a result names.
const maxNamedConflicts = 3

// DataCheck is one entry of the data of a snapshot: the files and bytes it would bring, Problem why it never comes
// back and Notes what to know before.
type DataCheck struct {
	Path    string
	Files   int
	Bytes   int64
	Here    bool
	Problem string
	Notes   []string
	// missing are the bytes of the files that are not here yet.
	missing int64
}

// CheckRestoreData lists the data of a snapshot of a backup target and says what a restore does with each entry. All of
// it is foreign input. It decrypts the key of the target, so only root may call it, and it changes nothing. It refuses
// while the accounts of the snapshot are not restored.
func CheckRestoreData(ctx context.Context, target, snapshot string) ([]DataCheck, error) {
	f, err := newRestoreFrom(ActionBackupRestoreData, target, snapshot)
	if err != nil {
		return nil, err
	}
	rules, err := f.dataRules(ctx)
	if err != nil {
		return nil, err
	}
	return f.listData(ctx, rules, dataRoots)
}

// listData sums what lies in each entry below the roots, without what never comes back.
func (f restoreFrom) listData(ctx context.Context, rules dataRules, roots []string) ([]DataCheck, error) {
	found := map[string]*DataCheck{}
	err := walkSnapshot(ctx, f.name, f.target, f.snapshot, roots, func(e snapshotEntry) {
		top := dataEntryOf(e.Path)
		if top == "" {
			return
		}
		c := found[top]
		if c == nil {
			c = newDataCheck(top, rules)
			found[top] = c
		}
		if c.Problem != "" || !e.File || rules.leftOut(e.Path, 0) != "" {
			return
		}
		c.Files++
		c.Bytes += e.Size
		if _, err := os.Lstat(path.Join(restoreRoot, e.Path)); err != nil {
			c.missing += e.Size
		}
	})
	out := make([]DataCheck, 0, len(found))
	for _, c := range found {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b DataCheck) int { return strings.Compare(a.Path, b.Path) })
	return out, err
}

// dataEntryOf is the data entry that holds p, empty when p is a root itself or in none.
func dataEntryOf(p string) string {
	if path.Clean(p) != p {
		return ""
	}
	for _, root := range dataRoots {
		if rest, ok := strings.CutPrefix(p, root+"/"); ok {
			name, _, _ := strings.Cut(rest, "/")
			return root + "/" + name
		}
	}
	return ""
}

func newDataCheck(p string, rules dataRules) *DataCheck {
	c := &DataCheck{Path: p, Problem: rules.leftOut(p, fs.ModeDir)}
	if err := checkRestorePath(p); c.Problem == "" && err != nil {
		c.Problem = "its name has a character that a restore does not take: restore it with 'qhost backup restore' from its folder"
	}
	_, err := os.Lstat(path.Join(restoreRoot, p))
	c.Here = err == nil
	if stacks := rules.stacksIn(p); len(stacks) > 0 {
		c.Notes = append(c.Notes, "holds stacks of the deploy service ("+strings.Join(stacks, ", ")+"): bind the folder as it is; restore-stack "+
			"then replaces the data folders of a stack with those of the snapshot, for the system engine with their old owners, not those of this step")
	}
	if lexicallyUnder(rootHome, p) {
		c.Notes = append(c.Notes, "of root, which reaches this server: only on your choice")
	}
	if p == rootHome+"/.ssh" {
		c.Notes = append(c.Notes, "holds the SSH keys and known_hosts that root uses to reach other servers; authorized_keys never comes")
	}
	return c
}

func restoreDataEntries(args []string) ([]string, error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	for _, p := range args {
		if err := checkRestorePath(p); err != nil {
			return nil, err
		}
		if !isDataEntry(p) {
			return nil, Argf("%s is no folder or file right below %s", p, strings.Join(dataRoots, ", "))
		}
	}
	return unique(args), nil
}

func planBackupRestoreData(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreData, args)
	if err != nil {
		return Plan{}, err
	}
	entries, err := restoreDataEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("From the snapshot %s of the backup target %s at %s, bring back %s, one after the other through the private folder %s, "+
			"each file with the owner its account has here, or with its old number where that had no account and is free here; any other goes "+
			"to root and is closed to others. Only what is missing is added: what is here stays, and a file that differs is named, but a file "+
			"in a home that is still as /etc/skel made it is replaced by the old one. The home of the administrator of the first setup is "+
			"never written and old SSH keys never come. One that fails does not hold back the others.",
			snapshot, name, t.Repository(), strings.Join(entries, ", "), RestoreStage),
		Commands:      []Command{{Argv: append([]string{stepRestoreData, name, snapshot}, entries...), Builtin: true}},
		NotReversible: "what is added is not taken back automatically; of what was here only unchanged files of /etc/skel are replaced",
		Live:          true,
		Seal:          sealRestoreStage,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := requireListedTarget(name); err != nil {
				return nil, err
			}
			return nil, checkRestoreSpace(ctx, name, snapshot, entries)
		},
	}, nil
}

// checkRestoreSpace refuses when a file system cannot take what the step adds there, or the private folder the largest
// entry.
func checkRestoreSpace(ctx context.Context, target, snapshot string, entries []string) error {
	f, err := newRestoreFrom(ActionBackupRestoreData, target, snapshot)
	if err != nil {
		return err
	}
	rules, err := f.dataRules(ctx)
	if err != nil {
		return err
	}
	var roots []string
	for _, p := range entries {
		roots = append(roots, path.Dir(p))
	}
	checks, err := f.listData(ctx, rules, unique(roots))
	if err != nil {
		return err
	}
	return spaceFor(slices.DeleteFunc(checks, func(c DataCheck) bool { return !slices.Contains(entries, c.Path) }))
}

// deviceOf tells the file system of the path or of its nearest folder that exists; tests replace it.
var deviceOf = func(p string) (uint64, error) {
	for {
		fi, err := os.Stat(p)
		if errors.Is(err, fs.ErrNotExist) && p != "/" {
			p = path.Dir(p)
			continue
		}
		if err != nil {
			return 0, err
		}
		return deviceNumber(fi), nil
	}
}

func spaceFor(checks []DataCheck) error {
	stage, err := deviceOf(unpackStage)
	if err != nil {
		return err
	}
	need, where := map[uint64]int64{}, map[uint64]string{stage: path.Dir(unpackStage)}
	var largest int64
	for _, c := range checks {
		dest := path.Join(restoreRoot, c.Path)
		dev, err := deviceOf(dest)
		if err != nil {
			return err
		}
		need[dev] += c.missing
		if dev != stage {
			where[dev] = dest
		}
		largest = max(largest, c.Bytes)
	}
	need[stage] += largest
	for dev, bytes := range need {
		free, err := freeBytes(where[dev])
		if err != nil {
			return Refusef("the free space of %s cannot be read: %v", where[dev], err)
		}
		if bytes > free {
			return Refusef("the restore needs about %d MB at %s, where %d MB are free: free some space or leave entries out", bytes>>20, where[dev], free>>20)
		}
	}
	return nil
}

// runRestoreDataStep brings back one entry after the other; each gets its outcome.
func runRestoreDataStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	entries, err := restoreDataEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	f, err := newRestoreFrom(ActionBackupRestoreData, c.Argv[1], c.Argv[2])
	if err != nil {
		return nil, err
	}
	rules, err := f.dataRules(ctx)
	if err != nil {
		return nil, err
	}
	var out []RestoreOutcome
	for _, p := range entries {
		if err := ctx.Err(); err != nil {
			return formatOutcomes(out), err
		}
		out = append(out, f.restoreData(ctx, p, rules))
	}
	return formatOutcomes(out), because("remove the private folder of the restore", os.RemoveAll(unpackStage))
}

func (f restoreFrom) restoreData(ctx context.Context, p string, rules dataRules) RestoreOutcome {
	o := RestoreOutcome{ID: p, Status: RestoreSkipped}
	if reason := rules.leftOut(p, fs.ModeDir); reason != "" {
		o.Reason = reason
		return o
	}
	cp, err := f.fetch(ctx, p, rules.copyRules())
	if err != nil {
		o.Reason = err.Error()
		return o
	}
	placed, err := cp.place(ctx, p, rules.template)
	switch {
	case err != nil:
		o.Reason = fmt.Sprintf("not complete, %d added: %v", placed.added, err)
		return o
	case placed.added+len(placed.replaced) > 0:
		o.Status = RestoreApplied
	default:
		o.Status = RestorePresent
	}
	o.Reason = f.dataNotes(p, cp, placed)
	return o
}

// dataNotes is what a result says beside its status; the way to the files that differ comes last, where a long text
// is kept.
func (f restoreFrom) dataNotes(p string, cp *ownedCopy, placed placement) string {
	var notes []string
	if s := cp.unowned.String(); s != "" {
		notes = append(notes, "old owner not here or its number taken, given to root and closed to others: "+s)
	}
	for _, s := range []string{cp.rights.String(), cp.left.String()} {
		if s != "" {
			notes = append(notes, s)
		}
	}
	if n := len(placed.replaced); n > 0 {
		notes = append(notes, fmt.Sprintf("%d still as /etc/skel made them were replaced (%s)", n, strings.Join(placed.replaced[:min(n, maxNamedConflicts)], ", ")))
	}
	if n := len(placed.conflicts); n > 0 {
		names := placed.conflicts[:min(n, maxNamedConflicts)]
		notes = append(notes, fmt.Sprintf("%d here differ and stay (%s); see those of the snapshot with 'sudo qhost backup restore %s %s %s --to <folder>'",
			n, strings.Join(names, ", "), f.name, f.snapshot, p))
	}
	return strings.Join(notes, "; ")
}
