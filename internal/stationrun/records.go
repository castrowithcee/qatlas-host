package stationrun

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// DefaultDir holds one record for each order that was used. It lies beside the journal of the host changes, out of
// reach of every service.
const DefaultDir = "/var/lib/qhost-host/station-orders"

const (
	recordSchema = 1
	markSchema   = 1
	// markFile holds the latest end of an order whose record was removed.
	markFile = "removed-until.json"
	lockFile = ".lock"
	// tempPrefix begins the name of a file that is not complete yet.
	tempPrefix = ".new-"

	// keepFor is how long the outcome of an order can be asked for.
	keepFor = 7 * 24 * time.Hour
	// maxPerStation bounds the records of one station and maxRecords those of all.
	maxPerStation = 100
	maxRecords    = 1000
	// maxFile bounds a record, whose largest part is the arguments of an order.
	maxFile = stationorder.MaxSize + 4<<10
)

// The reasons a valid order is not claimed.
var (
	errUsed    = errors.New("the order was used before")
	errRemoved = errors.New("the order ends before one whose record was removed; the clock of this host may have been set back")
	errFull    = errors.New("too many orders are kept that have not ended yet")
	errRecent  = errors.New("another order did the same a short while ago")
	// errUnknown: there is no such record for the station that asks.
	errUnknown = errors.New("no such order")
)

// Record is one used order and how it went. It is on disk before the action starts.
type Record struct {
	Schema  int      `json:"schema"`
	Number  string   `json:"number"`
	Station string   `json:"station"`
	Action  string   `json:"action"`
	Args    []string `json:"args"`
	// Expires is the end of the order in seconds of Unix time; until then the number must be known.
	Expires int64     `json:"expires"`
	Started time.Time `json:"started"`
	// State is one of states. A record that says running while nobody holds its lock is of a run
	// that broke off, and reads as unclear.
	State string    `json:"state"`
	Ended time.Time `json:"ended,omitzero"`
	// JournalID and Result are those of the entry in the journal of the host changes, empty when none was completed.
	JournalID string `json:"journal_id,omitempty"`
	Result    string `json:"result,omitempty"`
	// Reason and RestartNeeded are what the control station gets to know beside State.
	Reason        string `json:"reason,omitempty"`
	RestartNeeded bool   `json:"restart_needed,omitempty"`
	// Logged and Reported say that the host service has the outcome in its action log and told the channels.
	Logged   bool `json:"logged,omitempty"`
	Reported bool `json:"reported,omitempty"`
}

// last is the latest known time at which the run did something.
func (rec Record) last() time.Time {
	if rec.Ended.After(rec.Started) {
		return rec.Ended
	}
	return rec.Started
}

type mark struct {
	Schema int `json:"schema"`
	// Until is a time in seconds of Unix time that never goes back: every order that ends by then is refused.
	Until int64 `json:"until"`
}

var numberPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Records keeps the records in Dir, which Owner must own alone.
type Records struct {
	Dir   string
	Owner uint32
	Now   func() time.Time
}

// open opens the folder and locks it against every other change of a record; close ends both.
func (r Records) open() (dir *nofollow.Dir, close func(), err error) {
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return nil, nil, err
	}
	if dir, err = stationperms.OpenFolder(r.Dir, r.Owner); err != nil {
		return nil, nil, err
	}
	lock, err := dir.OpenFile(lockFile, unix.O_CREAT|unix.O_RDWR, 0o600)
	if err == nil {
		if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
			_ = lock.Close()
		}
	}
	if err != nil {
		_ = dir.Close()
		return nil, nil, err
	}
	return dir, func() { _ = lock.Close(); _ = dir.Close() }, nil
}

// claim is the one run of an order: its record and the lock on it, which ends with the process at the latest.
type claim struct {
	rec  Record
	lock *os.File
}

func (c *claim) release() { _ = c.lock.Close() }

