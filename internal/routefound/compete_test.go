package routefound

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func hostRoute(domain string) routes.Route {
	return routes.Route{Domain: domain, Cert: routes.CertACME, Target: routes.Target{Kind: routes.KindHost, Port: 3000}}
}

func TestDomainsOfTwoRules(t *testing.T) {
	const path = "Host(`a.example.org`) && PathPrefix(`/api`)"
	useProxy(t, "on", hostRoute("a.example.org"))
	for name, tc := range map[string]struct {
		one, two   []string
		want, also string
	}{
		"the same domain":  {[]string{"rule", "Host(`a.example.org`)"}, []string{"rule", "Host(`a.example.org`)"}, "inactive domain-duplicate", "inactive domain-duplicate"},
		"a priority":       {[]string{"rule", "Host(`a.example.org`)", "priority", "100"}, []string{"rule", "Host(`a.example.org`)"}, "active ", "inactive domain-duplicate"},
		"a path of it":     {[]string{"rule", path}, []string{"rule", "Host(`a.example.org`)"}, "active ", "active "},
		"two paths":        {[]string{"rule", path}, []string{"rule", "Host(`a.example.org`) && PathPrefix(`/web`)"}, "active ", "active "},
		"behind the route": {[]string{"rule", "Host(`a.example.org`)", "priority", "1"}, []string{"rule", "Host(`b.example.org`)"}, "inactive route-first", "active "},
		"one of two domains": {[]string{"rule", "Host(`a.example.org`) || Host(`c.example.org`)"}, []string{"rule", "Host(`a.example.org`)", "priority", "100"},
			"active domain-duplicate", "active "},
		"a pattern":   {[]string{"rule", "Host(`a.example.org`)"}, []string{"rule", "HostRegexp(`^[a-z]+\\.example\\.org$`)"}, "inactive domain-duplicate", "unknown no-domain"},
		"a condition": {[]string{"rule", "Host(`a.example.org`)"}, []string{"rule", "Host(`a.example.org`) && Method(`POST`)"}, "unknown domain-shared", "active "},
		"a wildcard":  {[]string{"rule", "Host(`a.example.org`)"}, []string{"rule", "Host(`*.example.org`)", "priority", "1"}, "active ", "active "},
	} {
		t.Run(name, func(t *testing.T) {
			labelsOf := func(stack string, set []string) []string {
				var out []string
				for i := 0; i < len(set); i += 2 {
					out = append(out, rulePrefix+stack+"."+set[i], set[i+1])
				}
				return out
			}
			r := collect(proxyContainer(routes.NetworkName("one"), routes.NetworkName("two")), app("one", labelsOf("one", tc.one)...), app("two", labelsOf("two", tc.two)...))
			for stack, want := range map[string]string{"one": tc.want, "two": tc.also} {
				if s := statusOf(t, r, stack); string(s.State)+" "+codes(s.Reasons) != want {
					t.Errorf("%s: %s %q, want %q", stack, s.State, codes(s.Reasons), want)
				}
			}
		})
	}
}

func TestNamesThatTwoStacksUse(t *testing.T) {
	useProxy(t, "on")
	proxy := proxyContainer(routes.NetworkName("one"), routes.NetworkName("two"))
	r := collect(proxy, app("one", rulePrefix+"one.rule", "-", rulePrefix+"web.rule", "Host(`a.example.org`)"),
		app("two", rulePrefix+"two.rule", "-", rulePrefix+"web.rule", "Host(`b.example.org`)"))
	port := "traefik.http.services.web.loadbalancer.server.port"
	s := collect(proxy, app("one", port, "80"), app("two", port, "80"))
	for _, st := range []Status{statusOf(t, r, "one"), statusOf(t, r, "two"), statusOf(t, s, "one"), statusOf(t, s, "two")} {
		if st.State != StateInactive || codes(st.Reasons) != string(NameConflict) {
			t.Errorf("%+v", st)
		}
	}
	twice := app("one")
	twice.Name = "one-web-2"
	if st := statusOf(t, collect(proxy, app("one"), twice), "one"); st.State != StateActive {
		t.Errorf("two containers of one service: %+v", st)
	}
}

func TestRoutesThatLabelsTakeOver(t *testing.T) {
	useProxy(t, "on", hostRoute("shop.example.org"), hostRoute("free.example.org"))
	proxy := proxyContainer(routes.NetworkName("shop"))
	for name, tc := range map[string]struct {
		app  control.ContainerDetail
		want RouteState
	}{
		"served by labels":        {app("shop"), RouteReplaced},
		"only a path":             {app("shop", rulePrefix+"shop.rule", "Host(`shop.example.org`) && PathPrefix(`/api`)"), ""},
		"a lower priority":        {app("shop", rulePrefix+"shop.priority", "1"), ""},
		"labels that do not work": {with(app("shop", networkLabel, "edge"), networks("edge")), RouteBlocked},
		"a wrong resolver":        {app("shop", rulePrefix+"shop.tls.certresolver", "le"), RouteBlocked},
		"labels Traefik lacks":    {app("shop", networkLabel, "-"), ""},
		"a state left open":       {with(app("shop"), ports(80, 443)), ""},
	} {
		r := collect(proxy, tc.app)
		if got := r.Route("shop.example.org"); got.State != tc.want || tc.want != "" && !strings.Contains(got.Text(), "shop/web") {
			t.Errorf("%s: %+v, labels %+v", name, got, r.Found)
		}
		if got := r.NewRoute("shop.example.org"); got.State != tc.want {
			t.Errorf("%s: a new route: %+v", name, got)
		}
		if got := r.Route("free.example.org"); got.State != "" {
			t.Errorf("%s: another route: %+v", name, got)
		}
	}
	if got := (Result{}).Route("shop.example.org"); got.State != "" {
		t.Errorf("without a proxy: %+v", got)
	}
}

func TestDomainsThatOnlyLabelsLeadTo(t *testing.T) {
	useProxy(t, "on")
	r := collect(proxyContainer(routes.NetworkName("one"), routes.NetworkName("two"), routes.NetworkName("three"), routes.NetworkName("four")), app("one"), app("two"),
		with(app("three"), ports(80, 443)), app("four", enableLabel, "-"), app("five", networkLabel, "-"))
	active, open := r.OnlyInLabels([]routes.Route{hostRoute("two.example.org")})
	if !slices.Equal(active, []string{"one.example.org"}) || !slices.Equal(open, []string{"five.example.org", "three.example.org"}) {
		t.Errorf("%q %q", active, open)
	}
}

func TestEveryCodeHasATextForItsArguments(t *testing.T) {
	for _, c := range Codes() {
		args := slices.Repeat([]string{"x"}, strings.Count(texts[c], "%s"))
		if text := reason(c, args...).Text(); text == "" || strings.Contains(text, "%!") {
			t.Errorf("%s: %q", c, text)
		}
	}
	long := reason(MiddlewareUnknown, strings.Repeat("a", 500)+"\x1b[31m")
	if len([]rune(long.Args[0])) > maxArgRunes || strings.ContainsRune(reason(MiddlewareUnknown, "a\x1b").Args[0], '\x1b') {
		t.Errorf("%q", long.Args[0])
	}
}
