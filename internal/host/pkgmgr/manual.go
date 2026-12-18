package pkgmgr

import (
	"context"
	"slices"
	"strings"
)

// manualLists are the commands that print the packages a person chose, without those that came as a dependency, by
// backend. They refresh nothing.
var manualLists = map[string][]string{
	"apt": {"apt-mark", "showmanual"},
	"dnf": append(append([]string{"dnf"}, dnfRead...), "repoquery", "--userinstalled", "--queryformat", `%{name}\n`),
}

// Manual lists the installed packages that a person chose, sorted by name. A line that is no package name is dropped.
func Manual(ctx context.Context, env Env) ([]string, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	argv := manualLists[be.Name()]
	raw, err := env.Run(ctx, argv[0], argv[1:]...)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, l := range lines(string(raw)) {
		// apt names a package of another architecture name:arch.
		if name, _, _ := strings.Cut(l, ":"); be.PackageName().MatchString(name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
