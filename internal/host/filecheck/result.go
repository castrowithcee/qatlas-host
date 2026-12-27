package filecheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
)

const (
	resultFormat = 1
	maxResult    = 16 << 20
)

// Outcome is how a run ended.
type Outcome string

const (
	// Started is a run that is not over.
	Started Outcome = "started"
	// Complete is the only outcome after which a file that is not in the list is as in the stored state.
	Complete Outcome = "complete"
	// Incomplete left out some files, Failed told nothing: the groups are those of the run before.
	Incomplete Outcome = "incomplete"
	Failed     Outcome = "failed"
)

// Reason is why a run is Incomplete or Failed.
type Reason string

const (
	// ReasonUnread: some files could not be read.
	ReasonUnread Reason = "unread"
	// ReasonTooMany: more files changed than are kept by name.
	ReasonTooMany Reason = "too-many"
	// ReasonTool: AIDE is missing, could not run or left no database.
	ReasonTool Reason = "aide"
	// ReasonState: the stored state is damaged or cannot be written.
	ReasonState Reason = "stored-state"
	// ReasonDatabase: the database of the package manager cannot be read, so nothing would be explained.
	ReasonDatabase Reason = "package-database"
	// ReasonChanging: packages were installed or qhost changed the host all the time.
	ReasonChanging Reason = "host-changing"
	// ReasonTime: the run took longer than Limit.
	ReasonTime Reason = "time-limit"
	// ReasonStopped: the run ended without a result, by a stop of the unit, a restart of the host or a crash.
	ReasonStopped Reason = "stopped"
)

var reasons = map[Outcome][]Reason{
	Started: {""}, Complete: {""}, Incomplete: {ReasonUnread, ReasonTooMany},
	Failed: {ReasonTool, ReasonState, ReasonDatabase, ReasonChanging, ReasonTime, ReasonStopped},
}

// File is one open change. Its number belongs to this content of the file.
type File struct {
	ID int64 `json:"id"`
	// Path is masked and cut like the traces of the root helper: fit to show, not to open.
	Path  string    `json:"path"`
	Since time.Time `json:"since"`
}

// Group are all open changes of one kind below one folder. Its number belongs to exactly these changes.
type Group struct {
	ID     int64  `json:"id"`
	Folder string `json:"folder"`
	Kind   Kind   `json:"kind"`
	Count  int    `json:"count"`
	// New counts those that the last run found first, LastFile is the highest number of a file and Since when the latest of
	// them was found.
	New      int       `json:"new"`
	LastFile int64     `json:"last_file"`
	Since    time.Time `json:"since"`
	// Files names some of them.
	Files []File `json:"files"`
}

// Report is the last run with all that is open.
type Report struct {
	Started time.Time `json:"started"`
	// Finished is zero for a run that is not over, or that nobody saw end.
	Finished time.Time `json:"finished,omitzero"`
	Outcome  Outcome   `json:"outcome"`
	Reason   Reason    `json:"reason,omitempty"`
	// Baseline is when the stored state was made anew; the numbers of the changes begin again with it.
	Baseline time.Time `json:"baseline,omitzero"`
	// Compared counts the files, Explained the changes that went into the stored state without a word, Unread the files that
	// could not be read, Open those that nobody accepted.
	Compared  int `json:"compared"`
	Explained int `json:"explained"`
	Unread    int `json:"unread"`
	Open      int `json:"open"`
	// Groups are all open changes, with those of earlier runs.
	Groups []Group `json:"groups"`
}

type resultDoc struct {
	Format int `json:"format"`
	Report
}

// writeResult replaces the result as a whole and lets the group read it.
func (s store) writeResult(name string, group int, r Report) error {
	if r.Groups == nil {
		r.Groups = []Group{}
	}
	data, err := json.Marshal(resultDoc{Format: resultFormat, Report: r})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.file(name)+tmpSuffix, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return finishFile(f, s.file(name), errors.Join(err, f.Chown(-1, group), f.Chmod(0o640)))
}

// Read returns the last run from the file at path, and false when there was none yet. now ends a run that nobody saw end:
// after MaxRun one that is Started counts as Failed with ReasonStopped. The caller takes the file as foreign data.
func Read(path string, now time.Time) (Report, bool, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxResult {
		return Report{}, false, fmt.Errorf("%s is no file of at most %d bytes", path, maxResult)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxResult))
	if err != nil {
		return Report{}, false, err
	}
	if err := formatnum.CheckJSON(path, "format", data, resultFormat); err != nil {
		return Report{}, false, err
	}
	var d resultDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || !d.valid() {
		return Report{}, false, &formatnum.DamagedError{File: path}
	}
	r := d.Report
	if r.Outcome == Started && now.Sub(r.Started) > MaxRun {
		r.Outcome, r.Reason = Failed, ReasonStopped
	}
	return r, true, nil
}

func (r Report) valid() bool {
	return slices.Contains(reasons[r.Outcome], r.Reason) && !r.Started.IsZero() && r.Finished.IsZero() == (r.Outcome == Started) &&
		min(r.Compared, r.Explained, r.Unread, r.Open) >= 0 && !slices.ContainsFunc(r.Groups, func(g Group) bool { return !g.valid() })
}

func (g Group) valid() bool {
	return g.ID > 0 && shown(g.Folder) && g.Count > 0 && g.New >= 0 && len(g.Files) <= maxNamed &&
		slices.Contains([]Kind{New, Changed, Deleted}, g.Kind) &&
		!slices.ContainsFunc(g.Files, func(f File) bool { return f.ID <= 0 || !shown(f.Path) })
}

// shown reports whether the path is fit to show.
func shown(p string) bool { return strings.HasPrefix(p, "/") && persistence.Mask(p) == p }
