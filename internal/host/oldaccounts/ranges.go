package oldaccounts

import (
	"fmt"
	"slices"
	"strings"
)

// Subordinate numbers: the files of a rootless engine belong to numbers of the range of its account, so an account gets
// the ranges it had or none.

const (
	// minSubID is above every number an account or a service gets by itself.
	minSubID = 1 << 16
	// maxRanges bounds the ranges of one account in one file.
	maxRanges = 16
)

// ranges are the ranges the account gets, or why it gets none.
func (p planner) ranges(owner string) (uids, gids []Range, conflict string) {
	uids, gids = Of(p.old.SubUIDs, owner), Of(p.old.SubGIDs, owner)
	if len(uids)+len(gids) == 0 {
		return nil, nil, ""
	}
	var usedUIDs, usedGIDs []Range
	for _, a := range p.here.Accounts {
		usedUIDs = append(usedUIDs, Range{Owner: a.Name, Start: uint64(max(a.UID, 0)), Count: 1})
	}
	for _, g := range p.here.Groups {
		usedGIDs = append(usedGIDs, Range{Owner: g.Name, Start: uint64(max(g.GID, 0)), Count: 1})
	}
	for _, f := range []struct {
		file              string
		want, other, here []Range
	}{{"/etc/subuid", uids, append(usedUIDs, p.old.SubUIDs...), p.here.SubUIDs}, {"/etc/subgid", gids, append(usedGIDs, p.old.SubGIDs...), p.here.SubGIDs}} {
		if c := rangeConflict(owner, f.want, append(f.other, f.here...)); c != "" {
			return nil, nil, "it comes without its subordinate numbers " + rangeText(f.want) + " of " + f.file + ", which " + c +
				": give it free ones with usermod, and bring the stacks of its rootless engine back with restore-stack, which converts the owners"
		}
	}
	return uids, gids, ""
}

func rangeConflict(owner string, want, used []Range) string {
	if len(want) > maxRanges {
		return "are too many"
	}
	for i, r := range want {
		if r.Count == 0 || r.Start < minSubID || r.Start+r.Count-1 > maxID {
			return "are no usable range"
		}
		for _, o := range want[:i] {
			if overlap(r, o) {
				return "overlap each other"
			}
		}
		for _, o := range used {
			if o.Owner != owner && overlap(r, o) {
				return fmt.Sprintf("overlap the numbers of %.40q", o.Owner)
			}
		}
	}
	return ""
}

func overlap(a, b Range) bool { return a.Start < b.Start+b.Count && b.Start < a.Start+a.Count }

// rangesHere says how the ranges of an account that is here differ from those of the old server, empty when they do not
// or when it had none.
func (p planner) rangesHere(owner string) string {
	for _, f := range []struct {
		file      string
		old, here []Range
	}{{"/etc/subuid", Of(p.old.SubUIDs, owner), Of(p.here.SubUIDs, owner)}, {"/etc/subgid", Of(p.old.SubGIDs, owner), Of(p.here.SubGIDs, owner)}} {
		if len(f.old) > 0 && !slices.Equal(f.old, f.here) {
			return "its subordinate numbers of " + f.file + " are " + rangeText(f.here) + " here instead of " + rangeText(f.old) +
				": bring the stacks of its rootless engine back with restore-stack, which converts the owners"
		}
	}
	return ""
}

func rangeText(list []Range) string {
	if len(list) == 0 {
		return "none"
	}
	var out []string
	for _, r := range list[:min(len(list), 3)] {
		out = append(out, r.Text())
	}
	return strings.Join(out, ", ")
}

// Text is the range as usermod takes it: its first and its last number.
func (r Range) Text() string { return fmt.Sprintf("%d-%d", r.Start, r.Start+max(r.Count, 1)-1) }
