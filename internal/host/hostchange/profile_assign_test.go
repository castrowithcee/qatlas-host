package hostchange

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const (
	demoProfile  = "format: 1\nupdates:\n  automatic: true\n"
	demoProfile2 = "format: 1\nrecipes:\n  - demo-tool\n"
)

func newProfileFixture(t *testing.T) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newFirewallFixture(t, "ufw")
	if err := os.MkdirAll(w.path("etc/qhost"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := RegisterProfileActions(r.Registry, ProfileHost{Root: w.root}); err != nil {
		t.Fatal(err)
	}
	return w, r
}

func (w *fwWorld) profilePath(layer profile.Layer) string {
	return w.path(profile.Dir + "/" + layer.File())
}

func TestProfileAssignCreatesTheFolderAndTheFileAndUndoRemovesBoth(t *testing.T) {
	w, r := newProfileFixture(t)
	res, err := r.Apply(t.Context(), ActionProfileAssign, []string{"base"}, []byte(demoProfile))
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if data, _ := os.ReadFile(w.profilePath(profile.LayerBase)); string(data) != demoProfile {
		t.Errorf("file holds %q", data)
	}
	// The folder takes owner and group from /etc/qhost and a file mode without rights for others.
	st, err := os.Stat(w.path(profile.Dir))
	if err != nil || st.Mode().Perm() != 0o750 {
		t.Errorf("folder: %v %v", st, err)
	}
	if st, _ := os.Stat(w.profilePath(profile.LayerBase)); st.Mode().Perm()&0o007 != 0 {
		t.Errorf("file mode %v is open to others", st.Mode())
	}
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if _, err := os.Stat(w.path(profile.Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder the change made is still there: %v", err)
	}
}

func TestProfileAssignReplacesTheProfileOfTheLayerAndKeepsOtherLayers(t *testing.T) {
	w, r := newProfileFixture(t)
	for _, in := range []struct{ layer, text string }{{"role", demoProfile}, {"base", demoProfile}} {
		if _, err := r.Apply(t.Context(), ActionProfileAssign, []string{in.layer}, []byte(in.text)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := r.Apply(t.Context(), ActionProfileAssign, []string{"base"}, []byte(demoProfile2))
	if err != nil {
		t.Fatal(err)
	}
	eff, err := profile.Load(w.path(profile.Dir))
	if err != nil || len(eff.Blocks) != 2 || eff.Blocks[0].Layer != profile.LayerRole || eff.Blocks[1].Layer != profile.LayerBase {
		t.Fatalf("%+v %v", eff, err)
	}
	entries, _ := os.ReadDir(w.path(profile.Dir))
	if len(entries) != 2 {
		t.Errorf("a layer has more than one profile: %v", entries)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(w.profilePath(profile.LayerBase)); string(data) != demoProfile {
		t.Errorf("undo left %q", data)
	}
}

func TestProfileAssignRefusesAnInvalidProfileAndWritesNothing(t *testing.T) {
	w, r := newProfileFixture(t)
	for name, c := range map[string]struct {
		args []string
		text string
	}{
		"unknown block": {[]string{"base"}, "format: 1\ndemo: 1\n"},
		"no format":     {[]string{"base"}, "updates:\n  automatic: true\n"},
		"password":      {[]string{"base"}, "format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n"},
		"empty":         {[]string{"base"}, ""},
		"unknown layer": {[]string{"top"}, demoProfile},
		"no layer":      {nil, demoProfile},
		"two layers":    {[]string{"base", "role"}, demoProfile},
		"path as layer": {[]string{"../base"}, demoProfile},
	} {
		var ae *ArgumentError
		_, err := r.Apply(t.Context(), ActionProfileAssign, c.args, []byte(c.text))
		if !errors.As(err, &ae) {
			t.Errorf("%s: got %v, want an argument error", name, err)
		} else if strings.Contains(err.Error(), "demo-secret-value") {
			t.Errorf("%s: the error quotes a value", name)
		}
	}
	if _, err := os.Stat(w.path(profile.Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused profile left the folder: %v", err)
	}
}

func TestProfileAssignRefusesAMissingConfigurationFolderAndAFileInPlaceOfTheFolder(t *testing.T) {
	w, r := newProfileFixture(t)
	var ref *RefusedError
	if err := os.WriteFile(w.path(profile.Dir), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionProfileAssign, []string{"base"}, []byte(demoProfile)); !errors.As(err, &ref) {
		t.Errorf("file in place of the folder: %v", err)
	}
	if err := os.Remove(w.path(profile.Dir)); err != nil || os.Remove(w.path("etc/qhost")) != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionProfileAssign, []string{"base"}, []byte(demoProfile)); !errors.As(err, &ref) {
		t.Errorf("missing /etc/qhost: %v", err)
	}
}

func TestProfileUnassignRemovesTheFileAndUndoPutsItBack(t *testing.T) {
	w, r := newProfileFixture(t)
	if _, err := r.Apply(t.Context(), ActionProfileUnassign, []string{"role"}, nil); err == nil {
		t.Fatal("removing a profile that is not assigned was accepted")
	}
	for _, layer := range []string{"base", "role"} {
		if _, err := r.Apply(t.Context(), ActionProfileAssign, []string{layer}, []byte(demoProfile)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := r.Apply(t.Context(), ActionProfileUnassign, []string{"role"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, err := os.Stat(w.profilePath(profile.LayerRole)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the role file is still there: %v", err)
	}
	if _, err := os.Stat(w.profilePath(profile.LayerBase)); err != nil {
		t.Errorf("the base file went too: %v", err)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(w.profilePath(profile.LayerRole)); string(data) != demoProfile {
		t.Errorf("undo left %q", data)
	}
}

func TestProfileUnassignRefusesAnUnknownLayer(t *testing.T) {
	_, r := newProfileFixture(t)
	var ae *ArgumentError
	for _, args := range [][]string{{"top"}, {}, {"base", "role"}, {"../base"}} {
		if _, err := r.Apply(t.Context(), ActionProfileUnassign, args, nil); !errors.As(err, &ae) {
			t.Errorf("%v: got %v, want an argument error", args, err)
		}
	}
}

func TestProfileAssignPreviewNeedsNoRealProfile(t *testing.T) {
	_, r := newProfileFixture(t)
	plan, err := r.Registry.Preview(ActionProfileAssign, []string{"deviation"})
	if err != nil || len(plan.Commands) != 3 || !strings.Contains(plan.Sentence, "deviation") {
		t.Fatalf("%v %+v", err, plan)
	}
}
