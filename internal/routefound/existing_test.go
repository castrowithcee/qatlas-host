package routefound

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// existing is a Traefik that qhost did not install, started with the arguments.
func existing(args ...string) control.ContainerDetail {
	return control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: "edge", Image: "traefik:v3.2", UptimeSeconds: 60}, Engine: control.EngineSystem, Project: "edge",
		Networks: []control.ContainerNetwork{{Name: "edge"}}, Traefik: &control.TraefikCommand{Args: args},
		Mounts: []control.ContainerMount{{Source: "/var/run/docker.sock", Destination: "/var/run/docker.sock"}},
		Labels: map[string]string{projectLabel: "edge", serviceLabel: "traefik"}}
}

func noProxyOfQhost(t *testing.T) {
	old := recipe.StackRoot
	recipe.StackRoot = t.TempDir()
	t.Cleanup(func() { recipe.StackRoot = old })
}

func TestStatusAtAnExistingTraefik(t *testing.T) {
	noProxyOfQhost(t)
	args := []string{"providers.docker=true", "providers.docker.exposedbydefault=false", "entrypoints.web.address=:80", "entryPoints.websecure.address=:443",
		"entrypoints.websecure.http.tls.certresolver=le", "certificatesresolvers.le.acme.email", "api.dashboard=true"}
	more := func(a ...string) control.ContainerDetail {
		return existing(append(append([]string{}, args...), a...)...)
	}
	secure := rulePrefix + "shop.entrypoints"
	for name, tc := range map[string]struct {
		proxy control.ContainerDetail
		set   []string
		state State
		codes string
	}{
		"served":                     {more(), []string{secure, "websecure"}, StateActive, ""},
		"plain HTTP":                 {more(), []string{secure, "web"}, StateActive, ""},
		"TLS at the port for HTTP":   {more(), []string{secure, "web", rulePrefix + "shop.tls", "true"}, StateInactive, "tls-mismatch"},
		"no TLS at that for HTTPS":   {existing("providers.docker=true", "entrypoints.websecure.address=:443"), nil, StateInactive, "tls-mismatch"},
		"unknown resolver":           {more(), []string{secure, "websecure", rulePrefix + "shop.tls.certresolver", "letsencrypt"}, StateInactive, "resolver-unknown"},
		"unknown entry point":        {more(), []string{secure, "https"}, StateInactive, "entrypoint-unknown"},
		"no shared network":          {more(), []string{networkLabel, "shop_default"}, StateInactive, "no-network-existing"},
		"exposed by default":         {existing("providers.docker=true", "entrypoints.web.address=:80"), []string{enableLabel, "-"}, StateActive, ""},
		"not exposed by default":     {more(), []string{enableLabel, "-"}, StateInactive, "enable-missing"},
		"no Docker provider":         {existing("entrypoints.web.address=:80"), nil, StateInactive, "proxy-ignores-labels"},
		"constraints":                {more("providers.docker.constraints"), []string{secure, "web"}, StateUnknown, "proxy-constraints"},
		"another provider":           {more("providers.redis.endpoints"), []string{secure, "web"}, StateUnknown, "other-routes"},
		"routes in a file inside":    {more("providers.file.filename=/routes.yml"), []string{secure, "web"}, StateUnknown, "other-routes"},
		"a remote engine":            {more("providers.docker.endpoint=tcp://docker.example.org:2376"), nil, StateUnknown, "proxy-unread"},
		"an endpoint kept to itself": {more("providers.docker.endpoint"), nil, StateUnknown, "proxy-unread"},
		"a proxy for the socket":     {more("providers.docker.endpoint=tcp://socket-proxy:2375"), []string{secure, "web"}, StateActive, ""},
		"no command known":           {with(existing(), func(d *control.ContainerDetail) { d.Traefik = nil }), nil, StateUnknown, "proxy-unread"},
		"network of the host":        {with(more(), networks("host")), []string{secure, "web"}, StateUnknown, "network-unchecked"},
		"variables": {with(existing(), func(d *control.ContainerDetail) { d.EnvNames = []string{"PATH", "TRAEFIK_ENTRYPOINTS_WEB_ADDRESS"} }), []string{secure, "web"},
			StateUnknown, "proxy-unread"},
		"variables without the entry point": {with(existing(), func(d *control.ContainerDetail) { d.EnvNames = []string{"TRAEFIK_ENTRYPOINTS_WEB_ADDRESS"} }),
			[]string{secure, "websecure"}, StateInactive, "entrypoint-unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			d := app("shop", append([]string{networkLabel, "edge"}, tc.set...)...)
			networks("shop_default", "edge")(&d)
			s := statusOf(t, collect(tc.proxy, d), "shop")
			if s.State != tc.state || codes(s.Reasons) != tc.codes || s.Own || s.Proxy != "edge" {
				t.Errorf("%+v, want %s %q", s, tc.state, tc.codes)
			}
		})
	}
}

func TestConfigurationFileOfAnExistingTraefik(t *testing.T) {
	noProxyOfQhost(t)
	dir := t.TempDir()
	write(t, "entryPoints:\n  web:\n    address: ':80'\nproviders:\n  docker: {}\n  file:\n    directory: /etc/traefik/routes\n", dir, "traefik.yml")
	write(t, "http:\n  middlewares:\n    strip:\n      stripPrefix:\n        prefixes: [/x]\n  routers:\n    admin:\n      rule: Host(`a.example.org`)\n      priority: 500\n      service: x\n", dir, "routes", "a.yml")
	d := existing()
	d.Mounts = append(d.Mounts, control.ContainerMount{Source: dir, Destination: "/etc/traefik"})
	labels := func(rule string) control.ContainerDetail {
		return with(app("shop", networkLabel, "edge", rulePrefix+"shop.rule", rule, rulePrefix+"shop.middlewares", "strip@file"), networks("edge"))
	}
	if s := statusOf(t, collect(d, labels("Host(`shop.example.org`)")), "shop"); s.State != StateActive {
		t.Errorf("%+v", s)
	}
	if s := statusOf(t, collect(d, labels("Host(`a.example.org`)")), "shop"); s.State != StateUnknown || codes(s.Reasons) != string(DomainShared) {
		t.Errorf("a route in a file: %+v", s)
	}
	if err := os.Rename(filepath.Join(dir, "traefik.yml"), filepath.Join(dir, "traefik.toml")); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(t, collect(d, labels("Host(`shop.example.org`)")), "shop"); s.State != StateUnknown || codes(s.Reasons) != string(ProxyUnread) {
		t.Errorf("TOML: %+v", s)
	}
}

func TestBothTraefiksAreAsked(t *testing.T) {
	useProxy(t, "on")
	d := with(app("shop", networkLabel, "edge"), networks("edge"))
	other := existing("providers.docker=true", "entrypoints.web.address=:8080")
	if s := statusOf(t, collect(other, proxyContainer(routes.NetworkName("shop")), d), "shop"); s.State != StateActive || s.Own || s.Proxy != "edge" {
		t.Errorf("%+v", s)
	}
}
