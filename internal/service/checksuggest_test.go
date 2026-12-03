package service_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

const suggestBodyMarker = "body-marker-that-must-not-leak"

// checkSuggestHarness binds a stack with a Nextcloud image whose container publishes port 80 at an httptest server.
// The engine is rootless, so the address is the published port, which the test server provides.
func checkSuggestHarness(t *testing.T, compose string, hits *[]string) (*harness, *fakeDocker) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits = append(*hits, r.URL.Path)
		_, _ = w.Write([]byte(`{"maintenance":false,"note":"` + suggestBodyMarker + `"}`))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	c := running("c1", "demo-stack-app-1", map[string]string{lblProject: "demo-stack", "com.docker.compose.service": "app"})
	fd := &fakeDocker{list: []docker.Container{c}, details: map[string]docker.Details{"c1": {Container: c,
		Ports: []docker.Port{{PrivatePort: 80, PublicPort: port, Protocol: "tcp", HostIP: "127.0.0.1"}}}}}
	files := map[string]string{"demo-stack/compose.yaml": compose, "demo-stack/.env": "NC_VERSION=29.0.1\n"}
	return boundWith(t, nil, files, withDocker(fd), func(c *service.Config) { c.Engine = "rootless:test" }), fd
}

func TestCheckSuggestNextcloudAndLiveProbeShowNoContent(t *testing.T) {
	var hits []string
	h, _ := checkSuggestHarness(t, "services:\n  app:\n    image: nextcloud:${NC_VERSION}\n    ports: ['8080:80']\n", &hits)
	checkNextcloudSuggestion(t, h, len(hits))
	var res control.CheckSuggestResult
	if err := h.call(control.CheckSuggestCommand, control.CheckSuggestArgs{Stack: "demo-stack", Probe: true}, &res); err != nil {
		t.Fatal(err)
	}
	p := res.Suggestions[0].Probe
	if len(hits) != 1 || hits[0] != "/status.php" || p == nil || p.Status != 200 || !p.Matches ||
		p.ContainsFound == nil || !*p.ContainsFound || p.ExcludesFound == nil || *p.ExcludesFound {
		t.Fatalf("probe = %+v, hits %v", p, hits)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), suggestBodyMarker) {
		t.Errorf("the answer carries content: %s", raw)
	}
}

func TestCheckSuggestUnknownImageIsWeak(t *testing.T) {
	var hits []string
	h, _ := checkSuggestHarness(t, "services:\n  app:\n    image: example/app:${NC_VERSION}\n    ports: ['8080:80']\n", &hits)
	var res control.CheckSuggestResult
	if err := h.call(control.CheckSuggestCommand, control.CheckSuggestArgs{Stack: "demo-stack", Probe: true}, &res); err != nil {
		t.Fatal(err)
	}
	s := res.Suggestions[0]
	if !s.Weak || s.Path != "/" || s.Contains != "" || s.Probe == nil || !s.Probe.Matches || s.Probe.ContainsFound != nil {
		t.Fatalf("suggestion = %+v", s)
	}
}

func TestCheckSuggestProbeOfOnePortAsksOnlyThatPort(t *testing.T) {
	var hits []string
	h, _ := checkSuggestHarness(t, "services:\n  app:\n    image: example/app:${NC_VERSION}\n    ports: ['8080:80', '8081:81']\n", &hits)
	var res control.CheckSuggestResult
	if err := h.call(control.CheckSuggestCommand, control.CheckSuggestArgs{Stack: "demo-stack", Service: "app", Port: 80, Probe: true}, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Suggestions) != 1 || res.Suggestions[0].Port != 80 || len(hits) != 1 {
		t.Fatalf("suggestions = %+v, requests = %v", res.Suggestions, hits)
	}
	err := h.call(control.CheckSuggestCommand, control.CheckSuggestArgs{Stack: "demo-stack", Service: "app", Port: 9, Probe: true}, nil)
	wantCode(t, err, control.CodeInvalid)
	if len(hits) != 1 {
		t.Fatalf("a refused call made requests: %v", hits)
	}
}

func TestCheckSuggestRootlessWithoutPublishedPortHasNone(t *testing.T) {
	h := boundWith(t, nil, map[string]string{"demo-stack/compose.yaml": "services:\n  app:\n    image: nextcloud:${NC_VERSION}\n    expose: ['80']\n",
		"demo-stack/.env": "NC_VERSION=29.0.1\n"}, withDocker(&fakeDocker{}), func(c *service.Config) { c.Engine = "rootless:test" })
	var res control.CheckSuggestResult
	if err := h.call(control.CheckSuggestCommand, control.CheckSuggestArgs{Stack: "demo-stack"}, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Suggestions) != 0 || res.Reason == "" || res.Existing {
		t.Fatalf("result = %+v", res)
	}
}

func TestCheckSuggestRefusals(t *testing.T) {
	var hits []string
	h, _ := checkSuggestHarness(t, "services:\n  app:\n    image: nextcloud:${NC_VERSION}\n    ports: ['8080:80']\n", &hits)
	for name, tc := range map[string]struct {
		args control.CheckSuggestArgs
		code string
	}{
		"no stack":        {control.CheckSuggestArgs{}, control.CodeBadRequest},
		"unknown stack":   {control.CheckSuggestArgs{Stack: "nope"}, control.CodeNoSuchStack},
		"unknown service": {control.CheckSuggestArgs{Stack: "demo-stack", Service: "db", Probe: true}, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) { wantCode(t, h.call(control.CheckSuggestCommand, tc.args, nil), tc.code) })
	}
	if len(hits) != 0 {
		t.Errorf("a refused call made requests: %v", hits)
	}
}

func checkNextcloudSuggestion(t *testing.T, h *harness, hits int) {
	t.Helper()
	var res control.CheckSuggestResult
	if err := h.call(control.CheckSuggestCommand, control.CheckSuggestArgs{Stack: "demo-stack"}, &res); err != nil {
		t.Fatal(err)
	}
	if hits != 0 {
		t.Fatalf("a suggestion without probe made requests: %d", hits)
	}
	if len(res.Suggestions) != 1 || res.Choose || res.Existing {
		t.Fatalf("result = %+v", res)
	}
	s := res.Suggestions[0]
	if s.Service != "app" || s.Port != 80 || s.Path != "/status.php" || s.Status != 200 || s.Weak || s.Probe != nil ||
		s.Contains != `"maintenance":false` || s.Excludes != `"needsDbUpgrade":true` {
		t.Fatalf("suggestion = %+v", s)
	}
}
