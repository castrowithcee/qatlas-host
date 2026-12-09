package routes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func gw(addr string) Gateway { return func() (string, error) { return addr, nil } }

func TestRenderIsValidYAMLWithTheValues(t *testing.T) {
	b, err := Render(stackRoute("app.example.org"), NoGateway)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		HTTP struct {
			Routers map[string]struct {
				Rule        string
				EntryPoints []string `yaml:"entryPoints"`
				Service     string
				TLS         map[string]string
			}
			Services map[string]struct {
				LoadBalancer struct{ Servers []struct{ URL string } } `yaml:"loadBalancer"`
			}
		}
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	r := doc.HTTP.Routers["qhost-app.example.org"]
	if r.Rule != "Host(`app.example.org`)" || r.TLS["certResolver"] != "letsencrypt" || r.Service != "qhost-app.example.org" ||
		len(r.EntryPoints) != 1 || r.EntryPoints[0] != "websecure" {
		t.Errorf("router: %+v", r)
	}
	if got := doc.HTTP.Services["qhost-app.example.org"].LoadBalancer.Servers[0].URL; got != "http://web.shop.qhost:8080" {
		t.Errorf("url %q", got)
	}
	if strings.Contains(string(b), "docker") {
		t.Error("the file names the Docker provider")
	}
}

func TestRenderInternalAndHostTarget(t *testing.T) {
	r := Route{Domain: "a.example.org", Cert: CertInternal, Target: Target{Kind: KindHost, Port: 3000}}
	if _, err := Render(r, NoGateway); !errors.Is(err, ErrNoGateway) {
		t.Fatalf("without a gateway: %v", err)
	}
	b, err := Render(r, gw("172.30.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"http://172.30.0.1:3000"`) || !strings.Contains(s, "tls: {}") || strings.Contains(s, "certResolver") {
		t.Errorf("%s", s)
	}
	for _, bad := range []string{"", "host.example.org", "172.30.0.1\n  x: y", "::1"} {
		if _, err := Render(r, gw(bad)); err == nil {
			t.Errorf("gateway %q accepted", bad)
		}
	}
}

func TestRenderRefusesInjection(t *testing.T) {
	for _, mod := range []func(*Route){
		func(r *Route) { r.Domain = "a.example.org`) || Host(`b.example.org" },
		func(r *Route) { r.Domain = "a.example.org\"\n  evil: 1" },
		func(r *Route) { r.Target.Service = "web\"\n          - url: \"http://evil" },
		func(r *Route) { r.Target.Stack = "shop\nx" },
	} {
		r := stackRoute("app.example.org")
		mod(&r)
		if b, err := Render(r, NoGateway); err == nil {
			t.Errorf("rendered:\n%s", b)
		}
	}
}

func TestSyncWritesRemovesAndKeepsForeignFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dynamic")
	l, _ := List{}.With(stackRoute("a.example.org"))
	l, _ = l.With(stackRoute("b.example.org"))
	changed, err := Sync(dir, l, NoGateway)
	if err != nil || len(changed) != 2 {
		t.Fatalf("first sync: %v %v", changed, err)
	}
	foreign := filepath.Join(dir, "mine.yml")
	lookalike := filepath.Join(dir, "qhost-hand.yml")
	for p, c := range map[string]string{foreign: "x: 1\n", lookalike: "# my own file\n"} {
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if changed, err = Sync(dir, l, NoGateway); err != nil || len(changed) != 0 {
		t.Fatalf("a second sync with the same list changes %v (%v)", changed, err)
	}
	l, _ = l.Without("a.example.org")
	if changed, err = Sync(dir, l, NoGateway); err != nil || len(changed) != 1 || changed[0] != FileName("a.example.org") {
		t.Fatalf("removal: %v %v", changed, err)
	}
	for _, p := range []string{foreign, lookalike, filepath.Join(dir, FileName("b.example.org"))} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s is gone: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, FileName("a.example.org"))); !os.IsNotExist(err) {
		t.Errorf("the file of the removed route is still there: %v", err)
	}
}

func TestSyncRefusesToOverwriteForeignFileAndLink(t *testing.T) {
	dir := t.TempDir()
	l, _ := List{}.With(stackRoute("a.example.org"))
	path := filepath.Join(dir, FileName("a.example.org"))
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(dir, l, NoGateway); err == nil {
		t.Error("a foreign file was overwritten")
	}
	if b, _ := os.ReadFile(path); string(b) != "mine\n" {
		t.Errorf("content changed: %s", b)
	}
	os.Remove(path)
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(dir, l, NoGateway); err == nil {
		t.Error("a link was replaced")
	}
	if b, _ := os.ReadFile(target); string(b) != "keep\n" {
		t.Errorf("link target changed: %s", b)
	}
}

func TestSyncFailsBeforeChangingAnythingOnARouteWithoutGateway(t *testing.T) {
	dir := t.TempDir()
	l, _ := List{}.With(stackRoute("a.example.org"))
	l, _ = l.With(Route{Domain: "h.example.org", Cert: CertInternal, Target: Target{Kind: KindHost, Port: 1}})
	if _, err := Sync(dir, l, NoGateway); !errors.Is(err, ErrNoGateway) {
		t.Fatalf("%v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("wrote %d files", len(entries))
	}
}
