package service

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// observing returns the update under observation whose observation time the failure f began in, nil when none.
func observing(st engine.StackState, f engine.Failure) *engine.Observation {
	o := st.Observe
	if o == nil || o.Commit != st.Deployed || f.Since.Before(o.Since) || !f.Since.Before(o.Until) {
		return nil
	}
	return o
}

// rolledBack tells whether the stack's last run rolled back an update under observation at or after since.
func rolledBack(st engine.StackState, since time.Time) bool {
	r := st.LastRun
	return r != nil && r.Trigger == engine.TriggerObserve && !r.Started.Before(since)
}
