package stackcheck

import (
	"strings"
	"testing"
)

func TestUpdateNamesTheImagesThatAreOnlyDeployedInEveryMode(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  db:\n    image: registry.example.test/demo/db:11.8.3\n" +
		"  cache:\n    image: ${CACHE_IMAGE:-registry.example.test/demo/cache:7.2.1-alpine}\n"
	// The value in .env has another repository than the default, so the image is not a version variable.
	env := goodEnv + "CACHE_IMAGE=registry.example.test/other/cache:1.0.0\n"
	for name, settings := range map[string]string{"no settings": "-", "manual": "version: 1\n", "automatic": "version: 1\nupdate:\n  mode: automatic\n"} {
		r := report(t, with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": env, settingsKey: settings}), fakeGit{})
		got := function(r, FuncUpdate).Reason
		if !strings.Contains(got, "not updated: service cache, image registry.example.test/other/cache:1.0.0") || !strings.Contains(got, "(1 more image(s))") {
			t.Errorf("%s: reason = %q", name, got)
		}
	}
}

func TestUpdateTakesAWholeImageVariableForAVersionVariable(t *testing.T) {
	const compose = "services:\n  db:\n    image: ${DB_IMAGE:-registry.example.test/demo/db:11.8.3-noble}\n"
	const auto = "version: 1\nupdate:\n  mode: automatic\n"
	r := report(t, with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "-", settingsKey: auto}), fakeGit{})
	f := function(r, FuncUpdate)
	if !f.Works || !strings.Contains(f.Reason, "DB_IMAGE") || len(f.NotUpdated) != 0 {
		t.Errorf("update = %+v", f)
	}
	hints := ruleFindings(r, RuleDefaultVersion)
	if len(hints) != 1 || hints[0].Severity != SeverityHint || !strings.Contains(hints[0].Cause, "DB_IMAGE=registry.example.test/demo/db:11.8.3-noble") {
		t.Errorf("hints = %+v", hints)
	}
	// With the whole image in .env there is nothing new to say.
	files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "DB_IMAGE=registry.example.test/demo/db:11.8.4\n", settingsKey: auto})
	r = report(t, files, fakeGit{})
	if f = function(r, FuncUpdate); !f.Works || len(f.NotUpdated) != 0 || len(ruleFindings(r, RuleDefaultVersion)) != 0 {
		t.Errorf("update with .env = %+v, findings %+v", f, r.Findings)
	}
}

func TestUpdateTakesATagWithADefaultAndHonoursSecretsEnv(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${APP_TAG:-1.2.3}\n"
	const auto = "version: 1\nupdate:\n  mode: automatic\n"
	files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "-", settingsKey: auto})
	r := report(t, files, fakeGit{})
	if f := function(r, FuncUpdate); !f.Works || !strings.Contains(f.Reason, "APP_TAG") || len(ruleFindings(r, RuleDefaultVersion)) != 1 {
		t.Errorf("update = %+v, findings %+v", f, r.Findings)
	}
	// Updates off: no hint. secrets.env sets the variable: not updated, no hint.
	if got := ruleFindings(report(t, with(files, map[string]string{settingsKey: "-"}), fakeGit{}), RuleDefaultVersion); len(got) != 0 {
		t.Errorf("hint with updates off: %+v", got)
	}
	r = report(t, with(files, map[string]string{"secrets.env": goodSecrets + "APP_TAG=1.2.3\n"}), fakeGit{})
	f := function(r, FuncUpdate)
	if f.Works || len(f.NotUpdated) != 1 || f.NotUpdated[0].Kind != SkipSecretsEnv || len(ruleFindings(r, RuleDefaultVersion)) != 0 {
		t.Errorf("update with secrets.env = %+v, findings %+v", f, r.Findings)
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

func TestUpdateListsEveryNotUpdatedImageWithKindReasonAndFix(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  db:\n    image: registry.example.test/demo/db:11.8.3\n" +
		"  cache:\n    image: ${CACHE_IMAGE:-registry.example.test/demo/cache:7.2.1-alpine}\n" +
		"  web:\n    image: registry.example.test/demo/web:latest\n" +
		"  queue:\n    image: registry.example.test/demo/queue\n" +
		"  mail:\n    image: registry.example.test/demo/mail:${MAIL_VERSION}\n"
	files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "DEMO_VERSION=1.2.3\nMAIL_VERSION=2.0.0-rc1\nCACHE_IMAGE=registry.example.test/other/cache:1.0.0\n", settingsKey: "-"})
	r := report(t, files, fakeGit{})
	f := function(r, FuncUpdate)
	want := map[string]string{"db": "fixed-tag", "cache": "default-image", "web": "floating-tag", "queue": "floating-tag", "mail": SkipPrerelease}
	if len(f.NotUpdated) != len(want) || r.NotUpdated() != len(want) {
		t.Fatalf("not updated = %+v", f.NotUpdated)
	}
	for _, n := range f.NotUpdated {
		if want[n.Service] != n.Kind || n.Image == "" || n.Reason == "" || n.Fix == "" {
			t.Errorf("entry %+v, want kind %q", n, want[n.Service])
		}
		delete(want, n.Service)
	}
	if len(want) != 0 {
		t.Errorf("missing services: %v", want)
	}
	if !strings.Contains(f.Reason, "(4 more image(s))") {
		t.Errorf("the short reason changed: %q", f.Reason)
	}
}

func TestUpdateListsAnImageWhoseVariableIsOnlyInSecrets(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n" +
		"  web:\n    image: registry.example.test/demo/web:${WEB_VERSION}\n"
	files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": "DEMO_VERSION=1.2.3\n", "secrets.env": "WEB_VERSION=1.0.0\n"})
	f := function(report(t, files, fakeGit{}), FuncUpdate)
	if len(f.NotUpdated) != 1 || f.NotUpdated[0].Kind != SkipSecretsEnv || f.NotUpdated[0].Service != "web" {
		t.Errorf("not updated = %+v", f.NotUpdated)
	}
}

func TestUpdateOfAStackWithNoSkippedImageListsNone(t *testing.T) {
	r := report(t, demoFiles(), fakeGit{})
	if n := function(r, FuncUpdate).NotUpdated; len(n) != 0 || r.NotUpdated() != 0 {
		t.Errorf("not updated = %+v", n)
	}
}

func TestUpdateReasonNamesAnEnvironmentVariableWithItsServiceInEveryCase(t *testing.T) {
	const compose = "services:\n  app:\n    image: registry.example.test/demo/app:1.0.0\n    environment:\n      - RUNNER_IMAGE=${RUNNER_IMAGE:-registry.example.test/demo/runner:1.0.1}\n"
	for name, env := range map[string]string{"default": "-", "in .env": "RUNNER_IMAGE=registry.example.test/demo/runner:1.0.2\n"} {
		files := with(demoFiles(), map[string]string{"compose.yaml": compose, ".env": env, settingsKey: "version: 1\nupdate:\n  mode: automatic\n"})
		f := function(report(t, files, fakeGit{}), FuncUpdate)
		if !f.Works || !strings.Contains(f.Reason, "RUNNER_IMAGE is in the environment of service app") {
			t.Errorf("%s: update = %+v", name, f)
		}
	}
}
