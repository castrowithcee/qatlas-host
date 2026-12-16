package routefound

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestDomainsOfLabels(t *testing.T) {
	for name, tc := range map[string]struct {
		f    Found
		want []string
	}{
		"hosts":      {Found{Rule: "(Host(`App.example.org`, `b.example.org`) || Host(\"c.example.org\")) && PathPrefix(`/api`)"}, []string{"app.example.org", "b.example.org", "c.example.org"}},
		"no host":    {Found{Rule: "PathPrefix(`/api`)"}, nil},
		"turned off": {Found{Rule: "Host(`a.example.org`)", Enable: "false"}, nil},
		"caddy":      {Found{Proxy: ProxyCaddy, Router: "caddy", Rule: "https://a.example.org:8443, b.example.org/x"}, []string{"a.example.org", "b.example.org"}},
		"a Caddy":    {*CaddyContainer(control.ContainerDetail{ContainerSummary: control.ContainerSummary{Image: "caddy:2"}}), nil},
	} {
		if got := tc.f.Domains(); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if !CaddyContainer(control.ContainerDetail{ContainerSummary: control.ContainerSummary{Image: "caddy:2"}}).Unnamed() || (Found{Proxy: ProxyCaddy, Rule: "a.example.org"}).Unnamed() {
		t.Error("a Caddy without labels is not told apart")
	}
}
