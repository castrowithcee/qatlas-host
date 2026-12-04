package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// majorBackend is the demo host where demo-stack has an update inside its ceiling and a newer major version, and
// its notes up to that major version.
func majorBackend() *fakeBackend {
	b := demoBackend()
	b.updates.Stacks[0].Items[0].MajorAvailable = "2.0.0"
	for i := range b.stacks.Stacks {
		if b.stacks.Stacks[i].Name == "demo-stack" {
			b.stacks.Stacks[i].Ceiling, b.stacks.Stacks[i].Major = "minor", "stepwise"
		}
	}
	b.changelogs["demo-stack"] = control.ChangelogResult{Stack: "demo-stack", Checked: at(30, 3, 5), Items: []control.ChangelogInfo{
		{Variable: "APP_VERSION", Kind: control.ChangelogKindUpdate, Current: "1.4.2", Target: "1.5.0", Source: "example/app",
			Releases: []control.ChangelogRelease{{Version: "1.5.0", Name: "Spring release", Body: "Adds a dark theme."}}},
		{Variable: "APP_VERSION", Kind: control.ChangelogKindMajor, Current: "1.5.0", Target: "2.0.0", Source: "example/app",
			Releases: []control.ChangelogRelease{{Version: "2.0.0", Name: "Big release", URL: "https://example.invalid/app/releases/2.0.0",
				Body:    "Welcome.\n\nDrops the old API.\n\n- migrate first",
				Excerpt: "excerpt only, read the full notes\nBreaking: the old API is gone."}}}}}
	return b
}

func TestTheTableShowsTheUpdateAndTheMajorTogether(t *testing.T) {
	m := newTestModel(t, i18n.English, majorBackend(), wideWidth, 40)
	if screen := m.render(); !strings.Contains(screen, "1.5.0 · Major 2.0.0") {
		t.Fatalf("the table lacks the update and the major:\n%s", screen)
	}
	m = newTestModel(t, i18n.German, majorBackend(), wideWidth, 40)
	if screen := m.render(); !strings.Contains(screen, "1.5.0 · Major 2.0.0") {
		t.Fatalf("the German table lacks the update and the major:\n%s", screen)
	}
}

func TestTheMajorActionStandsInTheBarOnlyWithAMajor(t *testing.T) {
	m := newTestModel(t, i18n.English, majorBackend(), wideWidth, 40)
	send(m, "enter")
	if got := barIDs(m); len(got) == 0 || !slices.Contains(got, actMajor) {
		t.Fatalf("bar with a major: %v", got)
	}
	m = newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	send(m, "enter")
	if got := barIDs(m); slices.Contains(got, actMajor) {
		t.Fatalf("bar without a major: %v", got)
	}
}

func TestTheMajorJumpAsksWithNotesAndLeavesTheCeiling(t *testing.T) {
	b := majorBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 60)
	send(m, "enter", "*")
	screen := flat(m.render())
	for _, want := range []string{"Update demo-stack to major version 2.0.0?", "APP_VERSION -> 2.0.0", "every major version on the way",
		"Big release", "Breaking: the old API is gone.", "observation time", "ceiling",
		"The check of this stack only proves that the containers run"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the confirmation lacks %q:\n%s", want, m.render())
		}
	}
	if len(b.updateArgs) != 0 {
		t.Fatal("the update ran before the answer")
	}
	if want := (control.ChangelogArgs{Stack: "demo-stack", Major: true}); b.changelogArgs[len(b.changelogArgs)-1] != want {
		t.Errorf("notes read with %+v", b.changelogArgs)
	}
	send(m, "y")
	want := control.UpdateRunArgs{Stacks: []string{"demo-stack"}, Version: "2.0.0", Variable: "APP_VERSION"}
	if len(b.updateArgs) != 1 || !slices.Equal(b.updateArgs[0].Stacks, want.Stacks) || b.updateArgs[0].Version != want.Version || b.updateArgs[0].Variable != want.Variable {
		t.Fatalf("update args %+v, want %+v", b.updateArgs, want)
	}
	if b.called("settingsset") != 0 {
		t.Error("the jump wrote settings")
	}
	for _, r := range m.rows {
		if r.name == "demo-stack" && r.ceiling != "minor" {
			t.Errorf("ceiling changed to %q", r.ceiling)
		}
	}
}

func TestTheMajorJumpWithoutRootRunsTheVersionCommandThroughSudo(t *testing.T) {
	b := majorBackend()
	m, f := sudoStackModel(t, i18n.English, b, wideWidth, 60)
	send(m, "enter", "*")
	notes := "sudo qhost stack changelog --major --output json -- demo-stack"
	if screen := m.render(); !shows(screen, notes) {
		t.Fatalf("the question lacks %q:\n%s", notes, screen)
	}
	send(m, "y")
	if screen := flat(m.render()); !strings.Contains(screen, "Update demo-stack to major version 2.0.0?") || !strings.Contains(screen, "Big release") {
		t.Fatalf("no preview with the notes:\n%s", m.render())
	}
	send(m, "y")
	update := "sudo qhost stack update --version 2.0.0 --var APP_VERSION --output json -- demo-stack"
	if screen := m.render(); !shows(screen, update) {
		t.Fatalf("the question lacks %q:\n%s", update, screen)
	}
	send(m, "y")
	got := commandsOf(f)
	wantNotes := []string{"stack", "changelog", "--major", "--output", "json", "--", "demo-stack"}
	wantUpdate := []string{"stack", "update", "--version", "2.0.0", "--var", "APP_VERSION", "--output", "json", "--", "demo-stack"}
	if len(got) < 2 || !slices.Equal(got[0], wantNotes) || !slices.Equal(got[len(got)-1], wantUpdate) {
		t.Fatalf("commands %v", got)
	}
	if len(b.updateArgs) != 0 {
		t.Errorf("the service was called directly: %v", b.updateArgs)
	}
}

func goldenMajor(t *testing.T, prefix string, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, majorBackend(), dim[0], dim[1])
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenStacksUpdateAndMajor(t *testing.T) { goldenMajor(t, "stacks.updatemajor") }

func TestGoldenDetailMajorAction(t *testing.T) { goldenMajor(t, "detail.major.bar", "enter") }

func TestGoldenMajorConfirm(t *testing.T) { goldenMajor(t, "detail.major.confirm", "enter", "*") }
