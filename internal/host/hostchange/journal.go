package hostchange

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/filelock"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// DefaultJournalDir is outside the state directory of the service, so the service cannot reach it.
const DefaultJournalDir = "/var/lib/qhost-host/journal"

// journalSchema is the format number of a journal entry.
const journalSchema = 1

// KeepEntries is the number of latest changes the journal keeps, counted apart for those the orders of control stations
// and qhost itself made, so that they never push the change of an administrator out.
const KeepEntries = 50

// MaxEntries is how many entries the journal holds in all.
const MaxEntries = 2 * KeepEntries

// Results of a change.
const (
	ResultPending  = "pending"
	ResultApplied  = "applied"
	ResultFailed   = "failed"
	ResultRestored = "restored"
	ResultUndone   = "undone"
	// ResultRefused is reported by host apply and undo for a change a rule refused; no journal entry has it.
	ResultRefused = "refused"
	// ResultUnchanged is reported by host apply for a proposal of qhost itself that has nothing left to change; no journal
	// entry has it.
	ResultUnchanged = "unchanged"
)

// Outcomes of the check after a change.
const (
	CheckNone   = "none"
	CheckPassed = "passed"
	CheckFailed = "failed"
)

// Entry is one journaled change, stored as one file. Previous may hold sensitive data, which is why the
// journal is readable by root only.
type Entry struct {
	Schema   int       `json:"schema"`
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Action   string    `json:"action"`
	Args     []string  `json:"args"`
	Sentence string    `json:"sentence"`
	// Commands are the displayed commands, with placeholders for secrets.
	Commands []string `json:"commands"`
	Result   string   `json:"result"`
	// SudoUID is the human behind the sudo call; 0 when root was not reached through sudo.
	SudoUID int `json:"sudo_uid"`
	// Station is the id of the control station whose order made the change without an approval; empty for every other
	// one. Earlier entries have no such field and read as before.
	Station string `json:"station,omitempty"`
	// Automatic says that qhost made the change by itself, as the reaction to a suspicion of a break-in; no person and no
	// control station asked for it. Earlier entries have no such field and read as before.
	Automatic     bool   `json:"automatic,omitempty"`
	Reversible    bool   `json:"reversible"`
	NotReversible string `json:"not_reversible,omitempty"`
	// Exits are the exit codes of the commands of a proposal of free commands that ran, in order; a command
	// after the first failure has none. Earlier entries have no such field and read as before.
	Exits []int `json:"exits,omitempty"`
	// SubmitterUID and SubmitterName are the user who submitted the proposal of free commands (UID 0, root,
	// is left out); the name is shown text with control characters replaced.
	SubmitterUID  int             `json:"submitter_uid,omitempty"`
	SubmitterName string          `json:"submitter_name,omitempty"`
	Previous      json.RawMessage `json:"previous,omitempty"`
	Check         string          `json:"check"`
	CheckError    string          `json:"check_error,omitempty"`
	Restored      bool            `json:"restored"`
	Error         string          `json:"error,omitempty"`
	// UndoOf names the entry an undo reverts; UndoneBy names the undo that reverted this entry.
	UndoOf   string `json:"undo_of,omitempty"`
	UndoneBy string `json:"undone_by,omitempty"`
	// RevertAt is the deadline after which the root helper takes the change back; zero means none. It is there before
	// the first command runs and moves when the change stands. Earlier entries have no such field and read as before.
	RevertAt time.Time `json:"revert_at,omitzero"`
	// RevertOrderedAt is when the change stood and its deadline was ordered; a login that confirms the change must
	// begin after it.
	RevertOrderedAt time.Time `json:"revert_ordered_at,omitzero"`
	// ConfirmedAt is when a new login confirmed the change, so that it is not taken back; zero means not confirmed.
	ConfirmedAt time.Time `json:"confirmed_at,omitzero"`
	// RevertEndedAt is when the deadline ended: the order was removed with the program, the take-back of a change that
	// did not finish failed, or the second attempt of a NotRestored change began. Zero means it has not.
	RevertEndedAt time.Time `json:"revert_ended_at,omitzero"`
	// NotRestored says that a change with a deadline did not succeed and its immediate take-back failed, so that what
	// stands of it is still there. RevertAt is then the time of the one second attempt. Earlier entries have no such
	// field and stay as they are.
	NotRestored bool `json:"not_restored,omitempty"`
	// EndedAt is when the change was done, a take-back of it included. An entry without it did not finish or is from an
	// earlier release.
	EndedAt time.Time `json:"ended_at,omitzero"`
}

