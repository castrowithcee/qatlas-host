package control

import "slices"

// FindingNameCollision is the finding of a stack whose name a stack of another source already uses; it is
// never deployed.
const FindingNameCollision = "name-collision"

// Primary reports whether stacks[i] stands for its name: when several sources list a name, the entry that is
// neither blocked by FindingNameCollision nor removed, else the first one not blocked, else the first.
func Primary(stacks []StackStatus, i int) bool {
	rank := func(s *StackStatus) int {
		switch {
		case slices.ContainsFunc(s.Findings, func(f FindingInfo) bool { return f.Kind == FindingNameCollision }):
			return 0
		case s.Removed:
			return 1
		}
		return 2
	}
	best := i
	for j := range stacks {
		s, b := &stacks[j], &stacks[best]
		if s.Name == b.Name && (rank(s) > rank(b) || rank(s) == rank(b) && j < best) {
			best = j
		}
	}
	return best == i
}
