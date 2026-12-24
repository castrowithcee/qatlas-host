// Package movepreview weighs the selected stacks of a move against what the target has. It only reads its input.
package movepreview

import (
	"cmp"
	"regexp"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Eligible tells whether a host of that role and release can be the source or the target of a move: it returns a
// control.ControlMoveHost.Reason with the release it needs, both empty when it can. A release that is unknown or not
// of the form of one does not rule the host out; the host then says itself whether it answers.
func Eligible(role, version string) (reason, needs string) {
	switch {
	case role != control.StationRolePropose:
		return control.MoveHostReadOnly, ""
	case Older(version, control.StationMovePreviewSince):
		return control.MoveHostTooOld, control.StationMovePreviewSince
	}
	return "", ""
}

var release = regexp.MustCompile(`^v?([0-9]{1,9})\.([0-9]{1,9})\.([0-9]{1,9})(?:-rc\.([0-9]{1,9}))?$`)

// noCandidate orders a release after its release candidates.
const noCandidate = 1 << 30

func parts(v string) (out [4]int, ok bool) {
	m := release.FindStringSubmatch(v)
	if m == nil {
		return out, false
	}
	for i := range out {
		n, err := strconv.Atoi(cmp.Or(m[i+1], strconv.Itoa(noCandidate)))
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Older reports whether a is an earlier release than b; false when either is none.
func Older(a, b string) bool {
	x, okA := parts(a)
	y, okB := parts(b)
	for i := range x {
		if okA && okB && x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}
