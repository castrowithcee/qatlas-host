package service

import "github.com/castrowithcee/qatlas-host/internal/engine"

// busyStacks returns the stacks a reading must not judge: those with a run or action active in either snapshot,
// and those whose slot was claimed or given up between them. The latter covers an action that ran wholly inside
// the reading, such as a quick restart whose stopped containers the list caught. The exception ends with that
// reading, so it cannot hide a failure that is still there at the next one.
func busyStacks(before, after engine.Snapshot) map[string]bool {
	busy := map[string]bool{}
	for n := range before.Active {
		busy[n] = true
	}
	for n := range after.Active {
		busy[n] = true
	}
	for n, c := range after.Claims {
		if before.Claims[n] != c {
			busy[n] = true
		}
	}
	return busy
}
