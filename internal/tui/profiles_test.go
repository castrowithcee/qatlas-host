package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

var toProfiles = keys("tab:host/profiles", "down")

const (
	profileBaseText = "format: 1\nupdates:\n  automatic: true\nrecipes:\n  - demo-tool\n"
	profileRoleText = "format: 1\nrecipes:\n  - other-tool\n"
)

// profileModel is the Profiles page over an invented profile folder that holds the given files by layer.
func profileModel(t *testing.T, lang i18n.Lang, files map[profile.Layer]string) (*Model, *fakeRoot, string) {
	t.Helper()
	return profileModelWith(t, lang, files, nil)
}

// profileModelWith is profileModel with a host service that answers for the profile source.
func profileModelWith(t *testing.T, lang i18n.Lang, files map[profile.Layer]string, host HostProfileSource) (*Model, *fakeRoot, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "etc", "qhost", "profile")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for l, text := range files {
		if err := os.WriteFile(filepath.Join(dir, l.File()), []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	old := profilesDir
	t.Cleanup(func() { profilesDir = old })
	profilesDir = func() string { return dir }
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterProfileActions(reg, hostchange.ProfileHost{Root: root}); err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t, lang, settingsBackend(), 160, 40)
	m.hostReg = reg
	m.set.profilePage.host = host
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport(hostchange.ActionProfileAssign)}
	m.root = f.hook()
	send(m, toProfiles...)
	return m, f, root
}

func TestProfilesPageShowsTheLayersAndTheOriginOfEachBlock(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Base: profile assigned", "Role: profile assigned", "Deviation: no profile",
			"updates, from the layer Base", "recipes, from the layer Role", "other-tool"}},
		{i18n.German, []string{"Grundlage: Profil zugewiesen", "Abweichung: kein Profil", "updates, aus der Ebene Grundlage",
			"recipes, aus der Ebene Rolle"}},
	} {
		m, _, _ := profileModel(t, tt.lang, map[profile.Layer]string{profile.LayerBase: profileBaseText, profile.LayerRole: profileRoleText})
		contains(t, m, tt.want...)
		if strings.Contains(m.render(), "demo-tool") {
			t.Errorf("the replaced list of the base is shown:\n%s", m.render())
		}
	}
}

func TestProfilesPageWithoutAssignmentOffersOnlyToAssign(t *testing.T) {
	m, _, _ := profileModel(t, i18n.English, nil)
	contains(t, m, "no profile", "No profile is assigned", "assign")
	if strings.Contains(m.render(), "d remove") {
		t.Fatalf("remove is offered without a profile:\n%s", m.render())
	}
	send(m, "d")
	if m.set.form != nil {
		t.Fatal("a form opened to remove nothing")
	}
}

func TestProfilesPageShowsAProfileThatDoesNotFitAndStillAllowsRemoving(t *testing.T) {
	m, _, _ := profileModel(t, i18n.English, map[profile.Layer]string{profile.LayerRole: "format: 1\nunknown: 1\n"})
	contains(t, m, "cannot be merged", "role profile does not fit", "Role: profile assigned", "remove")
}

func TestProfilesAssignAsksWithTheCommandAndSendsTheFile(t *testing.T) {
	m, f, _ := profileModel(t, i18n.English, map[profile.Layer]string{profile.LayerBase: profileBaseText})
	file := filepath.Join(t.TempDir(), "role.yaml")
	if err := os.WriteFile(file, []byte(profileRoleText), 0o600); err != nil {
		t.Fatal(err)
	}
	send(m, "n")
	if m.set.form == nil || m.set.form.kind != formProfileAssign {
		t.Fatalf("no form:\n%s", m.render())
	}
	send(m, seq(keys("pick:next", "down"), typed(file), keys("ctrl+s"))...)
	if m.modal == nil || !strings.Contains(shown(m), "role.yaml to the layer Role?") {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionProfileAssign, "role"}; !slices.Equal(args[len(args)-2:], want) {
		t.Fatalf("arguments %q", args)
	}
	if len(f.stdins) != 1 || string(f.stdins[0]) != profileRoleText {
		t.Errorf("the file was not sent as the content: %q", f.stdins)
	}
}

func TestProfilesAssignRefusesAFileThatDoesNotFit(t *testing.T) {
	m, f, _ := profileModel(t, i18n.English, nil)
	file := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(file, []byte("format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	send(m, "n")
	send(m, seq(keys("down"), typed(file), keys("ctrl+s"))...)
	if m.modal != nil || m.set.form == nil || len(f.reqs) != 0 {
		t.Fatalf("a profile that does not fit was asked for:\n%s", m.render())
	}
	contains(t, m, "does not fit the profile format")
	if strings.Contains(m.render(), "demo-secret-value") {
		t.Errorf("the screen shows the password:\n%s", m.render())
	}
}

func TestProfilesRemoveAsksForTheLayerThatHasAProfile(t *testing.T) {
	m, f, _ := profileModel(t, i18n.German, map[profile.Layer]string{profile.LayerRole: profileRoleText})
	f.report = appliedReport(hostchange.ActionProfileUnassign)
	send(m, "d")
	if m.set.form == nil || m.set.form.kind != formProfileRemove {
		t.Fatalf("no form:\n%s", m.render())
	}
	send(m, "ctrl+s")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Das Profil der Ebene Rolle entfernen?") {
		t.Fatalf("no question:\n%s", flat(m.render()))
	}
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionProfileUnassign, "role"}; !slices.Equal(args[len(args)-2:], want) {
		t.Fatalf("arguments %q", args)
	}
}

// A tui.yaml that binds a key to an action of the page still loads: the interface has no keys to rebind, so it
// warns, uses the defaults and keeps the other preferences.
func TestPrefsWithAStoredProfileBindingStillLoad(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	if err := os.WriteFile(path, []byte("start: host\nkeys:\n  "+string(actProfileCompare)+": f9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, warnings := uiprefs.Load(path, schema)
	if got.Start != string(areaHost) || len(warnings) != 1 || !strings.Contains(warnings[0], "no keys to rebind") {
		t.Fatalf("start %q, warnings %v", got.Start, warnings)
	}
}
