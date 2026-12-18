package routes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func routeTo(domain, stack, service string) Route {
	return Route{Domain: domain, Cert: CertInternal, Target: Target{Kind: KindStack, Stack: stack, Service: service, Port: 80}}
}

func TestSameServiceNameInTwoStacksGivesTwoAddresses(t *testing.T) {
	var urls []string
	for _, r := range []Route{routeTo("a.example.org", "shop", "web"), routeTo("b.example.org", "blog", "web")} {
		u, err := upstream(r.Target, NoGateway)
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, u)
	}
	if urls[0] == urls[1] || urls[0] != "http://web.shop.qhost:80" || urls[1] != "http://web.blog.qhost:80" {
		t.Errorf("addresses %v", urls)
	}
}

func TestOverrideJoinsOneNetworkPerStackAndNoSharedOne(t *testing.T) {
	l := List{Routes: []Route{routeTo("a.example.org", "shop", "web"), routeTo("b.example.org", "shop", "api"),
		routeTo("c.example.org", "blog", "web"), {Domain: "d.example.org", Cert: CertInternal, Target: Target{Kind: KindHost, Port: 1}}}}
	if got := strings.Join(l.Stacks(), " "); got != "blog shop" {
		t.Fatalf("stacks %q", got)
	}
	var doc struct {
		Services map[string]struct{ Networks []string }
		Networks map[string]struct{ External bool }
	}
	b := RenderOverride("traefik", l.Stacks())
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if got := strings.Join(doc.Services["traefik"].Networks, " "); got != "default qhost-proxy-blog qhost-proxy-shop" {
		t.Errorf("networks %q", got)
	}
	if len(doc.Networks) != 2 || !doc.Networks["qhost-proxy-shop"].External || !doc.Networks["qhost-proxy-blog"].External {
		t.Errorf("declared %+v", doc.Networks)
	}
}

func TestSyncOverrideWritesChangesRemovesAndKeepsForeign(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, OverrideFile)
	l := List{Routes: []Route{routeTo("a.example.org", "shop", "web")}}
	if ch, err := SyncOverride(dir, "traefik", l); err != nil || !ch {
		t.Fatalf("write: %v %v", ch, err)
	}
	if ch, err := SyncOverride(dir, "traefik", l); err != nil || ch {
		t.Fatalf("again: %v %v", ch, err)
	}
	if ch, err := SyncOverride(dir, "traefik", List{}); err != nil || !ch {
		t.Fatalf("remove: %v %v", ch, err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("the file stayed")
	}
	if ch, err := SyncOverride(dir, "traefik", List{}); err != nil || ch {
		t.Fatalf("nothing to do: %v %v", ch, err)
	}
	if err := os.WriteFile(path, []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SyncOverride(dir, "traefik", l); err == nil {
		t.Error("a foreign file in the way of a route was not named")
	}
	if ch, err := SyncOverride(dir, "traefik", List{}); err != nil || ch {
		t.Errorf("a foreign file no route needs: %v %v", ch, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "services: {}\n" {
		t.Errorf("foreign file now %q", b)
	}
}
