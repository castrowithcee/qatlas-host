package routes

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderCaddyStackAndHostTargets(t *testing.T) {
	b, err := RenderCaddy(stackRoute("app.example.org"), NoGateway)
	if err != nil {
		t.Fatal(err)
	}
	want := fileMarker + "\napp.example.org {\n\treverse_proxy http://web.shop.qhost:8080\n}\n"
	if string(b) != want {
		t.Errorf("got:\n%s\nwant:\n%s", b, want)
	}
	r := Route{Domain: "a.example.org", Cert: CertInternal, Target: Target{Kind: KindHost, Port: 3000}}
	if _, err := RenderCaddy(r, NoGateway); !errors.Is(err, ErrNoGateway) {
		t.Fatalf("without a gateway: %v", err)
	}
	b, err = RenderCaddy(r, gw("172.30.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	want = fileMarker + "\na.example.org {\n\ttls internal\n\treverse_proxy http://172.30.0.1:3000\n}\n"
	if string(b) != want {
		t.Errorf("got:\n%s\nwant:\n%s", b, want)
	}
}

func TestRenderCaddyRefusesAnInvalidRoute(t *testing.T) {
	for _, d := range []string{"a.example.org {\nrespond 200", "A B", ""} {
		r := stackRoute("app.example.org")
		r.Domain = d
		if b, err := RenderCaddy(r, NoGateway); err == nil {
			t.Errorf("%q rendered:\n%s", d, b)
		}
	}
}

func TestCaddySyncWritesCaddyFilesAndLeavesOtherSuffixes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "routes")
	l, _ := List{}.With(stackRoute("a.example.org"))
	l, _ = l.With(stackRoute("b.example.org"))
	if changed, err := Caddy.Sync(dir, l, NoGateway); err != nil || len(changed) != 2 || changed[0] != "qhost-a.example.org.caddy" {
		t.Fatalf("first sync: %v %v", changed, err)
	}
	// A Traefik file that qhost wrote is not the Caddy writer's to remove.
	other := filepath.Join(dir, FileName("c.example.org"))
	if err := os.WriteFile(other, []byte(fileMarker+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, _ = l.Without("a.example.org")
	if changed, err := Caddy.Sync(dir, l, NoGateway); err != nil || len(changed) != 1 || changed[0] != "qhost-a.example.org.caddy" {
		t.Fatalf("removal: %v %v", changed, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("the file of the other format is gone: %v", err)
	}
	if changed, err := Caddy.Sync(dir, l, NoGateway); err != nil || len(changed) != 0 {
		t.Errorf("a second sync changes %v (%v)", changed, err)
	}
}

func TestCaddySyncRefusesAForeignFile(t *testing.T) {
	dir := t.TempDir()
	l, _ := List{}.With(stackRoute("a.example.org"))
	path := filepath.Join(dir, Caddy.FileName("a.example.org"))
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Caddy.Sync(dir, l, NoGateway); err == nil {
		t.Error("a foreign file was overwritten")
	}
}