// RevertOpen reports whether the change still waits for its deadline: it stands, has not finished or is not restored,
// has one and is neither confirmed, undone nor ended.
func (e Entry) RevertOpen() bool {
	return !e.RevertAt.IsZero() && (e.Result == ResultApplied || e.Result == ResultPending || e.NotRestored) && e.UndoneBy == "" &&
		e.ConfirmedAt.IsZero() && e.RevertEndedAt.IsZero()
}

// unfinished reports whether the change has a deadline and did not finish. For the holder of the lock of the journal, which
// every change holds until it ends, this means that its process is gone.
func (e Entry) unfinished() bool { return e.Result == ResultPending && !e.RevertAt.IsZero() }

// halfMade reports whether the change has a deadline and stands only in part: it did not finish, or it did not succeed
// and was not taken back. Such a change cannot be confirmed, only taken back.
func (e Entry) halfMade() bool { return e.unfinished() || e.NotRestored }

// SecondAttemptAt is when a change that is not restored is tried once more; zero once that attempt began or ended.
func (e Entry) SecondAttemptAt() time.Time {
	if !e.NotRestored || !e.RevertOpen() {
		return time.Time{}
	}
	return e.RevertAt
}

// NotRestoredNote says for a change that is not restored that it still stands and what comes next; "" for every other.
func (e Entry) NotRestoredNote() string {
	if !e.NotRestored || e.UndoneBy != "" {
		return ""
	}
	next := "no further attempt follows; take it back with 'sudo qhost host undo " + e.ID + "'"
	if at := e.SecondAttemptAt(); !at.IsZero() {
		next = "it is tried once more at " + at.UTC().Format(time.RFC3339) +
			"; to take it back now, run 'sudo qhost host undo " + e.ID + "'"
	}
	return "the change is not taken back: " + next
}

