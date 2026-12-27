package recipe

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Status is what qhost finds of a tool on the host, read live.
type Status string

const (
	// Missing: none of the packages is installed.
	Missing Status = "missing"
	// Foreign: all packages are there, but qhost did not set it up and does not lead it.
	Foreign Status = "foreign"
	// Partial: some of the packages are there, for example a library that other tools share. qhost can
	// install the rest, and installing leaves the ones that are there as they are.
	Partial Status = "partial"
	// Installed: qhost installed it and leads it.
	Installed Status = "installed"
	// TakenOver: it was there and the admin handed it to qhost.
	TakenOver Status = "taken-over"
)

// Reader is what detection reads from the host. It changes nothing.
type Reader interface {
	// Installed returns the installed version of each named package that is installed.
	Installed(ctx context.Context, names []string) (map[string]string, error)
}

// Detection is the live finding for one recipe.
type Detection struct {
	Status Status
	// Versions are the installed versions of the packages that are there.
	Versions map[string]string
	// TooOld maps each installed package that is older than the minimum version of the recipe to that minimum.
	TooOld map[string]string
	// Notices are the notices of the clashes whose packages are installed.
	Notices []Text
	// Stale says the state file leads the recipe but the packages are gone from the host.
	Stale bool
	Entry *Entry
}

// Detect reads the host and the state: all packages there and an entry means qhost leads the tool, all there
// without an entry is a foreign tool, only some of them is partial, none is missing.
func Detect(ctx context.Context, rd Reader, r Recipe, st State) (Detection, error) {
	names := r.Packages()
	if len(names) == 0 {
		return detectWithoutPackages(ctx, rd, r, st)
	}
	sets := append([][]string{names}, r.Others...)
	for _, c := range r.Clashes {
		sets = append(sets, c.Packages)
	}
	versions, err := rd.Installed(ctx, slices.Concat(sets...))
	if err != nil {
		return Detection{}, err
	}
	d := Detection{Status: Missing}
	d.Notices = r.takeClashes(versions)
	d.Versions = versions
	if e, ok := st.Recipes[r.Name]; ok {
		d.Entry = &e
	}
	have := 0
	for _, n := range names {
		if _, ok := versions[n]; ok {
			have++
		}
	}
	for pkg, min := range r.MinVersions {
		if v, ok := versions[pkg]; ok && versionLess(v, min) {
			if d.TooOld == nil {
				d.TooOld = map[string]string{}
			}
			d.TooOld[pkg] = min
		}
	}
	switch {
	case len(versions) == 0:
		d.Stale = d.Entry != nil
	case have < len(names) && !r.hasOther(versions):
		d.Status = Partial
	case d.Entry != nil:
		d.Status = Status(d.Entry.Origin)
	default:
		d.Status = Foreign
	}
	return d, nil
}

// ClashNotices returns the notices of the clashes that have an installed package, read live.
func (r Recipe) ClashNotices(ctx context.Context, rd Reader) ([]Text, error) {
	var names []string
	for _, c := range r.Clashes {
		names = append(names, c.Packages...)
	}
	if len(names) == 0 {
		return nil, nil
	}
	versions, err := rd.Installed(ctx, names)
	if err != nil {
		return nil, err
	}
	return r.takeClashes(versions), nil
}

// takeClashes removes the packages of the clashes from versions, which are neither versions of the tool nor part of
// its status, and returns the notices of the clashes that are installed.
func (r Recipe) takeClashes(versions map[string]string) []Text {
	var notices []Text
	for _, c := range r.Clashes {
		if slices.ContainsFunc(c.Packages, func(n string) bool { _, ok := versions[n]; return ok }) {
			notices = append(notices, c.Notice)
		}
		for _, n := range c.Packages {
			if !slices.Contains(r.Packages(), n) {
				delete(versions, n)
			}
		}
	}
	return notices
}

func detectWithoutPackages(ctx context.Context, rd Reader, r Recipe, st State) (Detection, error) {
	if _, release := r.Release(); release {
		return DetectFor(ctx, rd, r, st, "")
	}
	return detectContainer(r, st), nil
}

// detectContainer is the finding for a container recipe: it has no package, so only the state file tells that
// qhost leads it. A stack folder that qhost did not write is refused when installing, not detected here.
func detectContainer(r Recipe, st State) Detection {
	d := Detection{Status: Missing}
	if e, ok := st.Recipes[r.Name]; ok {
		d.Entry, d.Status = &e, Status(e.Origin)
	}
	return d
}

// hasOther says all packages of one of the other builds are installed.
func (r Recipe) hasOther(versions map[string]string) bool {
	for _, set := range r.Others {
		if !slices.ContainsFunc(set, func(n string) bool { _, ok := versions[n]; return !ok }) {
			return true
		}
	}
	return false
}

// versionPattern is the form of a minimum version: digits and dots.
var versionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}$`)

// upstream matches the upstream part of a package version after an optional epoch, such as 0.16.4 in
// "1:0.16.4-2ubuntu0.24.04.3". The text comes from the package database, so only this prefix is trusted.
var upstream = regexp.MustCompile(`^(?:[0-9]+:)?([0-9]+(?:\.[0-9]+){0,3})`)

// versionLess reports whether the installed version is below min. A version that does not start with digits
// counts as below, because it cannot be shown to be enough.
func versionLess(installed, min string) bool {
	m := upstream.FindStringSubmatch(installed)
	if m == nil {
		return true
	}
	a, b := strings.Split(m[1], "."), strings.Split(min, ".")
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := part(a, i), part(b, i)
		if x != y {
			return x < y
		}
	}
	return false
}

func part(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	n, err := strconv.Atoi(p[i])
	if err != nil {
		return 1 << 30 // a number too large for int is far above any minimum
	}
	return n
}
