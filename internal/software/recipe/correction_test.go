package recipe

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// hostWith is an invented host with an os-release and more files.
func hostWith(osRelease string, files map[string]string) pkgmgr.Env {
	fsys := fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}}
	for p, c := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(c)}
	}
	return pkgmgr.Env{FS: fsys}
}

const (
	onDebian = "ID=debian\n"
	onRocky9 = "ID=rocky\nID_LIKE=\"rhel fedora\"\nVERSION_ID=\"9.5\"\n"
)

func correctedTool(c Correction) Recipe {
	c.Revision, c.What = 2, Text{EN: "It changes.", DE: "Es ändert sich."}
	return Recipe{Name: "demo-tool", Revision: 2, Corrections: []Correction{c},
		Steps: []Step{Package{Names: []string{"demo-tool"}}, File{Path: "/etc/demo.conf", Template: "t"}, Service{Unit: "demo.service"}}}
}

func TestPendingFollowsTheRevisionTheHostAndTheOrigin(t *testing.T) {
	sign := &Sign{Path: "/etc/demo.repo", Text: "/old/"}
	for name, tc := range map[string]struct {
		correction Correction
		entry      Entry
		env        pkgmgr.Env
		status     Status
		want       string
	}{
		"no revision recorded":            {Correction{}, Entry{Origin: OriginInstalled}, hostWith(onDebian, nil), Installed, CorrectionAvailable},
		"older revision":                  {Correction{}, Entry{Origin: OriginInstalled, Revision: 1}, hostWith(onDebian, nil), Installed, CorrectionAvailable},
		"same revision":                   {Correction{}, Entry{Origin: OriginInstalled, Revision: 2}, hostWith(onDebian, nil), Installed, ""},
		"revision of a newer release":     {Correction{}, Entry{Origin: OriginInstalled, Revision: 3}, hostWith(onDebian, nil), Installed, ""},
		"other package manager":           {Correction{Backend: "dnf"}, Entry{Origin: OriginInstalled}, hostWith(onDebian, nil), Installed, ""},
		"release that needs it":           {Correction{RHELMajors: []string{"9"}}, Entry{Origin: OriginInstalled}, hostWith(onRocky9, nil), Installed, CorrectionAvailable},
		"other release":                   {Correction{RHELMajors: []string{"10"}}, Entry{Origin: OriginInstalled}, hostWith(onRocky9, nil), Installed, ""},
		"packages gone":                   {Correction{}, Entry{Origin: OriginInstalled}, hostWith(onDebian, nil), Missing, ""},
		"packages damaged":                {Correction{}, Entry{Origin: OriginInstalled}, hostWith(onDebian, nil), Partial, ""},
		"new package":                     {Correction{Setup: true}, Entry{Origin: OriginInstalled}, hostWith(onDebian, nil), Partial, CorrectionAvailable},
		"taken over":                      {Correction{}, Entry{Origin: OriginTakenOver, Journal: []string{"a"}}, hostWith(onDebian, nil), TakenOver, ""},
		"taken over and set up":           {Correction{}, Entry{Origin: OriginTakenOver, Journal: []string{"a", "b"}}, hostWith(onDebian, nil), TakenOver, CorrectionAvailable},
		"package of a tool taken over":    {Correction{Setup: true}, Entry{Origin: OriginTakenOver, Journal: []string{"a", "b"}}, hostWith(onDebian, nil), TakenOver, ""},
		"sign there":                      {Correction{Sign: sign}, Entry{Origin: OriginInstalled}, hostWith(onDebian, map[string]string{"etc/demo.repo": "url=/old/x\n"}), Installed, CorrectionAvailable},
		"sign gone, file changed by hand": {Correction{Sign: sign}, Entry{Origin: OriginInstalled}, hostWith(onDebian, map[string]string{"etc/demo.repo": "url=/new/x\nenabled=0\n"}), Installed, ""},
		"file of the sign missing":        {Correction{Sign: sign}, Entry{Origin: OriginInstalled}, hostWith(onDebian, nil), Installed, ""},
		"file of the sign not readable":   {Correction{Sign: sign}, Entry{Origin: OriginInstalled}, hostWith(onDebian, map[string]string{"etc/demo.repo/x": ""}), Installed, CorrectionNeedsRoot},
	} {
		p := correctedTool(tc.correction).Pending(Detection{Status: tc.status, Entry: &tc.entry}, NewState(), tc.env)
		if p.State() != tc.want {
			t.Errorf("%s: %+v, want %q", name, p, tc.want)
		}
		if (tc.want == "") != (len(p.Restarts) == 0) || (p.Unread != "") != (tc.want == CorrectionNeedsRoot) {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if p := correctedTool(Correction{}).Pending(Detection{Status: Foreign}, NewState(), hostWith(onDebian, nil)); p.State() != "" {
		t.Errorf("a tool qhost does not lead: %+v", p)
	}
}

func TestPendingComparesImagesWithWhatQhostWroteAndWhatIsThere(t *testing.T) {
	old := StackRoot
	StackRoot = t.TempDir()
	t.Cleanup(func() { StackRoot = old })
	compose := func(tag string) string { return "services:\n  app:\n    image: acme/app:" + tag + "\n" }
	path := StackDir("demo-box") + "/compose.yaml"
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	box := Recipe{Name: "demo-box", Steps: []Step{Stack{Files: []StackFile{{Name: "compose.yaml", Template: "c"}}}},
		Templates: fstest.MapFS{"c": {Data: []byte(compose("1.3.0@sha256:" + strings.Repeat("a", 64)))}}}
	entry := &Entry{Origin: OriginInstalled}
	for name, tc := range map[string]struct{ wrote, there, want string }{
		"newer release":                      {"1.2.0", compose("1.2.0"), CorrectionAvailable},
		"newer release, raised less":         {"1.2.0", compose("1.2.5"), CorrectionAvailable},
		"raised to the release already":      {"1.2.0", compose("1.3.0"), ""},
		"raised above the release":           {"1.2.0", compose("1.4.0"), ""},
		"lowered by hand":                    {"1.3.0", compose("1.1.0"), ""},
		"changed by hand":                    {"1.3.0", compose("1.3.0") + "    user: demo\n", ""},
		"another image by hand":              {"1.2.0", "services:\n  app:\n    image: acme/other:1.0.0\n", ""},
		"file gone":                          {"1.2.0", "", ""},
		"release without checksums, older":   {"", compose("1.2.0"), CorrectionAvailable},
		"release without checksums, same":    {"", compose("1.3.0"), ""},
		"release without checksums, by hand": {"", compose("1.3.0") + "    user: demo\n", ""},
	} {
		st := NewState()
		if tc.wrote != "" {
			st.Files = map[string]Written{path: Images{}.Mark(path, []byte(compose(tc.wrote)))}
		}
		if err := os.WriteFile(path, []byte(tc.there), 0o640); err != nil {
			t.Fatal(err)
		}
		if tc.there == "" {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		p := box.Pending(Detection{Status: Installed, Entry: entry}, st, hostWith(onDebian, nil))
		if p.State() != tc.want {
			t.Errorf("%s: %+v, want %q", name, p, tc.want)
		}
		if name == "newer release" && (p.Changes[0].EN != "The container app goes from acme/app:1.2.0 to acme/app:1.3.0." || p.Restarts[0] != "stack demo-box") {
			t.Errorf("%+v", p)
		}
	}
	// A folder in its place cannot be read, like a file that only root may read.
	if err := errors.Join(os.RemoveAll(path), os.Mkdir(path, 0o750)); err != nil {
		t.Fatal(err)
	}
	d := Detection{Status: Installed, Entry: entry}
	if p := box.Pending(d, NewState(), hostWith(onDebian, nil)); p.State() != CorrectionNeedsRoot || p.Unread != path {
		t.Errorf("not readable: %+v", p)
	}
	st := NewState()
	st.Files = map[string]Written{path: Images{}.Mark(path, []byte(compose("1.3.0")))}
	if p := box.Pending(d, st, hostWith(onDebian, nil)); p.State() != "" {
		t.Errorf("this release brings no newer image, so nothing has to be read: %+v", p)
	}
}

func TestACorrectionHasToFitItsRecipe(t *testing.T) {
	good := Correction{Revision: 1, What: Text{EN: "It changes.", DE: "Es ändert sich."}}
	for name, edit := range map[string]func(*Correction){
		"no revision":        func(c *Correction) { c.Revision = 0 },
		"unknown revision":   func(c *Correction) { c.Revision = 2 },
		"no German sentence": func(c *Correction) { c.What.DE = "" },
		"unknown backend":    func(c *Correction) { c.Backend = "zypper" },
		"relative sign":      func(c *Correction) { c.Sign = &Sign{Path: "etc/x", Text: "x"} },
	} {
		c := good
		edit(&c)
		if c.validate(Recipe{Revision: 1}) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := good.validate(Recipe{Revision: 1}); err != nil {
		t.Error(err)
	}
}

func TestStateOfEarlierReleasesHasNoRevision(t *testing.T) {
	for _, data := range []string{
		`{"format":1,"recipes":{"demo-tool":{"origin":"installed","settings":{"a":"b"},"journal":["x"]}}}`,
		`{"format":2,"recipes":{"demo-tool":{"origin":"installed"}}}`,
	} {
		st, err := ParseState([]byte(data))
		if err != nil || st.Recipes["demo-tool"].Revision != 0 {
			t.Errorf("%s: %+v %v", data, st, err)
		}
	}
	e := Entry{Origin: OriginInstalled, Revision: 3}
	b, err := NewState().With("demo-tool", &e).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if st, err := ParseState(b); err != nil || st.Recipes["demo-tool"].Revision != 3 {
		t.Errorf("%+v %v", st, err)
	}
	if _, err := ParseState([]byte(`{"format":2,"recipes":{"demo-tool":{"origin":"installed","revision":-1}}}`)); err == nil {
		t.Error("a negative revision was accepted")
	}
}