// Claim makes o the order of this run alone: when it returns without an error, the record is on disk, and every other
// claim of the number fails from then on. An order that ends before the end of a removed record is refused, so no clock
// that is set back makes a removed number new again. Within gap after an order of any station did the same, the order is
// refused and its number stays unused; the lock of the folder holds that check and the claim together.
func (r Records) Claim(o stationorder.Order, args []string, gap time.Duration) (*claim, error) {
	dir, done, err := r.open()
	if err != nil {
		return nil, err
	}
	defer done()
	until, err := readMark(dir)
	if err != nil {
		return nil, err
	}
	// A record that this version cannot read still blocks its number and counts.
	if _, err := dir.Lstat(o.Number + ".json"); err == nil {
		return nil, errUsed
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if o.Expires <= until {
		return nil, errRemoved
	}
	recs, unreadable, err := readAll(dir)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(recs, func(rec Record) bool {
		return rec.Action == o.Action && slices.Equal(rec.Args, args) && r.Now().Sub(rec.last()) < gap
	}) {
		return nil, errRecent
	}
	if err := r.makeRoom(dir, recs, unreadable, o.Station, until); err != nil {
		return nil, err
	}
	rec := Record{Schema: recordSchema, Number: o.Number, Station: o.Station, Action: o.Action, Args: args, Expires: o.Expires,
		Started: r.Now().UTC(), State: stateRunning}
	return create(dir, rec)
}

// create writes the record under a name of its own, takes its lock and only then links it to its final name, which
// fails when that exists. So a record is never seen in part or without its lock.
func create(dir *nofollow.Dir, rec Record) (*claim, error) {
	f, err := writeTemp(dir, rec)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Remove(filepath.Base(f.Name())) }()
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err == nil {
		err = unix.Linkat(unix.AT_FDCWD, f.Name(), unix.AT_FDCWD, filepath.Join(dir.Path(), rec.Number+".json"), 0)
	}
	if err == nil {
		err = dir.Sync()
	}
	if err != nil {
		_ = f.Close()
		if errors.Is(err, fs.ErrExist) {
			err = errUsed
		}
		return nil, err
	}
	return &claim{rec: rec, lock: f}, nil
}

// writeTemp writes v to a new file of the folder and flushes it to disk.
func writeTemp(dir *nofollow.Dir, v any) (*os.File, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	f, err := dir.CreateTemp(tempPrefix+"*", 0o600)
	if err != nil {
		return nil, err
	}
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	if err != nil {
		_ = f.Close()
		_ = dir.Remove(filepath.Base(f.Name()))
		return nil, err
	}
	return f, nil
}

func replace(dir *nofollow.Dir, name string, v any) error {
	f, err := writeTemp(dir, v)
	if err != nil {
		return err
	}
	_ = f.Close()
	if err = dir.Rename(filepath.Base(f.Name()), name); err != nil {
		_ = dir.Remove(filepath.Base(f.Name()))
		return err
	}
	return dir.Sync()
}

// Finish stores the outcome of a claimed order and gives up its lock. Without a stored outcome the order reads as
// unclear.
func (r Records) Finish(c *claim, state, journalID, result string) error {
	defer c.release()
	dir, done, err := r.open()
	if err != nil {
		return err
	}
	defer done()
	c.rec.State, c.rec.Ended, c.rec.JournalID, c.rec.Result = state, r.Now().UTC(), journalID, result
	return replace(dir, c.rec.Number+".json", c.rec)
}

// Find returns the record of the order number of station.
func (r Records) Find(station, number string) (Record, error) {
	if !numberPattern.MatchString(number) {
		return Record{}, errUnknown
	}
	dir, done, err := r.open()
	if err != nil {
		return Record{}, err
	}
	defer done()
	rec, err := readRecord(dir, number)
	if errors.Is(err, fs.ErrNotExist) || err == nil && rec.Station != station {
		return Record{}, errUnknown
	}
	return rec, err
}

// maxListBytes bounds the orders of one list; the arguments of an order may be large.
const maxListBytes = 64 << 10

// List returns the latest orders of station that are not older than keepFor, the newest first.
func (r Records) List(station string) ([]control.StationOrder, error) {
	dir, done, err := r.open()
	if err != nil {
		return nil, err
	}
	defer done()
	recs, _, err := readAll(dir)
	orders, size := []control.StationOrder{}, 0
	for _, rec := range slices.Backward(recs) {
		if rec.Station != station || r.Now().Sub(rec.Started) > keepFor {
			continue
		}
		for _, a := range rec.Args {
			size += len(a)
		}
		if len(orders) == control.StationMaxOrders || size > maxListBytes {
			break
		}
		s := stateOf(rec)
		orders = append(orders, control.StationOrder{Number: rec.Number, Action: rec.Action, Args: rec.Args, State: rec.State, Started: rec.Started,
			Reason: s.Reason, Ports: s.Ports, RestartNeeded: s.RestartNeeded})
	}
	return orders, err
}

// Open returns the records whose outcome the host service has not told yet, the oldest first.
func (r Records) Open() ([]Record, error) {
	dir, done, err := r.open()
	if err != nil {
		return nil, err
	}
	defer done()
	recs, _, err := readAll(dir)
	return slices.DeleteFunc(recs, func(rec Record) bool { return rec.Reported }), err
}

// Note marks the outcomes of numbers as logged and, with reported, also as told. A number without an outcome is left.
func (r Records) Note(numbers []string, reported bool) error {
	dir, done, err := r.open()
	if err != nil {
		return err
	}
	defer done()
	for _, n := range numbers {
		if !numberPattern.MatchString(n) {
			continue
		}
		rec, err := readRecord(dir, n)
		switch {
		case errors.Is(err, fs.ErrNotExist) || err == nil && rec.State == stateRunning:
			continue
		case err != nil:
			return err
		}
		rec.Logged, rec.Reported = true, rec.Reported || reported
		if err := replace(dir, n+".json", rec); err != nil {
			return err
		}
	}
	return nil
}

