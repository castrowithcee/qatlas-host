// Package version selects the update target of one image variable from the tags of its repository. It is
// pure: it does no I/O.
//
// Rules:
//   - A tag is comparable if it is a complete MAJOR.MINOR.PATCH version (SemVer or CalVer) with an optional
//     prefix of any text before it ("v", "apache-", "version-v"). Each part is compared as a number, so "26.09.1"
//     and "26.9.1" are the same version; for CalVer the first part (the year) counts as major. Incomplete
//     versions such as "1.2", "22.04" or "16" and everything else are ignored as candidates.
//   - Candidates with the same numbers differ only in zero padding. The one padded like the current tag wins,
//     otherwise the smaller string.
//   - Text after the first "-" is the variant ("alpine", "apache"), except a trailing build such as "-ls45" or
//     "-r3" (see buildMarks). Only tags with exactly the prefix, variant and build marker of the current tag are
//     candidates. A suffix whose first dot- or dash-separated part is a number or one of alpha, beta, rc, pre,
//     preview, dev, snapshot, nightly, canary, next, test or milestone (optionally followed by digits) is a
//     SemVer pre-release, not a variant, and is never offered.
//   - The build number orders tags of the same version: a higher build is an update, and it counts as a patch
//     for the ceiling. A higher version beats any build of a lower one.
//   - The filter is applied unanchored to the whole candidate tag.
package version

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Ceilings: how far an automatic update may move.
const (
	CeilingPatch = "patch"
	CeilingMinor = "minor"
	CeilingMajor = "major"
)

// Status is the outcome of a selection.
type Status string

const (
	// StatusCurrent means no candidate is allowed that is higher than the current tag.
	StatusCurrent Status = "current"
	// StatusUpdate means Selected is higher than the current tag and within the ceiling.
	StatusUpdate Status = "update"
	// StatusNotComparable means the current tag cannot be ordered against other tags; see Reason.
	StatusNotComparable Status = "not-comparable"
)

// Reasons for StatusNotComparable.
const (
	// ReasonNotSemver: the current tag is not a complete MAJOR.MINOR.PATCH version, for example "latest", "16" or "1.2".
	ReasonNotSemver = "not-semver"
	// ReasonPrerelease: the current tag is a pre-release, whose variant cannot be told from its suffix.
	ReasonPrerelease = "prerelease"
)

// Input is one selection request.
type Input struct {
	// Current is the tag the variable is on.
	Current string
	// Candidates are the tags of the repository, in any order.
	Candidates []string
	// Ceiling is CeilingPatch, CeilingMinor or CeilingMajor; empty means CeilingMinor.
	Ceiling string
	// Filter, if set, restricts the candidates; it is not applied to Current.
	Filter *regexp.Regexp
	// LineMinor makes (major, minor) the release line Path steps through; false makes it the major version.
	LineMinor bool
}

// Result is the outcome for one variable.
type Result struct {
	Status Status
	// Reason is set for StatusNotComparable.
	Reason string
	// Current is the tag as given.
	Current string
	// Selected is the tag to move to. Without an allowed higher candidate it equals Current. It is empty for
	// StatusNotComparable.
	Selected string
	// MajorAvailable is the highest stable, filter-passing tag of the same variant with a higher major version
	// than Current. It is set only if the ceiling is below major, and such an update is never automatic.
	MajorAvailable string
}

func (a parsedTag) less(b parsedTag) bool {
	if a.major != b.major {
		return a.major < b.major
	}
	if a.minor != b.minor {
		return a.minor < b.minor
	}
	if a.patch != b.patch {
		return a.patch < b.patch
	}
	return a.build < b.build
}

// preferred reports whether a beats b, which has the same numbers, as the tag to offer for cur.
func preferred(cur, a, b parsedTag) bool {
	if sa, sb := a.digits == cur.digits, b.digits == cur.digits; sa != sb {
		return sa
	}
	return a.tag < b.tag
}

// higher reports whether a is a better pick than b: higher numbers, then preferred.
func higher(cur, a, b parsedTag) bool {
	if b.less(a) {
		return true
	}
	return !a.less(b) && preferred(cur, a, b)
}

// Select picks the update target for in.Current. The only error is an unknown ceiling.
func Select(in Input) (Result, error) {
	ceiling := in.Ceiling
	if ceiling == "" {
		ceiling = CeilingMinor
	}
	if ceiling != CeilingPatch && ceiling != CeilingMinor && ceiling != CeilingMajor {
		return Result{}, fmt.Errorf("unsupported ceiling %q: use patch, minor or major", in.Ceiling)
	}
	res := Result{Current: in.Current}
	cur, kind := parseTag(in.Current)
	switch kind {
	case kindInvalid:
		res.Status, res.Reason = StatusNotComparable, ReasonNotSemver
		return res, nil
	case kindPrerelease:
		res.Status, res.Reason = StatusNotComparable, ReasonPrerelease
		return res, nil
	}

	var best, bestMajor *parsedTag
	for _, tag := range in.Candidates {
		p, ok := candidate(cur, tag, in.Filter)
		if !ok {
			continue
		}
		if p.major > cur.major && (bestMajor == nil || higher(cur, p, *bestMajor)) {
			bestMajor = &p
		}
		if allowed(cur, p, ceiling) && (best == nil || higher(cur, p, *best)) {
			best = &p
		}
	}
	res.Status, res.Selected = StatusCurrent, in.Current
	if best != nil {
		res.Status, res.Selected = StatusUpdate, best.tag
	}
	if ceiling != CeilingMajor && bestMajor != nil {
		res.MajorAvailable = bestMajor.tag
	}
	return res, nil
}

