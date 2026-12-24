package routefound

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

const rulePrefix = "traefik.http.routers."

func write(t *testing.T, content string, path ...string) string {
	t.Helper()
	file := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	return file
}

// useProxy installs the Traefik of the recipe with the setting for labels and the routes in a folder of the test.
func useProxy(t *testing.T, labels string, list ...routes.Route) {
	t.Helper()
	old := recipe.StackRoot
	recipe.StackRoot = t.TempDir()
	t.Cleanup(func() { recipe.StackRoot = old })
	rec, _ := recipes.Default().Get(recipe.TraefikRecipeName)
	files, err := rec.Files("apt", map[string]string{"acme-email": "", recipe.StackLabels: labels})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		write(t, string(f.Content), recipe.StackDir(recipe.TraefikRecipeName), filepath.Base(f.Path))
	}
	if _, err := routes.TraefikBesideLabels.Sync(filepath.Join(recipe.StackDir(recipe.TraefikRecipeName), "dynamic"), routes.List{Routes: list}, routes.ProxyGateway); err != nil {
		t.Fatal(err)
	}
}

func proxyContainer(networks ...string) control.ContainerDetail {
	d := control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: "traefik-traefik-1", Image: "traefik:3.8.1", UptimeSeconds: 60},
		Kind: control.ContainerKindOwn, Project: "traefik", Engine: control.EngineSystem,
		Mounts: []control.ContainerMount{{Source: routes.LabelsSocketDir, Destination: routes.LabelsSocketDir}},
		Labels: map[string]string{projectLabel: "traefik", serviceLabel: "traefik",
			"com.docker.compose.project.working_dir": recipe.StackDir(recipe.TraefikRecipeName)}}
	for _, n := range append([]string{"traefik_default"}, networks...) {
		d.Networks = append(d.Networks, control.ContainerNetwork{Name: n})
	}
	return d
}

// app is a container of the stack as qhost rolls it out, with one port and the labels given as key, value.
func app(stack string, labels ...string) control.ContainerDetail {
	d := control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: stack + "-web-1", Image: "example/web:1"}, Project: stack, Engine: control.EngineSystem,
		Ports:    []control.ContainerPort{{PrivatePort: 8080}},
		Networks: []control.ContainerNetwork{{Name: stack + "_default"}, {Name: routes.NetworkName(stack)}},
		Labels: map[string]string{projectLabel: stack, serviceLabel: "web", enableLabel: "true", networkLabel: routes.NetworkName(stack),
			rulePrefix + stack + ".rule": "Host(`" + stack + ".example.org`)"}}
	for i := 0; i+1 < len(labels); i += 2 {
		if labels[i+1] == "-" {
			delete(d.Labels, labels[i])
			continue
		}
		d.Labels[labels[i]] = labels[i+1]
	}
	return d
}

func with(d control.ContainerDetail, change func(*control.ContainerDetail)) control.ContainerDetail {
	change(&d)
	return d
}

func collect(details ...control.ContainerDetail) Result {
	f := fake{details: map[string]control.ContainerDetail{}}
	for _, d := range details {
		f.groups = append(f.groups, control.ContainerGroup{Engine: d.Engine, Containers: []control.ContainerSummary{{Name: d.Name, EngineState: "running"}}})
		f.details[d.Name] = d
	}
	return Collect(context.Background(), f)
}

func statusOf(t *testing.T, r Result, stack string) Status {
	t.Helper()
	i := slices.IndexFunc(r.Found, func(f Found) bool { return f.Stack == stack })
	if i < 0 {
		t.Fatalf("no labels of %s: %+v", stack, r.Found)
	}
	return r.Found[i].Status
}

func codes(reasons []Reason) string {
	var out []string
	for _, r := range reasons {
		out = append(out, string(r.Code))
	}
	return strings.Join(out, " ")
}

