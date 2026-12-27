package routes

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAThousandRoutesAreKeptAndWrittenForBothProxies(t *testing.T) {
	const size = 1000
	var l List
	for i := range size {
		// Names of a length that few hosts have, so the bound of the file is far from what a real list needs.
		name := fmt.Sprintf("customer-%s-%04d", strings.Repeat("x", 45), i)
		l.Routes = append(l.Routes, Route{Domain: name + "." + strings.Repeat("shop.", 20) + "example.org", Cert: CertACME,
			Target: Target{Kind: KindStack, Stack: name, Service: "web", Port: 8080}})
	}
	file := filepath.Join(t.TempDir(), ListRel)
	if err := WriteFile(file, l); err != nil {
		t.Fatal(err)
	}
	data, err := ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil || len(got.Routes) != size {
		t.Fatalf("%d routes, %v", len(got.Routes), err)
	}
	for name, f := range map[string]Format{"traefik": Traefik, "caddy": Caddy} {
		dir := t.TempDir()
		if changed, err := f.Sync(dir, got, NoGateway); err != nil || len(changed) != size {
			t.Fatalf("%s: %d files written, %v", name, len(changed), err)
		}
		if changed, err := f.Sync(dir, got, NoGateway); err != nil || len(changed) != 0 {
			t.Errorf("%s: %d files written again, %v", name, len(changed), err)
		}
		if _, err := SyncOverride(dir, name, got); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, OverrideFile))
		if err != nil || strings.Count(string(b), "external: true") != size {
			t.Errorf("%s: the proxy joins %d networks, %v", name, strings.Count(string(b), "external: true"), err)
		}
	}
}

func TestTheLongestNamesOfMaxRoutesFitTheFile(t *testing.T) {
	domain := strings.Repeat(strings.Repeat("d", 49)+".", 5) + "aaa"
	one, err := List{Routes: []Route{{Domain: domain, Cert: CertInternal,
		Target: Target{Kind: KindStack, Stack: strings.Repeat("s", 64), Service: strings.Repeat("w", 63), Port: 65535}}}}.Encode()
	if err != nil || len(domain) != 253 || len(one)*MaxRoutes > maxFileBytes {
		t.Fatalf("%d bytes each, domain of %d, %v", len(one), len(domain), err)
	}
}
