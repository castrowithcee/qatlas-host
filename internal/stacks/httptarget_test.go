package stacks

import (
	"strings"
	"testing"
)

func TestHTTPTargetByService(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": appCompose,
		settingsKey: "version: 2\ncheck: {http: {service: app, port: 8080, path: '/health?x=1', scheme: https, contains: ok}}\n"})
	if s.Err != nil {
		t.Fatal(s.Err)
	}
	h := s.Rules.Check.HTTP
	if h.URL != "" || h.Service != "app" || h.Port != 8080 || h.Path != "/health?x=1" || h.Scheme != "https" || h.Status != 200 {
		t.Fatalf("http = %+v", h)
	}
	if got := h.Target(); got != "service app, port 8080" {
		t.Errorf("target = %q", got)
	}
	// The file form round-trips and carries the defaults of the service form.
	data, err := EncodeSettings(s.Rules)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseSettings(data)
	if err != nil || *back.Check.HTTP != *h {
		t.Fatalf("round trip = %+v, %v\n%s", back.Check.HTTP, err, data)
	}
	if strings.Contains(string(data), "url:") {
		t.Errorf("a service check writes no url:\n%s", data)
	}
}

func TestHTTPTargetDefaults(t *testing.T) {
	r, err := ParseSettings([]byte("version: 2\ncheck: {http: {service: app, port: 80}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if h := r.Check.HTTP; h.Path != "/" || h.Scheme != "http" {
		t.Errorf("http = %+v", h)
	}
}

func TestHTTPTargetRefusals(t *testing.T) {
	for _, c := range []struct{ name, http, want string }{
		{"both", "url: 'http://x', service: app, port: 80", "either url or service"},
		{"neither", "status: 200", "url, or service"},
		{"port without service", "port: 80", "check.http.service"},
		{"no port", "service: app", "check.http.port"},
		{"port zero", "service: app, port: 0", "check.http.port"},
		{"port too high", "service: app, port: 65536", "check.http.port"},
		{"bad service", "service: 'a b', port: 80", "check.http.service"},
		{"path without slash", "service: app, port: 80, path: health", "check.http.path"},
		{"path with fragment", "service: app, port: 80, path: '/a#b'", "check.http.path"},
		{"bad scheme", "service: app, port: 80, scheme: ftp", "check.http.scheme"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseSettings([]byte("version: 2\ncheck: {http: {" + c.http + "}}\n"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestCheckHTTPTarget(t *testing.T) {
	compose := "services:\n  app:\n    image: x:${V}\n    ports:\n      - '127.0.0.1:9000:8080/tcp'\n      - target: 9090\n        published: 19090\n" +
		"      - '7000-7010:7000-7010'\n      - '3000'\n  db:\n    image: y:1\n"
	s := one(t, map[string]string{"compose.yaml": compose})
	for _, c := range []struct {
		service  string
		port     int
		rootless bool
		want     string
	}{
		{"app", 8080, true, ""},
		{"app", 9090, true, ""},
		{"app", 7005, true, ""},
		{"app", 3000, true, ""},
		{"app", 1234, false, ""},
		{"app", 1234, true, "publish port 1234"},
		{"db", 5432, true, "publish port 5432"},
		{"db", 5432, false, ""},
		{"web", 80, false, `no service "web"`},
	} {
		err := CheckHTTPTarget(s, HTTPCheck{Service: c.service, Port: c.port}, c.rootless)
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s:%d rootless=%v: err = %v, want %q", c.service, c.port, c.rootless, err, c.want)
		}
	}
	if err := CheckHTTPTarget(s, HTTPCheck{URL: "http://x"}, true); err != nil {
		t.Errorf("a URL always fits: %v", err)
	}
}

func TestUnmetHTTPTarget(t *testing.T) {
	compose := "services:\n  app:\n    image: x:1\n"
	s := one(t, map[string]string{"compose.yaml": compose})
	rules := func(h HTTPCheck) *Rules { r := &Rules{}; r.Check.HTTP = &h; return r }
	s.Rules = rules(HTTPCheck{Service: "web", Port: 80})
	if te := UnmetHTTPTarget(s, false); te == nil || !strings.Contains(te.Error(), `no service "web"`) {
		t.Errorf("missing service: %v", te)
	}
	s.Rules = rules(HTTPCheck{Service: "app", Port: 80})
	if te := UnmetHTTPTarget(s, true); te == nil || UnmetHTTPTarget(s, false) != nil {
		t.Errorf("rootless without a published port: %v", te)
	}
	s.Rules = rules(HTTPCheck{URL: "http://x"})
	if te := UnmetHTTPTarget(s, true); te != nil {
		t.Errorf("a URL always fits: %v", te)
	}
}
