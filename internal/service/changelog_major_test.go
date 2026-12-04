package service_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
)

var latestMinorFiles = map[string]string{"demo-stack/.env": "DEMO_APP_VERSION=1.3.0\n"}

func TestChangelogMajorOnLatestMinorShowsMajorNotes(t *testing.T) {
	h, _ := changelogHarness(t, map[string]string{sourceLabel: demoSourceURL}, latestMinorFiles)
	s := refreshWithChangelog(t, h)
	if len(s.Items) != 1 || s.Items[0].Status != "current" || s.Items[0].MajorAvailable != "2.0.0" || len(s.Changelogs) != 1 {
		t.Fatalf("stack = %+v", s)
	}
	c := s.Changelogs[0]
	if c.Kind != control.ChangelogKindMajor || c.Current != "1.3.0" || c.Target != "2.0.0" || releaseVersions(c) != "2.0.0,1.4.0" {
		t.Fatalf("changelog = %+v", c)
	}
}

func TestChangelogUpdateAndMajorDoNotOverlap(t *testing.T) {
	h, _ := changelogHarness(t, map[string]string{sourceLabel: demoSourceURL}, nil)
	s := refreshWithChangelog(t, h)
	if len(s.Changelogs) != 2 {
		t.Fatalf("changelogs = %+v", s.Changelogs)
	}
	up, major := s.Changelogs[0], s.Changelogs[1]
	if up.Kind != control.ChangelogKindUpdate || releaseVersions(up) != "1.3.0,1.2.4" ||
		major.Kind != control.ChangelogKindMajor || major.Current != "1.3.0" || releaseVersions(major) != "2.0.0,1.4.0" {
		t.Fatalf("update = %+v, major = %+v", up, major)
	}
}

func TestChangelogMajorOnly(t *testing.T) {
	h, _ := changelogHarness(t, map[string]string{sourceLabel: demoSourceURL}, nil)
	refreshWithChangelog(t, h)
	one := showChangelog(t, h, control.ChangelogArgs{Stack: "demo-stack", Major: true})
	if len(one.Items) != 1 || one.Items[0].Kind != control.ChangelogKindMajor || releaseVersions(one.Items[0]) != "2.0.0,1.4.0" {
		t.Fatalf("show = %+v", one)
	}
	var res control.UpdatesResult
	if err := h.call(control.UpdatesListCommand, control.UpdatesArgs{Stack: "demo-stack", Changelog: true, Major: true}, &res); err != nil {
		t.Fatal(err)
	}
	if got := stackNamed(res, "demo-stack"); len(got.Changelogs) != 1 || got.Changelogs[0].Kind != control.ChangelogKindMajor {
		t.Fatalf("list = %+v", got)
	}
	wantCode(t, h.call(control.ChangelogShowCommand, control.ChangelogArgs{Stack: "demo-stack", Version: "2.0.0", Major: true}, nil), control.CodeInvalid)
}

// A tight budget goes to the notes within the ceiling: the major notes are the ones left out. The client cuts
// every text at 8 KiB, so it takes many variables to spend the 512 KiB of one answer.
func TestChangelogBudgetPrefersNotesWithinCeiling(t *testing.T) {
	const vars = 32
	compose, env := "services:\n", ""
	repos := map[string][]string{}
	for i := 1; i <= vars; i++ {
		compose += fmt.Sprintf("  s%d:\n    image: registry.example.test/demo/app%d:${DEMO_V%d}\n", i, i, i)
		env += fmt.Sprintf("DEMO_V%d=1.2.3\n", i)
		repos[fmt.Sprintf("demo/app%d", i)] = demoTags
	}
	srv := registrytest.New(t, registrytest.Config{Repos: repos, Labels: map[string]string{sourceLabel: demoSourceURL}})
	gh := newFakeGitHub(t)
	big := strings.Repeat("x", 9000)
	gh.bodies = map[string]string{"v1.3.0": big, "v1.2.4": big, "v2.0.0": big, "v1.4.0": big}
	h := boundWith(t, nil, map[string]string{"demo-stack/compose.yaml": compose, "demo-stack/.env": env}, withRegistry(srv.URL), withGitHub(gh))
	s := refreshWithChangelog(t, h)
	if len(s.Changelogs) != 2*vars {
		t.Fatalf("changelogs = %d, want %d", len(s.Changelogs), 2*vars)
	}
	updateOmitted := 0
	for i, c := range s.Changelogs {
		switch {
		case c.Kind == control.ChangelogKindUpdate && i < vars:
			updateOmitted += c.Omitted
		case c.Kind == control.ChangelogKindMajor && i >= vars && len(c.Releases) == 0:
		default:
			t.Fatalf("unexpected item %d %s %s: %d releases", i, c.Variable, c.Kind, len(c.Releases))
		}
	}
	if updateOmitted == 0 || len(s.Changelogs[0].Releases) != 2 {
		t.Fatalf("the notes within the ceiling should have used the budget: omitted %d, first %+v", updateOmitted, s.Changelogs[0])
	}
}
