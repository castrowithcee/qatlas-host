package stackcheck

import (
	"strings"
	"testing"
)

func TestUpdateNamesTheImagesThatAreOnlyDeployedInEveryMode(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  db:\n    image: registry.example.test/demo/db:11.8.3\n" +
		"  cache:\n    image: ${CACHE_IMAGE:-registry.example.test/demo/cache:7.2.1-alpine}\n"
	for name, settings := range map[string]string{"no settings": "-", "manual": "version: 1\n", "automatic": "version: 1\nupdate:\n  mode: automatic\n"} {
		r := report(t, with(demoFiles(), map[string]string{"compose.yaml": compose, settingsKey: settings}), fakeGit{})
		got := function(r, FuncUpdate).Reason
		if !strings.Contains(got, "not updated: service cache, image registry.example.test/demo/cache:7.2.1-alpine") || !strings.Contains(got, "(1 more image(s))") {
			t.Errorf("%s: reason = %q", name, got)
		}
	}
}

func TestUpdateResolvesAnImageWithADefaultAndSaysWhy(t *testing.T) {
	const compose = "services:\n  db:\n    image: ${DB_IMAGE:-registry.example.test/demo/db:11.8.3-noble}\n"
	r := report(t, with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "-"}), fakeGit{})
	f := function(r, FuncUpdate)
	for _, want := range []string{"image registry.example.test/demo/db:11.8.3-noble", "only from a default in the compose file", "deploy only"} {
		if !strings.Contains(f.Reason, want) {
			t.Errorf("reason %q lacks %q", f.Reason, want)
		}
	}
	if f.Works || strings.Contains(f.Reason, "no tag") || len(r.Findings) != 0 {
		t.Errorf("update = %+v, findings %+v", f, r.Findings)
	}
}

func TestUpdateJudgesAnyPrefixVariantAndBuildLikeThePlan(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  db:\n    image: registry.example.test/demo/db:11.8.3\n"
	for _, tag := range []string{"apache-2.44.0", "version-v26.05.1", "release-2.5.0", "2.44.0-alpine", "v26.09.1-ls287", "1.2.3"} {
		files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "DEMO_VERSION=" + tag + "\n", settingsKey: "-"})
		f := function(report(t, files, fakeGit{}), FuncUpdate)
		if !strings.Contains(f.Reason, "(DEMO_VERSION) can be updated, but updates are not switched on") ||
			!strings.Contains(f.Reason, "not updated: service db") {
			t.Errorf("%s: reason = %q", tag, f.Reason)
		}
	}
}

func TestUpdateTreatsAPrereleaseValueAsNotComparable(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n"
	for _, tag := range []string{"apache-2.44.0-rc1", "2.44.0-beta2"} {
		files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "DEMO_VERSION=" + tag + "\n"})
		f := function(report(t, files, fakeGit{}), FuncUpdate)
		if f.Works || !strings.Contains(f.Reason, "a pre-release that qhost does not compare") || !strings.Contains(f.Reason, "deploy only") ||
			!strings.Contains(f.Action, "stable release") {
			t.Errorf("%s: update = %+v", tag, f)
		}
	}
}

func TestUpdateOfASharedVariableIsAHintNotABlock(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  web:\n    image: registry.example.test/demo/web:${DEMO_VERSION}\n" +
		"  worker:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n"
	for mode, settings := range map[string]string{"manual": "version: 1\n", "automatic": "version: 1\nupdate:\n  mode: automatic\n", "none": "-"} {
		f := function(report(t, with(demoFiles(), map[string]string{"compose.yaml": compose, settingsKey: settings}), fakeGit{}), FuncUpdate)
		const hint = "variable DEMO_VERSION is shared by registry.example.test/demo/app, registry.example.test/demo/web, so only versions all images have are chosen"
		if f.Works != (mode != "none") || !strings.Contains(f.Reason, hint) || strings.Contains(f.Reason, "more than one image") {
			t.Errorf("%s: update = %+v", mode, f)
		}
	}
}
