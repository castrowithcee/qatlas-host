package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// useReleaseServer makes the program a release build of v0.1.0 against a release server that offers tags.
func useReleaseServer(t *testing.T, tags ...string) *fakeReleases {
	t.Helper()
	signer := releasetest.NewSigner(t)
	releases := newFakeReleases(t, signer, false, tags...)
	useFakeHost(t, releases, signer, "v0.1.0", true)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("QHOST_NO_UPDATE_CHECK", "")
	return releases
}

func TestSoftwareInstallNamesANewerReleaseOnStandardError(t *testing.T) {
	for name, c := range map[string]struct {
		tags  []string
		setup func(*testing.T, *fakeReleases)
		hint  bool
	}{
		"newer": {tags: []string{"v0.1.0", "v0.2.0"}, hint: true},
		"same":  {tags: []string{"v0.1.0"}},
		"error": {tags: []string{"v0.2.0"}, setup: func(_ *testing.T, f *fakeReleases) {
			f.server.Config.Handler = http.NotFoundHandler()
		}},
		"environment": {tags: []string{"v0.2.0"}, setup: func(t *testing.T, _ *fakeReleases) { t.Setenv("QHOST_NO_UPDATE_CHECK", "1") }},
		"preference": {tags: []string{"v0.2.0"}, setup: func(t *testing.T, _ *fakeReleases) {
			path, err := prefsPath()
			if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil || os.WriteFile(path, []byte("release_check: false\n"), 0o600) != nil {
				t.Fatal("cannot write the preferences", err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			useRecipeActions(t)
			releases := useReleaseServer(t, c.tags...)
			oldUID := changeEnv.sudoUID
			changeEnv.sudoUID = func() int { return 0 }
			t.Cleanup(func() { changeEnv.sudoUID = oldUID })
			if c.setup != nil {
				c.setup(t, releases)
			}
			code, out, errOut := run(t, "software", "install", "test-tool", "--output", "json")
			if code != 2 || strings.Contains(errOut, "hint: qhost v0.2.0 is available") != c.hint || strings.Contains(out, "hint:") {
				t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func TestProfileApplyNamesANewerReleaseOnlyWhereItInstallsRecipes(t *testing.T) {
	for action, hint := range map[string]bool{hostchange.ActionRecipeInstall: true, hostchange.ActionProfileUnassign: false} {
		_, steps := useDrift(t, 0)
		(*steps)[0] = profile.Step{Action: action, Args: []string{"role"}}
		useReleaseServer(t, "v0.2.0")
		if _, _, errOut := run(t, "profile", "apply"); strings.Contains(errOut, "hint: qhost v0.2.0 is available") != hint {
			t.Errorf("%s: stderr %q", action, errOut)
		}
	}
}
