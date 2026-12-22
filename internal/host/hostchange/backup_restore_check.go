package hostchange

import (
	"maps"
	"slices"
	"strings"
)

// RestoreCheck is one entry of a step that brings qhost or its stacks back. Problem is why it never comes back, Present
// that it is here already, Off that it is left out unless chosen, and Notes what to know before. ID is the argument of
// the action, Name what a person reads. A row of the kind ServiceGroupInfo only names what stays out.
type RestoreCheck struct {
	ID, Kind, Name, Problem string
	Present, Off            bool
	Notes                   []string
}

// infoRow names what a step leaves, nothing when names is empty.
func infoRow(id, why string, names map[string]bool) []RestoreCheck {
	if len(names) == 0 {
		return nil
	}
	return []RestoreCheck{{ID: id, Name: id, Kind: ServiceGroupInfo, Problem: why + ": " + strings.Join(slices.Sorted(maps.Keys(names)), ", ")}}
}