var entryID = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{6}Z-[0-9a-f]{6}$`)

// ValidID reports whether s has the form of a journal id.
func ValidID(s string) bool { return entryID.MatchString(s) }

func newID(t time.Time) (string, error) {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return t.UTC().Format("20060102T150405.000000Z") + "-" + hex.EncodeToString(b[:]), nil
}

// Journal is the root-only store of changes.
type Journal struct {
	dir   string
	owner int
}

// OpenJournal creates the directory chain with mode 0700 when it is missing and refuses a directory or an
// entry that is not owned by ownerUID or that is open to group or others. The owner is 0 in production;
// tests pass their own user.
func OpenJournal(dir string, ownerUID int) (*Journal, error) {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("journal directory %q is not absolute", dir)
	}
	if err := ensureDir(filepath.Dir(dir), ownerUID, true); err != nil {
		return nil, err
	}
	if err := ensureDir(dir, ownerUID, false); err != nil {
		return nil, err
	}
	return &Journal{dir: dir, owner: ownerUID}, nil
}

// ensureDir creates a missing directory with 0700 and verifies it. A parent only has to be safe from
// writes by others, because the system directories above it are not ours to change.
func ensureDir(dir string, owner int, parent bool) error {
	fi, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
		fi, err = os.Lstat(dir)
	}
	if err != nil {
		return fmt.Errorf("journal directory: %w", err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("journal path %s is not a directory", dir)
	}
	if uid, ok := ownerOf(fi); !ok || uid != owner {
		return fmt.Errorf("journal path %s is not owned by the expected user", dir)
	}
	if parent {
		if fi.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("journal parent %s is writable by others (mode %04o)", dir, fi.Mode().Perm())
		}
		return nil
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("journal directory %s is open to others (mode %04o)", dir, fi.Mode().Perm())
	}
	return nil
}

func ownerOf(fi os.FileInfo) (int, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}

// Lock serializes root commands on the journal; the returned function releases the lock.
func (j *Journal) Lock() (func(), error) {
	f, err := os.OpenFile(filepath.Join(j.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(f); err != nil {
		f.Close()
		return nil, err
	}
	return func() { _ = filelock.Unlock(f); f.Close() }, nil
}

// ErrBusy: another root command holds the lock of the journal.
var ErrBusy = errors.New("another change of the host is running")

// lockRetry is how often LockWithin tries again.
const lockRetry = 50 * time.Millisecond

// LockWithin is Lock for a caller that cannot wait for a long change: it gives up with ErrBusy after wait.
func (j *Journal) LockWithin(wait time.Duration) (func(), error) {
	f, err := os.OpenFile(filepath.Join(j.dir, ".lock"), os.O_CREATE|os.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(wait); ; time.Sleep(lockRetry) {
		err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return func() { _ = filelock.Unlock(f); f.Close() }, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) || time.Now().After(end) {
			f.Close()
			if errors.Is(err, unix.EWOULDBLOCK) {
				err = ErrBusy
			}
			return nil, err
		}
	}
}

func (j *Journal) path(id string) string { return filepath.Join(j.dir, id+".json") }

// Write stores the entry atomically with mode 0600, replacing an earlier version of the same id.
func (j *Journal) Write(e Entry) error {
	if !ValidID(e.ID) {
		return fmt.Errorf("invalid journal id %q", e.ID)
	}
	if err := j.checkExisting(j.path(e.ID)); err != nil {
		return err
	}
	e.Schema = journalSchema
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(j.dir, "."+e.ID+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(data, '\n'))
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	if err := os.Rename(tmp, j.path(e.ID)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// checkExisting refuses a file of the journal whose format number this version does not read, so it is
// neither replaced nor removed. A file without a number was written before the number existed and is format
// 1. A missing or otherwise unreadable file passes.
func (j *Journal) checkExisting(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return formatnum.CheckJSONMissing(path, "schema", data, 1, journalSchema)
}

// ErrNoEntry marks an id the journal does not hold.
var ErrNoEntry = errors.New("no such journal entry")

// Get reads one entry and refuses a file that is not owned by the expected user or open to others.
func (j *Journal) Get(id string) (Entry, error) {
	if !ValidID(id) {
		return Entry{}, fmt.Errorf("invalid journal id %q", id)
	}
	path := j.path(id)
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Entry{}, ErrNoEntry
	}
	if err != nil {
		return Entry{}, err
	}
	if !fi.Mode().IsRegular() {
		return Entry{}, fmt.Errorf("journal entry %s is not a regular file", id)
	}
	if uid, ok := ownerOf(fi); !ok || uid != j.owner {
		return Entry{}, fmt.Errorf("journal entry %s is not owned by the expected user", id)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return Entry{}, fmt.Errorf("journal entry %s is open to others (mode %04o)", id, fi.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}
	if err := formatnum.CheckJSONMissing(path, "schema", data, 1, journalSchema); err != nil {
		return Entry{}, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return Entry{}, fmt.Errorf("journal entry %s: %w", id, err)
	}
	if e.ID != id {
		return Entry{}, fmt.Errorf("journal entry %s carries another id", id)
	}
	return e, nil
}

func (j *Journal) ids() ([]string, error) {
	files, err := os.ReadDir(j.dir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, f := range files {
		if id, ok := strings.CutSuffix(f.Name(), ".json"); ok && ValidID(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// List returns the entries, newest first.
func (j *Journal) List() ([]Entry, error) {
	ids, err := j.ids()
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- {
		e, err := j.Get(ids[i])
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// Prune removes the oldest entries beyond keep, those of control stations and of qhost itself and all others each on their own. An
// entry with a format number this version does not read stays and counts toward keep, as does one whose deadline is open,
// because the root helper still needs it.
func (j *Journal) Prune(keep int) error {
	ids, err := j.ids()
	if err != nil {
		return err
	}
	if len(ids) <= keep {
		return nil
	}
	var byOrder, others []string
	for _, id := range ids {
		if e, err := j.Get(id); err == nil && (e.Station != "" || e.Automatic) {
			byOrder = append(byOrder, id)
		} else {
			others = append(others, id)
		}
	}
	return errors.Join(j.pruneOldest(others, keep), j.pruneOldest(byOrder, keep))
}

func (j *Journal) pruneOldest(ids []string, keep int) error {
	left := len(ids)
	for _, id := range ids {
		if left <= keep {
			break
		}
		if j.checkExisting(j.path(id)) != nil {
			continue
		}
		if e, err := j.Get(id); err == nil && e.RevertOpen() {
			continue
		}
		if err := os.Remove(j.path(id)); err != nil {
			return err
		}
		left--
	}
	return nil
}
