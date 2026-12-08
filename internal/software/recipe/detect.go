package recipe

import (
	"context"
	"slices"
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
	// Stale says the state file leads the recipe but the packages are gone from the host.
	Stale bool
	Entry *Entry
}

// Detect reads the host and the state: all packages there and an entry means qhost leads the tool, all there
// without an entry is a foreign tool, only some of them is partial, none is missing.
func Detect(ctx context.Context, rd Reader, r Recipe, st State) (Detection, error) {
	names := r.Packages()
	versions, err := rd.Installed(ctx, slices.Concat(append([][]string{names}, r.Others...)...))
	if err != nil {
		return Detection{}, err
	}
	d := Detection{Versions: versions, Status: Missing}
	if e, ok := st.Recipes[r.Name]; ok {
		d.Entry = &e
	}
	have := 0
	for _, n := range names {
		if _, ok := versions[n]; ok {
			have++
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

// hasOther says all packages of one of the other builds are installed.
func (r Recipe) hasOther(versions map[string]string) bool {
	for _, set := range r.Others {
		if !slices.ContainsFunc(set, func(n string) bool { _, ok := versions[n]; return !ok }) {
			return true
		}
	}
	return false
}