// makeRoom removes those of recs that nobody needs any longer, see surplus. It stores the end of the latest removed order
// before it removes one.
func (r Records) makeRoom(dir *nofollow.Dir, recs []Record, unreadable int, station string, until int64) error {
	gone, full := surplus(recs, unreadable, station, r.Now())
	if full {
		return errFull
	}
	if len(gone) == 0 {
		return nil
	}
	for _, rec := range gone {
		until = max(until, rec.Expires)
	}
	if err := replace(dir, markFile, mark{Schema: markSchema, Until: until}); err != nil {
		return err
	}
	for _, rec := range gone {
		if err := dir.Remove(rec.Number + ".json"); err != nil {
			return err
		}
	}
	return nil
}

// surplus returns the records to remove for one more of station: those older than keepFor, and the oldest that are told
// where the station or all together have too many. An order that has not expired, still runs or ended within maxGap is
// never one of them. full says that there is no room even so.
func surplus(recs []Record, unreadable int, station string, now time.Time) (gone []Record, full bool) {
	own, all := 0, len(recs)+unreadable
	for _, rec := range recs {
		if rec.Station == station {
			own++
		}
	}
	for _, rec := range recs {
		mine := rec.Station == station
		if rec.State == stateRunning || rec.Expires >= now.Unix() || now.Sub(rec.last()) <= maxGap {
			continue
		}
		if now.Sub(rec.Started) <= keepFor && !(rec.Reported && (all >= maxRecords || mine && own >= maxPerStation)) {
			continue
		}
		gone = append(gone, rec)
		all--
		if mine {
			own--
		}
	}
	return gone, own >= maxPerStation || all >= maxRecords
}

// readAll returns the records by their start and how many cannot be read, which no run changes or removes. Under the lock
// of the folder a new file of a record is one that a crash left, and goes.
func readAll(dir *nofollow.Dir) (recs []Record, unreadable int, err error) {
	names, err := dir.Names()
	if err != nil {
		return nil, 0, err
	}
	for _, name := range names {
		if strings.HasPrefix(name, tempPrefix) {
			_ = dir.Remove(name)
		}
		number, ok := strings.CutSuffix(name, ".json")
		if !ok || !numberPattern.MatchString(number) {
			continue
		}
		rec, err := readRecord(dir, number)
		if err != nil {
			unreadable++
			continue
		}
		recs = append(recs, rec)
	}
	slices.SortStableFunc(recs, func(a, b Record) int { return cmp.Or(a.Started.Compare(b.Started), cmp.Compare(a.Number, b.Number)) })
	return recs, unreadable, nil
}

// readRecord returns the record of number. One that says running is looked at again once its lock is free, since the
// run stores its outcome before it gives up the lock.
func readRecord(dir *nofollow.Dir, number string) (Record, error) {
	rec, free, err := readOnce(dir, number)
	if err == nil && rec.State == stateRunning && free {
		if rec, _, err = readOnce(dir, number); err == nil && rec.State == stateRunning {
			rec.State = stateUnclear
		}
	}
	return rec, err
}

func readOnce(dir *nofollow.Dir, number string) (rec Record, free bool, err error) {
	f, err := openPlain(dir, number+".json")
	if err != nil {
		return Record{}, false, err
	}
	defer func() { _ = f.Close() }()
	if err = decodeFile(f, recordSchema, &rec); err != nil {
		return Record{}, false, err
	}
	if rec.Number != number || !slices.Contains(states, rec.State) {
		return Record{}, false, &formatnum.DamagedError{File: f.Name()}
	}
	return rec, unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) == nil, nil
}

func readMark(dir *nofollow.Dir) (int64, error) {
	f, err := openPlain(dir, markFile)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	var m mark
	err = decodeFile(f, markSchema, &m)
	return m.Until, err
}

func openPlain(dir *nofollow.Dir, name string) (*os.File, error) {
	f, err := dir.OpenFile(name, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, cmp.Or(err, fmt.Errorf("%s is not a plain file", f.Name()))
	}
	return f, nil
}

func decodeFile(f *os.File, schema int, v any) error {
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return err
	}
	if err := formatnum.CheckJSON(f.Name(), "schema", data, schema); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > maxFile || dec.Decode(v) != nil {
		return &formatnum.DamagedError{File: f.Name()}
	}
	return nil
}

// CheckMark reads the mark in the folder dir and changes nothing. While it cannot be read, no order runs. A missing one
// passes.
func CheckMark(dir string) error {
	d, err := nofollow.Open(dir, "")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	_, err = readMark(d)
	return err
}
