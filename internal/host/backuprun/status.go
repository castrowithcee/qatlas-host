package backuprun

import (
	"time"
)

// The notices the Overview shows for the regular backup while it is switched on.
const (
	// NoticeMissing is no usable result: no run has left one yet or it cannot be read.
	NoticeMissing = "missing"
	// NoticeFailed is a last run that did not save the scope or did not keep the retention.
	NoticeFailed = "failed"
	// NoticeStale is a last run older than StaleAfter.
	NoticeStale = "stale"
)

// staleSlack is added to the longest time between two runs of the schedule before a result counts as too old. A run
// waits for its turn among the heavy tasks, may last hours and a place after midnight lies on the next weekday, so
// a day keeps one late or slow run from raising the notice, while a run that never came raises it a day later.
const staleSlack = 24 * time.Hour

// StaleAfter is how old the last result may be for the weekdays of the backup place, which has tells: the longest time
// between two of its days, a week for a single day or none (has nil), plus staleSlack.
func StaleAfter(has func(time.Weekday) bool) time.Duration {
	longest, last := 1, -1
	// Two weeks of days, so a gap across the turn of the week counts too.
	for i := 0; i < 14; i++ {
		if has == nil || !has(time.Weekday(i%7)) {
			continue
		}
		if last >= 0 {
			longest = max(longest, i-last)
		}
		last = i
	}
	if last < 0 {
		longest = 7
	}
	return time.Duration(longest)*24*time.Hour + staleSlack
}

// Notice is what the Overview shows about the last result r of a backup that is switched on, empty when all is well.
// r is nil when no usable result exists.
func Notice(r *Result, now time.Time, stale time.Duration) string {
	switch {
	case r == nil:
		return NoticeMissing
	case !r.OK():
		return NoticeFailed
	case now.Sub(r.Finished) > stale:
		return NoticeStale
	}
	return ""
}