func TestStatusAtTheTraefikOfQhost(t *testing.T) {
	useProxy(t, "on")
	shop := rulePrefix + "shop."
	for name, tc := range map[string]struct {
		app   control.ContainerDetail
		state State
		codes string
	}{
		"served":                  {app("shop"), StateActive, ""},
		"both entry points":       {app("shop", shop+"entrypoints", "web, websecure", shop+"tls.certresolver", "letsencrypt"), StateActive, ""},
		"a port named":            {with(app("shop", "traefik.http.services.shop.loadbalancer.server.port", "80"), ports(80, 443)), StateActive, ""},
		"paths and names":         {app("shop", shop+"rule", "(Host(`a.example.org`) || Host(`b.example.org`)) && !PathPrefix(`/admin`)"), StateActive, ""},
		"checked middleware":      {app("shop", shop+"middlewares", "strip", "traefik.http.middlewares.strip.stripprefix.prefixes", "/x"), StateActive, ""},
		"no enable":               {app("shop", enableLabel, "-"), StateInactive, "enable-missing"},
		"enable off":              {app("shop", enableLabel, "false"), StateInactive, "disabled"},
		"enable in capitals":      {app("shop", enableLabel, "True"), StateInactive, "enable-value"},
		"before the rollout":      {app("shop", networkLabel, "-"), StateInactive, "not-rolled-out"},
		"network of the user":     {with(app("shop", networkLabel, "edge"), networks("edge")), StateInactive, "no-network"},
		"network of the host":     {with(app("shop", networkLabel, "-"), networks("host")), StateInactive, "no-network"},
		"network of another":      {with(app("shop", networkLabel, "-"), networks()), StateUnknown, "network-unchecked"},
		"one of several networks": {with(app("shop", networkLabel, "gone"), networks("traefik_default", "edge")), StateUnknown, "network-ambiguous"},
		"no port":                 {with(app("shop"), ports()), StateInactive, "port-missing"},
		"several ports":           {with(app("shop"), ports(443, 80)), StateUnknown, "port-ambiguous"},
		"unknown entry point":     {app("shop", shop+"entrypoints", "https"), StateInactive, "entrypoint-unknown"},
		"only the redirect":       {app("shop", shop+"entrypoints", "web"), StateInactive, "entrypoint-redirects"},
		"unknown resolver":        {app("shop", shop+"tls.certresolver", "le"), StateInactive, "resolver-unknown"},
		"unhealthy":               {with(app("shop"), func(d *control.ContainerDetail) { d.Health = "starting" }), StateInactive, "unhealthy"},
		"rootless":                {with(app("shop"), func(d *control.ContainerDetail) { d.Engine = "rootless:demo" }), StateInactive, "rootless"},
		"no rule":                 {app("shop", shop+"rule", "-"), StateInactive, "no-rule"},
		"broken rule":             {app("shop", shop+"rule", "Host(`a.example.org`"), StateInactive, "rule-invalid"},
		"rule of version 2":       {app("shop", shop+"rule", "Host(`a.example.org`, `b.example.org`)"), StateInactive, "rule-invalid"},
		"no single domain":        {app("shop", shop+"rule", "HostRegexp(`.+`)"), StateUnknown, "no-domain"},
		"masked rule":             {app("shop", shop+"rule", "Host(`[redacted]`)"), StateUnknown, "rule-unchecked"},
		"masked entry point":      {app("shop", shop+"entrypoints", "[redacted]"), StateUnknown, "label-unchecked"},
		"broken priority":         {app("shop", shop+"priority", "high"), StateInactive, "label-invalid"},
		"unknown label":           {app("shop", shop+"entrypoint", "websecure"), StateUnknown, "label-unchecked"},
		"unknown service":         {app("shop", shop+"service", "gone"), StateInactive, "service-unknown"},
		"service elsewhere":       {app("shop", shop+"service", "x@file"), StateUnknown, "service-unchecked"},
		"two services": {app("shop", "traefik.http.services.a.loadbalancer.server.port", "80", "traefik.http.services.b.loadbalancer.server.port", "81"),
			StateInactive, "service-ambiguous"},
		"missing middleware":   {app("shop", shop+"middlewares", "gone"), StateInactive, "middleware-unknown"},
		"unchecked middleware": {app("shop", shop+"middlewares", "auth", "traefik.http.middlewares.auth.forwardauth.address", "http://x"), StateUnknown, "middleware-unchecked"},
		"tcp":                  {app("shop", shop+"rule", "-", "traefik.tcp.routers.x.rule", "HostSNI(`*`)"), StateUnknown, "not-http"},
		"two problems":         {app("shop", shop+"entrypoints", "https", shop+"service", "gone"), StateInactive, "service-unknown entrypoint-unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			s := statusOf(t, collect(proxyContainer(routes.NetworkName("shop")), tc.app), "shop")
			if s.State != tc.state || codes(s.Reasons) != tc.codes || !s.Own {
				t.Errorf("%s %q, want %s %q", s.State, codes(s.Reasons), tc.state, tc.codes)
			}
		})
	}
}

func ports(numbers ...int) func(*control.ContainerDetail) {
	return func(d *control.ContainerDetail) {
		d.Ports = nil
		for _, n := range numbers {
			d.Ports = append(d.Ports, control.ContainerPort{PrivatePort: n})
		}
	}
}

func networks(names ...string) func(*control.ContainerDetail) {
	return func(d *control.ContainerDetail) {
		d.Networks = nil
		for _, n := range names {
			d.Networks = append(d.Networks, control.ContainerNetwork{Name: n})
		}
	}
}

