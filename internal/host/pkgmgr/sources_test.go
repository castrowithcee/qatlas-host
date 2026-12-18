package pkgmgr

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestForeignSourcesKeepOnlySchemeAndHost(t *testing.T) {
	apt := "ID=debian\n"
	for name, tc := range map[string]struct{ release, file, text, want string }{
		"distribution":       {apt, "etc/apt/sources.list", "deb http://deb.debian.org/debian bookworm main\ndeb http://security.debian.org/ x main\n", `[]`},
		"options and access": {apt, "etc/apt/sources.list.d/a.list", "# deb https://comment.example.org x\ndeb\t[ arch=amd64 signed-by=/k ] https://user:pass{at}a.example.org:8443/path?q=1 x main", `[{"file":"/etc/apt/sources.list.d/a.list","hosts":["https://a.example.org"]}]`},
		"lookalike host":     {apt, "etc/apt/sources.list", "deb http://notdebian.org/x x main", `[{"file":"/etc/apt/sources.list","hosts":["http://notdebian.org"]}]`},
		"no address":         {apt, "etc/apt/sources.list", "deb token@host/path x main\ndeb file:/srv/repo x main", `[{"file":"/etc/apt/sources.list","hosts":["file://","unknown"]}]`},
		"switched off":       {apt, "etc/apt/sources.list.d/b.sources", "URIs: https://b.example.org/x\nEnabled: no\n", `[]`},
		"dnf sections": {"ID=rocky\n", "etc/yum.repos.d/c.repo", "[one]\nmetalink = https://c.example.org/x?token=t\n[two]\nbaseurl=https://d.example.org/a,https://e.example.org/b\nenabled = 0\n[bad id]\nbaseurl=ftp://f.example.org/",
			`[{"file":"/etc/yum.repos.d/c.repo","id":"one","hosts":["https://c.example.org"]},{"file":"/etc/yum.repos.d/c.repo","hosts":["ftp://f.example.org"]}]`},
		"dnf distribution": {"ID=almalinux\nID_LIKE=\"rhel centos\"\n", "etc/yum.repos.d/almalinux-crb.repo", "[crb]\nbaseurl=https://x.example.org/", `[]`},
	} {
		got, err := ForeignSources(Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte(tc.release)}, tc.file: {Data: []byte(strings.ReplaceAll(tc.text, "{at}", "@"))}}})
		if b, _ := json.Marshal(got); err != nil || string(b) != tc.want {
			t.Errorf("%s: %s, %v, want %s", name, b, err, tc.want)
		}
	}
	if _, err := ForeignSources(Env{FS: fstest.MapFS{}}); err == nil {
		t.Error("a host without a package manager has sources")
	}
}

func TestManualListsTheChosenPackagesOfEachBackend(t *testing.T) {
	for release, want := range map[string]string{"ID=ubuntu\n": "apt-mark showmanual", "ID=rocky\n": `dnf --cacheonly -q repoquery --userinstalled --queryformat %{name}\n`} {
		var line string
		env := Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte(release)}}, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			line = strings.Join(append([]string{name}, args...), " ")
			return []byte("vim\n\nbash\nvim\na warning\nlibc6:i386\n"), nil
		}}
		if got, err := Manual(context.Background(), env); err != nil || line != want || !slices.Equal(got, []string{"bash", "libc6", "vim"}) {
			t.Errorf("%q: %q, %v from %q", release, got, err, line)
		}
	}
}
