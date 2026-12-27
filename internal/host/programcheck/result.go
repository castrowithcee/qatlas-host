package programcheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const (
	resultFormat = 1
	maxResult    = 8 << 20
)

// Outcome is how a run ended.
type Outcome string

const (
	// Started is a run that is not over: a comparison, or the wait for the end of an installation of packages.
	Started Outcome = "started"
	// Complete is the only outcome after which a program that is not in the list is as its package brought it.
	Complete Outcome = "complete"
	// Incomplete left out some programs, Failed any number of them. What is in the list was found all the same.
	Incomplete Outcome = "incomplete"
	Failed     Outcome = "failed"
)

// Reason is why a run is Incomplete or Failed.
type Reason string

const (
	// ReasonUnread: some programs could not be read.
	ReasonUnread Reason = "unread"
	// ReasonTooMany: more programs differ than the result lists.
	ReasonTooMany Reason = "too-many"
	// ReasonWarning: the package manager complained and may have left out a package.
	ReasonWarning Reason = "package-manager-warning"
	// ReasonDatabase: the package manager could not compare, or its database is damaged or empty.
	ReasonDatabase Reason = "package-database"
	// ReasonUnsupported: the host has no package manager that qhost knows.
	ReasonUnsupported Reason = "unsupported"
	// ReasonPackages: packages were being installed all the time.
	ReasonPackages Reason = "packages-changing"
	// ReasonTime: the run took longer than Limit.
	ReasonTime Reason = "time-limit"
	// ReasonStopped: the run ended without a result, by a stop of the unit, a restart of the host or a crash.
	ReasonStopped Reason = "stopped"
)

var reasons = map[Outcome][]Reason{
	Started: {""}, Complete: {""}, Incomplete: {ReasonUnread, ReasonTooMany, ReasonWarning},
	Failed: {ReasonDatabase, ReasonUnsupported, ReasonPackages, ReasonTime, ReasonStopped},
}

// Program is a program whose content is not the one its package brought.
type Program struct {
	// Path is masked and cut like the traces of the root helper: fit to show, not to open.
	Path string `json:"path"`
	// Package is empty when the package is gone meanwhile.
	Package string `json:"package"`
	// SHA256 is that of what lies there now, see pkgmgr.ChangedProgram. A finding is the pair of path and checksum.
	SHA256 string `json:"sha256"`
}

// Report is the last run.
type Report struct {
	Started time.Time `json:"started"`
	// Finished is zero for a run that is not over, or that nobody saw end.
	Finished time.Time `json:"finished,omitzero"`
	Outcome  Outcome   `json:"outcome"`
	Reason   Reason    `json:"reason,omitempty"`
	// Compared counts the programs with a checksum of their package, WithoutSums the packages with programs that have none.
	Compared    int       `json:"compared"`
	WithoutSums int       `json:"without_sums"`
	Programs    []Program `json:"programs"`
}

type resultDoc struct {
	Format int `json:"format"`
	Report
}

// programs masks what the comparison found; two paths that look the same after that stay two entries by their checksum.
func programs(changed []pkgmgr.ChangedProgram) []Program {
	out := make([]Program, 0, len(changed))
	for _, c := range changed {
		out = append(out, Program{Path: persistence.Mask(c.Path), Package: persistence.Mask(c.Package), SHA256: c.SHA256})
	}
	return out
}

// write replaces the result as a whole and lets the group read it.
func write(path string, group int, r Report) error {
	if r.Programs == nil {
		r.Programs = []Program{}
	}
	data, err := json.Marshal(resultDoc{Format: resultFormat, Report: r})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".result-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(data, '\n'))
	if err = errors.Join(err, tmp.Chown(-1, group), tmp.Chmod(0o640), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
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

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (r Report) valid() bool {
	known := false
	for _, reason := range reasons[r.Outcome] {
		known = known || r.Reason == reason
	}
	if !known || r.Started.IsZero() || r.Finished.IsZero() != (r.Outcome == Started) || r.Compared < 0 || r.WithoutSums < 0 ||
		len(r.Programs) > pkgmgr.MaxChanged {
		return false
	}
	for _, p := range r.Programs {
		if !strings.HasPrefix(p.Path, "/") || persistence.Mask(p.Path) != p.Path || persistence.Mask(p.Package) != p.Package || !sha256Hex.MatchString(p.SHA256) {
			return false
		}
	}
	return true
}