// candidate parses tag and reports whether it is a stable, higher tag of cur's line that passes filter.
func candidate(cur parsedTag, tag string, filter *regexp.Regexp) (parsedTag, bool) {
	p, kind := parseTag(tag)
	if kind != kindOK || !cur.sameVariant(p) || !cur.less(p) || (filter != nil && !filter.MatchString(tag)) {
		return parsedTag{}, false
	}
	return p, true
}

// allowed reports whether p, which is higher than cur, stays within the ceiling.
func allowed(cur, p parsedTag, ceiling string) bool {
	switch ceiling {
	case CeilingPatch:
		return p.major == cur.major && p.minor == cur.minor
	case CeilingMinor:
		return p.major == cur.major
	}
	return true
}

// AboveCeiling reports whether target is a higher version than current and lies above the ceiling, that is a
// step the stack does not take by itself. Prefix and variant are ignored, so release tags such as "v2.0.0" can be
// compared; an unknown or empty ceiling counts as minor, as in Select.
func AboveCeiling(current, target, ceiling string) bool {
	c, okCurrent := Split(current)
	t, okTarget := Split(target)
	if !okCurrent || !okTarget || c.Compare(t.Core) >= 0 {
		return false
	}
	switch ceiling {
	case CeilingPatch:
		return t.Major != c.Major || t.Minor != c.Minor
	case CeilingMajor:
		return false
	}
	return t.Major != c.Major
}

// Errors of Path. Their texts are fixed and may be shown as they are.
var (
	ErrNotComparable = errors.New("the current version is not a complete stable MAJOR.MINOR.PATCH version")
	ErrNotOffered    = errors.New("the version is not in the tag list of the registry")
	ErrOtherVariant  = errors.New("the version is not a stable version of the same variant as the current one")
	ErrNotHigher     = errors.New("the version is not higher than the current one")
	ErrFiltered      = errors.New("the version does not match the tag filter of the variable")
)

// Path returns the versions an update from in.Current to target passes through, target last. target must be
// one of in.Candidates, of the same prefix and variant as Current, higher than it and pass in.Filter; the
// ceiling is not applied, the caller has chosen target. With stepwise, the highest allowed candidate of each
// major version from Current's up to the one below target's comes first, so no major version is skipped.
// With in.LineMinor every (major, minor) release line is a step of its own, whatever stepwise says.
func Path(in Input, target string, stepwise bool) ([]string, error) {
	cur, kind := parseTag(in.Current)
	if kind != kindOK {
		return nil, ErrNotComparable
	}
	if !slices.Contains(in.Candidates, target) {
		return nil, ErrNotOffered
	}
	to, kind := parseTag(target)
	switch {
	case kind != kindOK || !cur.sameVariant(to):
		return nil, ErrOtherVariant
	case !cur.less(to):
		return nil, ErrNotHigher
	case in.Filter != nil && !in.Filter.MatchString(target):
		return nil, ErrFiltered
	}
	if !stepwise && !in.LineMinor {
		return []string{target}, nil
	}
	return append(lineSteps(in, cur, to), target), nil
}

// lineSteps returns the highest candidate of each release line from cur's up to the one below to's, lowest line
// first.
func lineSteps(in Input, cur, to parsedTag) []string {
	best := map[[2]uint64]parsedTag{}
	end := lineKey(to, in.LineMinor)
	for _, tag := range in.Candidates {
		p, ok := candidate(cur, tag, in.Filter)
		k := lineKey(p, in.LineMinor)
		if !ok || slices.Compare(k[:], end[:]) >= 0 {
			continue
		}
		if b, ok := best[k]; !ok || higher(cur, p, b) {
			best[k] = p
		}
	}
	keys := slices.SortedFunc(maps.Keys(best), func(a, b [2]uint64) int { return slices.Compare(a[:], b[:]) })
	path := make([]string, 0, len(keys)+1)
	for _, k := range keys {
		path = append(path, best[k].tag)
	}
	return path
}

// lineKey is the release line of p: its major version, or with minor its major and minor version.
func lineKey(p parsedTag, minor bool) [2]uint64 {
	if minor {
		return [2]uint64{p.major, p.minor}
	}
	return [2]uint64{p.major}
}

// Core is the ordered part of a tag: the numbers of MAJOR.MINOR.PATCH.
type Core struct {
	Major, Minor, Patch uint64
	// Prerelease reports a SemVer pre-release suffix, such as "rc1". A variant suffix such as "alpine" does not
	// set it.
	Prerelease bool
}

// Compare orders by the three numbers only and returns -1, 0 or 1.
func (c Core) Compare(o Core) int {
	a, b := parsedTag{major: c.Major, minor: c.Minor, patch: c.Patch}, parsedTag{major: o.Major, minor: o.Minor, patch: o.Patch}
	switch {
	case a.less(b):
		return -1
	case b.less(a):
		return 1
	}
	return 0
}

// String is "MAJOR.MINOR.PATCH".
func (c Core) String() string { return fmt.Sprintf("%d.%d.%d", c.Major, c.Minor, c.Patch) }
