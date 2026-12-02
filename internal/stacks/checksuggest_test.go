package stacks

import (
	"slices"
	"testing"
)

const nextcloudCompose = "services:\n  app:\n    image: docker.io/library/nextcloud:${NC_VERSION}\n    ports: ['8080:80']\n  db:\n    image: example/db:1\n    expose: ['5432']\n"

func suggestFor(t *testing.T, compose string, rootless bool, runtime map[string][]RuntimePort) []HTTPSuggestion {
	t.Helper()
	s := one(t, map[string]string{"compose.yaml": compose, ".env": "NC_VERSION=29.0.1\n"})
	if s.Err != nil {
		t.Fatal(s.Err)
	}
	return SuggestHTTPChecks(s, rootless, runtime)
}

func TestSuggestNextcloudUsesTheListedTemplate(t *testing.T) {
	got := suggestFor(t, nextcloudCompose, false, nil)
	want := HTTPSuggestion{Service: "app", Image: "docker.io/library/nextcloud", Port: 80, PortSource: PortFromPorts,
		Path: "/status.php", Status: 200, Contains: `"maintenance":false`, Excludes: `"needsDbUpgrade":true`}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("suggestions = %+v, want [%+v]", got, want)
	}
}

func TestSuggestUptimeKuma(t *testing.T) {
	got := suggestFor(t, "services:\n  kuma:\n    image: louislam/uptime-kuma:${NC_VERSION}\n    expose: [3001]\n", false, nil)
	if len(got) != 1 || got[0].Path != "/api/entry-page" || got[0].Contains != `"type":"entryPage"` || got[0].Weak || got[0].PortSource != PortFromExpose {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestSuggestUnknownImageIsWeak(t *testing.T) {
	got := suggestFor(t, "services:\n  web:\n    image: example/web:${NC_VERSION}\n    expose: ['8000']\n", false, nil)
	if len(got) != 1 || !got[0].Weak || got[0].Path != "/" || got[0].Status != 200 || got[0].Contains != "" || got[0].Excludes != "" {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestSuggestRootlessNeedsAPublishedPort(t *testing.T) {
	const exposeOnly = "services:\n  web:\n    image: example/web:${NC_VERSION}\n    expose: ['8000']\n"
	if got := suggestFor(t, exposeOnly, true, nil); len(got) != 0 {
		t.Fatalf("rootless without published port: %+v", got)
	}
	// The ports of the container count only when published.
	runtime := map[string][]RuntimePort{"web": {{Port: 9000}}}
	if got := suggestFor(t, "services:\n  web:\n    image: example/web:${NC_VERSION}\n", true, runtime); len(got) != 0 {
		t.Fatalf("rootless with unpublished image port: %+v", got)
	}
	runtime["web"] = []RuntimePort{{Port: 9000, Published: true}}
	if got := suggestFor(t, "services:\n  web:\n    image: example/web:${NC_VERSION}\n", true, runtime); len(got) != 1 || got[0].Port != 9000 || got[0].PortSource != PortFromContainer {
		t.Fatalf("rootless with published image port: %+v", got)
	}
	if got := suggestFor(t, nextcloudCompose, true, nil); len(got) != 1 || got[0].Port != 80 {
		t.Fatalf("rootless with ports: %+v", got)
	}
}

func TestSuggestImagePortsOnlyWithoutComposePorts(t *testing.T) {
	const noPorts = "services:\n  web:\n    image: example/web:${NC_VERSION}\n"
	if want := []string{"web"}; !slices.Equal(RuntimeServices(one(t, map[string]string{"compose.yaml": noPorts, ".env": "NC_VERSION=1.0.0\n"}), false), want) {
		t.Errorf("runtime services")
	}
	got := suggestFor(t, noPorts, false, map[string][]RuntimePort{"web": {{Port: 3000}}})
	if len(got) != 1 || got[0].Port != 3000 || got[0].PortSource != PortFromContainer {
		t.Fatalf("suggestions = %+v", got)
	}
	if rs := RuntimeServices(one(t, map[string]string{"compose.yaml": nextcloudCompose, ".env": "NC_VERSION=1.0.0\n"}), false); len(rs) != 0 {
		t.Errorf("a service with ports needs no runtime ports: %v", rs)
	}
}

func TestSuggestWithoutASingleVersionedServiceOffersEveryServiceWithAPort(t *testing.T) {
	got := suggestFor(t, "services:\n  a:\n    image: example/a:${NC_VERSION}\n    expose: ['80']\n  b:\n    image: example/b:${NC_VERSION}\n    expose: ['81']\n  c:\n    image: example/c:1\n    expose: ['82']\n", false, nil)
	if len(got) != 3 || got[0].Service != "a" || got[2].Service != "c" {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestSuggestNothingForAStackWithAnHTTPCheck(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": nextcloudCompose, ".env": "NC_VERSION=29.0.1\n",
		settingsKey: "version: 2\ncheck: {http: {service: app, port: 80}}\n"})
	if got := SuggestHTTPChecks(s, false, nil); len(got) != 0 {
		t.Fatalf("suggestions = %+v", got)
	}
}
