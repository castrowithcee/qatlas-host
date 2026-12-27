package recipes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// before stands for a revision that hosts have from a release that did not record one.
const before = "before revisions were recorded"

// revisions are the hashes of the steps and files of each recipe, one for every revision from 0. The last one is what the
// recipe is now. A host of a release that recorded no revision counts as revision 0. What else differs there needs no
// correction: the heads of the files, and in the first of them that fail2ban and CrowdSec do not lengthen repeated blocks,
// which the help leaves to configure.
var revisions = map[string][]string{
	"aide":      {"8bac2278977827c2"},
	"argus":     {"a1862ee3270f4c83"},
	"borg":      {"3cb9f8dfe2755ec6"},
	"caddy":     {"67044a6b2cee8ffb"},
	"crowdsec":  {"34b0d9bf916134a7"},
	"docker":    {"163dc6a2003078dc"},
	"fail2ban":  {before, "ed2d5a90ff36ffaf"},
	"fzf":       {"d2a225d43b3a5fac"},
	"git":       {"5a6cd6c7b166653d"},
	"make":      {"caea5a9262fd925f"},
	"mc":        {"c4a9589c645847aa"},
	"micro":     {"c9c797a3295e2af8"},
	"netbird":   {before, "32a1a49b323a0548"},
	"restic":    {"41fe451dc14d05cb"},
	"tailscale": {before, "b211e536ceecee53"},
	"tmux":      {"d93e50dd3f2578b5"},
	"traefik":   {"a444f629d01d9981"},
	"wireguard": {"7183e944edcf40c6"},
}

// harmless names the revisions, as "<recipe> <revision>", that a host with the tool can do without, with the reason.
var harmless = map[string]string{}

var imageLine = regexp.MustCompile(`(?m)^( *image:).*$`)

// fingerprint is the hash of what a recipe does: its steps, their templates as they are written and the files they give
// on each family of hosts. The versions of images are left out, because Pending compares them on the host.
func fingerprint(t *testing.T, rec recipe.Recipe) string {
	t.Helper()
	h := sha256.New()
	template := func(name string) {
		b, err := fs.ReadFile(rec.Templates, name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s\n%s\n", name, imageLine.ReplaceAll(b, []byte("$1")))
	}
	for _, s := range rec.Steps {
		switch st := s.(type) {
		case recipe.Stack:
			fmt.Fprintf(h, "stack %+v %q\n", st.Files, st.Keep)
			for _, f := range st.Files {
				template(f.Template)
			}
			continue
		case recipe.File:
			template(st.Template)
		case recipe.OwnFile:
			template(st.Template)
		case recipe.Merge:
			template(st.Template)
		}
		// A field that came later and that a recipe does not use changes nothing it does.
		fmt.Fprintf(h, "%T %s\n", s, strings.Replace(fmt.Sprintf("%+v", s), " NoRecommends:false", "", 1))
	}
	for _, host := range []struct{ backend, major string }{{"apt", ""}, {"dnf", "9"}, {"dnf", "10"}} {
		values, err := rec.Check(nil)
		if err != nil {
			t.Fatal(err)
		}
		values[recipe.HostDistro], values[recipe.HostCodename], values[recipe.HostRHELMajor] = "debian", "bookworm", host.major
		files, err := rec.Files(host.backend, values)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			fmt.Fprintf(h, "%s %s\n%s\n", host, f.Path, imageLine.ReplaceAll(f.Content, []byte("$1")))
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

func TestAChangedRecipeRaisesItsRevision(t *testing.T) {
	reg := Default()
	for _, name := range reg.Names() {
		rec, _ := reg.Get(name)
		known := revisions[name]
		if len(known) == 0 {
			t.Errorf("%s is new: add it to revisions with %q", name, fingerprint(t, rec))
			continue
		}
		if now := fingerprint(t, rec); known[len(known)-1] != now {
			t.Errorf("the steps or files of %s changed. Raise its Revision to %d, append %q to revisions and add a Correction for the hosts that "+
				"have the tool already, or say in harmless why they can do without", name, rec.Revision+1, now)
		}
		if rec.Revision != len(known)-1 {
			t.Errorf("%s has the revision %d, revisions lists up to %d", name, rec.Revision, len(known)-1)
		}
		for r := 1; r <= rec.Revision; r++ {
			corrected := slices.ContainsFunc(rec.Corrections, func(c recipe.Correction) bool { return c.Revision == r })
			if _, without := harmless[fmt.Sprint(name, " ", r)]; corrected == without {
				t.Errorf("revision %d of %s needs either a Correction or a reason in harmless", r, name)
			}
		}
	}
	if len(revisions) != len(reg.Names()) {
		t.Error("revisions names a recipe that is gone")
	}
}
