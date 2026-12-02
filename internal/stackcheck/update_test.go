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
