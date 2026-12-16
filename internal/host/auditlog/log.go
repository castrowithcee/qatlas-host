package auditlog

import (
	"fmt"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/auditlog"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// RetentionDays is how long a day file is kept.
	RetentionDays = 90

	lockName = ".lock"
)

// The kit types qhost's callers work with.
type (
	// Record is one parsed line: its sequence number, time and Entry.
	Record = kit.Record[Entry]
	// Report is the result of Verify.
	Report = kit.Report
	// DayReport is one day file's part of a Report.
	DayReport = kit.DayReport
)

// ErrBadCursor reports a Query.After that is not a value Read handed out.
var ErrBadCursor = kit.ErrBadCursor

// Logger appends entries to the day files of one directory.
type Logger struct{ log *kit.Log[Entry] }

// Open returns a logger for dir. It touches no file: the directory and its files are created on the first
// Append. A line that does not parse is documented by a marker instead of refusing the next entry.
func Open(dir string) (*Logger, error) {
	log, err := newLog(dir, nil)
	if err != nil {
		return nil, err
	}
	return &Logger{log: log}, nil
}

// newLog is the kit log with qhost's options; now is its clock, nil for the system clock.
func newLog(dir string, now func() time.Time) (*kit.Log[Entry], error) {
	log, err := kit.New(kit.Options[Entry]{
		Dir: dir, LockName: lockName, Validate: Entry.Validate,
		RetentionDays: RetentionDays, TornLine: kit.TornLineDocument, Now: now,
	})
	if err != nil {
		return nil, fmt.Errorf("open the action log: %w", err)
	}
	return log, nil
}

// Append writes one entry for a completed action. A returned error means the entry might not be durable; the
// caller reports it and never changes the result of the action.
func (l *Logger) Append(f Fields) error { return l.log.Append(f.entry()) }

// Query selects the action entries Read returns. Zero values leave a filter open; Limit must be positive.
type Query struct {
	// From and To bound the entry time, both inclusive.
	From, To time.Time
	Action   string
	Result   string
	Limit    int
	// After is the Next value of the previous Page; empty starts at the newest entry.
	After string
}

// Page is one slice of the matching action entries, newest first. Next is non-empty when more match.
type Page struct {
	Records []Record
	Next    string
}

// Read returns the action entries of dir that match q, newest first.
func Read(dir string, q Query) (Page, error) {
	log, err := newLog(dir, nil)
	if err != nil {
		return Page{}, err
	}
	page, err := log.Read(kit.Query[Entry]{
		From: q.From, To: q.To, Limit: q.Limit, After: q.After,
		Match: func(r Record) bool {
			return (q.Action == "" || r.Entry.Action == q.Action) && (q.Result == "" || r.Entry.Result == q.Result)
		},
	})
	if err != nil {
		return Page{}, err
	}
	for _, r := range page.Records {
		if err := checkFormat(r.Entry); err != nil {
			return Page{}, err
		}
	}
	return Page{Records: page.Records, Next: page.Next}, nil
}

// LastByStation returns the time of the newest entry of each of ids that names it as its control station, for the
// ids that have one. It reads the day files newest first in one pass and stops once every id is found; an id that
// has no entry makes it read the whole retention. service is the UID of the host service: what it did itself, such as
// the swap of its own key at a host where it has the same id, is no access of a station here.
func LastByStation(dir string, ids []string, service uint32) (map[string]time.Time, error) {
	last := map[string]time.Time{}
	if len(ids) == 0 {
		return last, nil
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	log, err := newLog(dir, nil)
	if err != nil {
		return nil, err
	}
	// Limit is the number of ids and a page ends at the entry after the last one it holds, so once all are found
	// every entry matches and the read ends at the next one.
	page, err := log.Read(kit.Query[Entry]{Limit: len(want), Match: func(r Record) bool {
		if len(last) == len(want) {
			return true
		}
		id := r.Entry.Station
		own := stationSide[r.Entry.Action] || r.Entry.ClientUID != nil && *r.Entry.ClientUID == service
		if _, seen := last[id]; id == "" || !want[id] || seen || own {
			return false
		}
		last[id] = r.Time
		return true
	}})
	if err != nil {
		return nil, err
	}
	for _, r := range page.Records {
		if err := checkFormat(r.Entry); err != nil {
			return nil, err
		}
	}
	return last, nil
}

// checkFormat refuses a line whose number this version does not read. A line without a number was written
// before numbers existed and reads as format 1.
func checkFormat(e Entry) error {
	return formatnum.Check("action log", "format", e.Format, EntryFormat, 0)
}

// Verify checks the hash chain of the day files of dir. No key is held, so the signature of a line that an
// earlier version wrote is not checked and the day counts it as unchecked.
func Verify(dir string) (Report, error) {
	log, err := newLog(dir, nil)
	if err != nil {
		return Report{}, err
	}
	report, err := log.Verify(nil)
	if err != nil {
		return Report{}, err
	}
	// The kit validates only on append, so the numbers of the lines on disk are checked here.
	days, err := log.VerifyLines(nil, "", "")
	if err != nil {
		return Report{}, err
	}
	for _, d := range days {
		for _, l := range d.Lines {
			if l.Parsed && l.Record.Kind == "" {
				if err := checkFormat(l.Record.Entry); err != nil {
					return Report{}, err
				}
			}
		}
	}
	return report, nil
}

// ProblemDetail is the sentence for the first problem of a day, or "" when it has none.
func ProblemDetail(d DayReport) string {
	switch d.Problem {
	case kit.ProblemNone:
		return ""
	case kit.ProblemUnparsable:
		return "a line does not parse as a log entry"
	case kit.ProblemGenesis:
		return "the first entry does not chain from the genesis hash"
	case kit.ProblemMissing:
		return fmt.Sprintf("entries before sequence %d are missing without a retention cut", d.ProblemSeq)
	case kit.ProblemChain:
		return fmt.Sprintf("entry with sequence %d does not chain from the previous entry", d.ProblemSeq)
	}
	return string(d.Problem)
}
