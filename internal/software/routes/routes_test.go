package routes

import (
	"strings"
	"testing"
)

func TestValidDomain(t *testing.T) {
	for in, want := range map[string]string{
		"app.example.org":       "app.example.org",
		"APP.Example.ORG":       "app.example.org",
		"a-b.example.com":       "a-b.example.com",
		"shop.test":             "shop.test",
		"xn--bcher-kva.example": "xn--bcher-kva.example",
	} {
		got, err := ValidDomain(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	for in, hint := range map[string]string{
		"":                                "1 to 253",
		"example":                         "two parts",
		"*.example.org":                   "wildcard",
		"bücher.example.org":              "punycode",
		"app.example.org.":                "trailing dot",
		"-a.example.org":                  "dash",
		"a..example.org":                  "empty part",
		"a b.example.org":                 "letters, digits",
		"a_b.example.org":                 "letters, digits",
		"192.0.2.1":                       "IP address",
		"a/b.example.org":                 "letters, digits",
		"a.example.org\nx.org":            "letters, digits",
		strings.Repeat("a", 64) + ".org":  "1 to 63",
		strings.Repeat("a.", 130) + "org": "1 to 253",
	} {
		_, err := ValidDomain(in)
		if err == nil || !strings.Contains(err.Error(), hint) {
			t.Errorf("%q: got %v; want an error with %q", in, err, hint)
		}
	}
}

func stackRoute(domain string) Route {
	return Route{Domain: domain, Cert: CertACME, Target: Target{Kind: KindStack, Stack: "shop", Service: "web", Port: 8080}}
}

func TestRouteCheck(t *testing.T) {
	bad := map[string]func(*Route){
		"port zero":        func(r *Route) { r.Target.Port = 0 },
		"port too high":    func(r *Route) { r.Target.Port = 65536 },
		"cert":             func(r *Route) { r.Cert = "none" },
		"kind":             func(r *Route) { r.Target.Kind = "pod" },
		"stack upper":      func(r *Route) { r.Target.Stack = "Shop" },
		"stack empty":      func(r *Route) { r.Target.Stack = "" },
		"service injected": func(r *Route) { r.Target.Service = "web\n    x: y" },
		"service url":      func(r *Route) { r.Target.Service = "web/evil" },
		"host with stack":  func(r *Route) { r.Target.Kind = KindHost },
	}
	for name, mod := range bad {
		r := stackRoute("app.example.org")
		mod(&r)
		if _, err := r.Check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	host := Route{Domain: "a.example.org", Cert: CertInternal, Target: Target{Kind: KindHost, Port: 3000}}
	if _, err := host.Check(); err != nil {
		t.Errorf("host target: %v", err)
	}
}

func TestListDuplicatesAndOrder(t *testing.T) {
	l, err := List{}.With(stackRoute("b.example.org"))
	if err != nil {
		t.Fatal(err)
	}
	if l, err = l.With(stackRoute("a.example.org")); err != nil || l.Routes[0].Domain != "a.example.org" {
		t.Fatalf("not sorted: %v %v", l, err)
	}
	if _, err = l.With(stackRoute("B.example.org")); err == nil || !strings.Contains(err.Error(), "two routes") {
		t.Errorf("duplicate by case: %v", err)
	}
	if _, err = l.Without("c.example.org"); err == nil {
		t.Error("removing a missing route succeeded")
	}
	if l, err = l.Without("A.example.org"); err != nil || len(l.Routes) != 1 {
		t.Errorf("remove: %v %v", l, err)
	}
}

func TestEncodeDecode(t *testing.T) {
	l, _ := List{}.With(stackRoute("a.example.org"))
	b, err := l.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(b)
	if err != nil || len(got.Routes) != 1 || got.Routes[0] != l.Routes[0] {
		t.Fatalf("round trip: %v %v", got, err)
	}
	if got, err := Decode(nil); err != nil || len(got.Routes) != 0 {
		t.Errorf("empty file: %v %v", got, err)
	}
	for name, in := range map[string]string{
		"unknown field": `{"version":1,"routes":[],"x":1}`,
		"other version": `{"version":2,"routes":[]}`,
		"bad domain":    `{"version":1,"routes":[{"domain":"*.x.org","cert":"acme","target":{"kind":"host","port":1}}]}`,
		"not json":      `routes:`,
	} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
