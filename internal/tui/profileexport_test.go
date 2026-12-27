package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/userfile"
)

const exportedProfile = "# A host as a profile, written by qhost profile export.\n# Recipe settings are not part of it.\nformat: 1\nupdates:\n  automatic: true\n"

// profileExportModel is the Profiles page whose export through sudo answers with the answer of each run; home is that of the
// person who saves.
func profileExportModel(t *testing.T, lang i18n.Lang, answer func(argv []string) string) (*Model, *fakeRoot, string) {
	t.Helper()
	m, f, _ := profileModel(t, lang, nil)
	home := t.TempDir()
	old := profileOperator
	t.Cleanup(func() { profileOperator = old })
	profileOperator = func() (userfile.Person, error) {
		return userfile.Person{UID: os.Getuid(), GID: os.Getgid(), Home: home}, nil
	}
	f.reports = answer
	return m, f, home
}

func answerProfile(text string) string {
	b, _ := json.Marshal(map[string]string{"profile": text})
	return string(b)
}

func TestProfilesExportShowsTheHostAndSavesItOnlyOverAFileWithConsent(t *testing.T) {
	m, f, home := profileExportModel(t, i18n.English, func([]string) string { return answerProfile(exportedProfile) })
	send(m, "X")
	contains(t, m, "Recipe settings are not part of it", "automatic: true")
	if args := strings.Join(f.lastArgs(t), " "); !strings.HasSuffix(args, "export --output json") {
		t.Fatalf("arguments %q", args)
	}
	send(m, "y")
	path := filepath.Join(home, "host-profile.yaml")
	if m.set.form == nil || m.set.form.kind != formProfileExportSave {
		t.Fatalf("no save form:\n%s", m.render())
	}
	contains(t, m, path)
	send(m, "ctrl+s")
	saved := func() string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if m.set.form != nil || saved() != exportedProfile {
		t.Fatalf("not saved:\n%s", m.render())
	}
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{"n", "y"} {
		send(m, "X", "y", "ctrl+s")
		contains(t, m, "Its content is lost.")
		send(m, answer)
		if got, want := saved(), map[string]string{"n": "keep", "y": exportedProfile}[answer]; got != want {
			t.Fatalf("after %s: %q", answer, got)
		}
		m.dropForm()
	}
}

func TestProfilesExportNeverSavesThroughALink(t *testing.T) {
	m, _, home := profileExportModel(t, i18n.German, func([]string) string { return answerProfile(exportedProfile) })
	other := filepath.Join(home, "other")
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(home, "host-profile.yaml")); err != nil {
		t.Fatal(err)
	}
	send(m, "X", "y", "ctrl+s")
	contains(t, m, "Verknüpfung")
	if data, _ := os.ReadFile(other); string(data) != "keep" {
		t.Fatalf("written through the link: %q", data)
	}
}

func TestProfilesExportAsksForTheAdministratorOnlyWhenNeeded(t *testing.T) {
	m, f, _ := profileExportModel(t, i18n.English, func(argv []string) string {
		if slices.Contains(argv, "--admin") {
			return answerProfile(exportedProfile)
		}
		return `{"admins":["demo-one","demo-two"]}`
	})
	send(m, "X")
	if m.set.form == nil || m.set.form.kind != formProfileExportAdmin {
		t.Fatalf("no choice:\n%s", m.render())
	}
	send(m, "pick:next", "ctrl+s")
	if args := strings.Join(f.lastArgs(t), " "); !strings.HasSuffix(args, "--admin demo-two") {
		t.Fatalf("arguments %q", args)
	}
	contains(t, m, "automatic: true")
}
