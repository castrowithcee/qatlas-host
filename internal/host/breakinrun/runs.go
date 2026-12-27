package breakinrun

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

const (
	runsFile    = "runs.json"
	runsFormat  = 1
	maxRunsFile = 1 << 20
	// keepRuns is how long an answered login is kept. It is far above maxAge, after which nobody can order it again.
	keepRuns = breakin.Window
)

type run struct {
	// Login names the answered login, see login.key.
	Login string    `json:"login"`
	Time  time.Time `json:"time"`
}

type runsDoc struct {
	Format int   `json:"format"`
	Runs   []run `json:"runs"`
}

// Runs keeps which logins were answered in Dir, which Owner must own alone. The caller holds the lock of the journal of
// the host changes, so two orders at the same time count one after the other.
type Runs struct {
	Dir   string
	Owner uint32
}

// Claim counts the answer to a login. When it returns without an error, the answer is on disk and never given again. A
// file in doubt is an error, so nothing runs that cannot be counted.
func (r Runs) Claim(login string, now time.Time) error {
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	dir, err := stationperms.OpenFolder(r.Dir, r.Owner)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	var d runsDoc
	if err := readDoc(dir, runsFile, maxRunsFile, runsFormat, &d); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if slices.ContainsFunc(d.Runs, func(x run) bool { return x.Login == login }) {
		return &Error{CodeRepeated}
	}
	// A run in the future, after the clock was set back, counts as well.
	lastHour := 0
	d.Runs = slices.DeleteFunc(d.Runs, func(x run) bool {
		if x.Time.After(now.Add(-time.Hour)) {
			lastHour++
		}
		return x.Time.Before(now.Add(-keepRuns))
	})
	if lastHour >= breakin.MaxPerHour {
		return &Error{CodeLimit}
	}
	d.Format, d.Runs = runsFormat, append(d.Runs, run{login, now.UTC()})
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return replaceIn(dir, runsFile, data, 0o600)
}
