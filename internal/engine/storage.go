package engine

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RunsKept is how many runs of each stack the history keeps, and with them their logs.
const RunsKept = keepRuns

// Usage is what the engine keeps on disk: the state file and the run logs. Oldest is the start of the oldest
// recorded run and OldestLog the time of the oldest log file; each is zero when there is none.
type Usage struct {
	StateBytes, LogBytes int64
	Oldest, OldestLog    time.Time
}

// Usage measures the state and the run logs. The run history is cut to keepRuns per stack whenever a run
// ends, together with the logs of the runs it drops, so nothing here waits for a cleanup.
func (e *Engine) Usage() Usage {
	var u Usage
	if fi, err := os.Stat(filepath.Join(e.cfg.StateDir, engineDir, stateFile)); err == nil {
		u.StateBytes = fi.Size()
	}
	// The oldest run is last in the newest-first list; a state that cannot be read has no oldest entry.
	if runs, err := e.Runs(""); err == nil && len(runs) > 0 {
		u.Oldest = runs[len(runs)-1].Started
	}
	entries, _ := os.ReadDir(e.logs.dir)
	for _, ent := range entries {
		fi, err := ent.Info()
		if err != nil || !fi.Mode().IsRegular() || !strings.HasSuffix(ent.Name(), logExt) {
			continue
		}
		u.LogBytes += fi.Size()
		if u.OldestLog.IsZero() || fi.ModTime().Before(u.OldestLog) {
			u.OldestLog = fi.ModTime()
		}
	}
	return u
}