func TestHintsLeaveTheRouteActive(t *testing.T) {
	useProxy(t, "on")
	s := statusOf(t, collect(proxyContainer(routes.NetworkName("shop")), app("shop", rulePrefix+"shop.tls", "true", rulePrefix+"shop.entrypoints", "websecure,extra")), "shop")
	if s.State != StateActive || codes(s.Hints) != "no-certificate entrypoint-partly" {
		t.Errorf("%+v", s)
	}
}

func TestStateOfTheProxyDecidesForAllLabels(t *testing.T) {
	proxy := func() control.ContainerDetail { return proxyContainer(routes.NetworkName("shop")) }
	check := func(name string, want Code, state State, details ...control.ContainerDetail) {
		t.Helper()
		if s := statusOf(t, collect(append(details, app("shop"))...), "shop"); s.State != state || codes(s.Reasons) != string(want) {
			t.Errorf("%s: %+v", name, s)
		}
	}
	useProxy(t, "off")
	check("labels off", LabelsOff, StateInactive, proxy())
	useProxy(t, "on")
	check("not running", ProxyDown, StateInactive)
	check("not rolled out", ProxyOutdated, StateInactive, with(proxy(), func(d *control.ContainerDetail) { d.Mounts = nil }))
	write(t, "http:\n  routers: {x: {rule: '{{ .X }}'}}\n", recipe.StackDir("traefik"), "dynamic", "own.yml")
	check("a file of routes that is not read", OtherRoutes, StateUnknown, proxy())
	useProxy(t, "on")
	now := time.Now()
	if err := os.Chtimes(filepath.Join(recipe.StackDir("traefik"), "traefik.yml"), now, now); err != nil {
		t.Fatal(err)
	}
	check("changed after the start", ProxyStale, StateUnknown, proxy())
	useProxy(t, "on")
	tcp := app("raw", rulePrefix+"raw.rule", "-", "traefik.tcp.routers.x.rule", "HostSNI(`*`)")
	check("a router for TCP", OtherRoutes, StateUnknown, proxy(), tcp)
	recipe.StackRoot = t.TempDir()
	check("none", NoProxy, StateUnknown)
	write(t, "services: {}\n", recipe.StackDir("caddy"), "compose.yaml")
	check("Caddy", CaddyProxy, StateInactive)
}

func TestAnUnreadContainerLeavesTheStateOpen(t *testing.T) {
	useProxy(t, "on")
	f := fake{groups: []control.ContainerGroup{{Engine: control.EngineSystem, Containers: []control.ContainerSummary{{Name: "p", EngineState: "running"},
		{Name: "a", EngineState: "running"}, {Name: "x", EngineState: "running"}}}},
		details: map[string]control.ContainerDetail{"p": proxyContainer(routes.NetworkName("shop")), "a": app("shop")}, detailsErr: map[string]error{"x": errors.New("gone")}}
	if s := statusOf(t, Collect(context.Background(), f), "shop"); s.State != StateUnknown || codes(s.Reasons) != string(Unread) {
		t.Errorf("%+v", s)
	}
}

func TestLabelsOfAComposeFileAreComparedWithTheContainers(t *testing.T) {
	useProxy(t, "on")
	root := t.TempDir()
	compose := func(labels ...string) string {
		return "services:\n  web:\n    image: example/web:1\n    labels:\n      - traefik.enable=true\n      - " + strings.Join(labels, "\n      - ") + "\n"
	}
	write(t, compose("traefik.http.routers.shop.rule=Host(`new.example.org`)"), root, "shop", "compose.yaml")
	write(t, compose("traefik.http.routers.down.rule=Host(`down.example.org`)"), root, "down", "compose.yaml")
	write(t, compose("traefik.http.routers.blog.rule=Host(`${NAME}.example.org`)", "traefik.http.routers.blog.priority=7"), root, "blog", "compose.yaml")
	f := fake{stacks: []control.StacksResult{{Dir: root, Stacks: []control.StackInfo{{Name: "shop", Folder: "shop"}, {Name: "down", Folder: "down"}, {Name: "blog", Folder: "blog"}}}},
		groups:  []control.ContainerGroup{{Containers: []control.ContainerSummary{{Name: "p", EngineState: "running"}, {Name: "s", EngineState: "running"}, {Name: "b", EngineState: "running"}}}},
		details: map[string]control.ContainerDetail{"p": proxyContainer(routes.NetworkName("shop"), routes.NetworkName("blog")), "s": app("shop"), "b": app("blog")}}
	var got []string
	for _, f := range Collect(context.Background(), f).Found {
		got = append(got, f.Rule+" "+string(f.Status.State)+" "+codes(f.Status.Reasons)+codes(f.Status.Hints))
	}
	want := []string{"Host(`blog.example.org`) active labels-changed", "Host(`down.example.org`) inactive not-running",
		"Host(`new.example.org`) inactive not-rolled-out", "Host(`shop.example.org`) active "}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
