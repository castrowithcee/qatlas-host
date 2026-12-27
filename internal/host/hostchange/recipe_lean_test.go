package hostchange

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// A recipe that wants no recommended packages gets none from apt, also when the undo of its removal installs it again.
func TestAPackageWithoutItsRecommendations(t *testing.T) {
	for osRelease, want := range map[string]bool{"ID=debian\n": true, "ID=rocky\nVERSION_ID=\"9.4\"\n": false} {
		a := recipeActions{env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}},
			Run: func(context.Context, string, ...string) ([]byte, error) { return nil, nil }}}
		install, err := a.pkgInstallPart(recipe.Package{Names: []string{"demo-tool"}, NoRecommends: true}, &recipeRun{})
		if err != nil {
			t.Fatal(err)
		}
		state := `{"names":["demo-tool"]}`
		if want {
			state = `{"names":["demo-tool"],"lean":true}`
		}
		again, err := a.inversePart(recipePartState{Kind: partPkgRemove, State: []byte(state)})
		if err != nil {
			t.Fatal(err)
		}
		for name, p := range map[string]Plan{"install": install.plan, "undo of a removal": again} {
			if got := strings.Contains(commandLines(p), "install --no-install-recommends "); got != want {
				t.Errorf("%s on %q: %q", name, osRelease, commandLines(p))
			}
		}
	}
}
