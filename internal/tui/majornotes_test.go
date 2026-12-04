package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// checkWith gives demo-stack the check settings c.
func checkWith(b *fakeBackend, c *control.StackCheckSettings) {
	b.stackSettings = map[string]control.StackSettings{"demo-stack": {Check: c}}
}

// majorItem is the item of the major notes of majorBackend.
func majorItem(b *fakeBackend) *control.ChangelogInfo {
	res := b.changelogs["demo-stack"]
	return &res.Items[len(res.Items)-1]
}

func TestTheDetailShowsTheMajorNotesAsExcerptOnly(t *testing.T) {
	b := majorBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 120)
	send(m, "enter")
	screen := flat(m.render())
	for _, want := range []string{"Major", "source example/app", "2.0.0 Big release", "https://example.invalid/app/releases/2.0.0",
		"From the release notes, written by the project", "excerpt only, read the full notes", "Breaking: the old API is gone."} {
		if !strings.Contains(screen, want) {
			t.Errorf("the detail lacks %q:\n%s", want, m.render())
		}
	}
	if strings.Contains(screen, "Drops the old API") {
		t.Errorf("the detail shows the whole major note:\n%s", m.render())
	}
	if !strings.Contains(screen, "Spring release") {
		t.Errorf("the changelog lost the notes up to the ceiling:\n%s", m.render())
	}
}

func TestTheDetailWithoutAMajorAsksNoMajorNotes(t *testing.T) {
	b := demoBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 120)
	send(m, "enter")
	for _, a := range b.changelogArgs {
		if a.Major {
			t.Fatalf("major notes asked for: %+v", a)
		}
	}
	if strings.Contains(flat(m.render()), "From the release notes") {
		t.Errorf("a Major section without a major:\n%s", m.render())
	}
}

func TestTheMajorPreviewSaysWhatTheCheckProves(t *testing.T) {
	cases := []struct {
		name  string
		check *control.StackCheckSettings
		want  string
	}{
		{"none", nil, "The check of this stack only proves that the containers run; a success does not prove a working migration."},
		{"http", &control.StackCheckSettings{HTTP: &control.StackHTTPSettings{URL: "https://shop.example.invalid/health"}},
			"The HTTP check of this stack only proves that https://shop.example.invalid/health answers."},
		{"contains", &control.StackCheckSettings{HTTP: &control.StackHTTPSettings{Service: "web", Port: 8080, Path: "/status", Contains: "ready"}},
			`The HTTP check of this stack only proves that web:8080/status contains "ready".`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := majorBackend()
			checkWith(b, c.check)
			m := newTestModel(t, i18n.English, b, wideWidth, 80)
			send(m, "enter", "*")
			if screen := flat(m.render()); !strings.Contains(screen, c.want) || !strings.Contains(screen, "y yes") {
				t.Errorf("the question lacks %q or its yes answer:\n%s", c.want, m.render())
			}
		})
	}
}

func TestTheMajorPreviewSaysWhatTheCheckProvesInGerman(t *testing.T) {
	b := majorBackend()
	checkWith(b, &control.StackCheckSettings{HTTP: &control.StackHTTPSettings{URL: "https://shop.example.invalid/health", Contains: "ready"}})
	m := newTestModel(t, i18n.German, b, wideWidth, 80)
	send(m, "enter", "*")
	want := `belegt nur, dass https://shop.example.invalid/health den Text "ready" enthält.`
	if screen := flat(m.render()); !strings.Contains(screen, want) {
		t.Errorf("the German question lacks %q:\n%s", want, m.render())
	}
}

func TestTheMajorJumpAllowsYesWithUnreadNotesAndShowsTheLink(t *testing.T) {
	// Not readable, with a link: the link stands and so does yes.
	b := majorBackend()
	it := majorItem(b)
	it.Releases, it.Reason, it.Link = nil, "release notes not found", "https://example.invalid/app/releases"
	m := newTestModel(t, i18n.English, b, wideWidth, 80)
	send(m, "enter", "*")
	screen := flat(m.render())
	for _, want := range []string{"Release notes not read.", "release notes not found", "more at https://example.invalid/app/releases", "y yes"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the unread notes lack %q:\n%s", want, m.render())
		}
	}

	// A failed read: the failure and the mark stand, and so does yes.
	b = majorBackend()
	b.errs["changelog:demo-stack"] = errServiceBusy()
	m = newTestModel(t, i18n.English, b, wideWidth, 80)
	send(m, "enter", "*")
	screen = flat(m.render())
	for _, want := range []string{"the service is busy", "Release notes not read.", "y yes"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the failed read lacks %q:\n%s", want, m.render())
		}
	}
}

func TestTheUpdatePreviewShowsNoMajorNotes(t *testing.T) {
	m := newTestModel(t, i18n.English, majorBackend(), wideWidth, 80)
	send(m, "U")
	screen := flat(m.render())
	if strings.Contains(screen, "Breaking:") || !strings.Contains(screen, "Spring release") {
		t.Errorf("the update preview shows more than the notes up to the ceiling:\n%s", m.render())
	}
}
