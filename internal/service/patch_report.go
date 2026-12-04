package service

import (
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// reportPatches hands the patches a check found for a readable stack to the notifications.
func (u stackUpdater) reportPatches(st stacks.Stack, check engine.UpdateCheck) {
	if u.patches != nil && st.Err == nil && len(check.Patches) > 0 {
		u.patches(st.Name, check.Patches)
	}
}

// appendIf appends name to list when ok.
func appendIf(list []string, name string, ok bool) []string {
	if ok {
		return append(list, name)
	}
	return list
}
