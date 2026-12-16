package routefound

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ProxyCaddy is the Proxy of a Found that describes Caddy; the Found of Traefik labels leaves Proxy empty.
const ProxyCaddy = "Caddy"

// siteLabel is a label of the caddy-docker-proxy image: caddy, caddy_1, ... hold the address of a site.
var siteLabel = regexp.MustCompile(`^caddy(_[0-9]+)?$`)

// ParseCaddy turns the site labels of one service into one Found each, sorted by label. Other labels give none.
func ParseCaddy(labels map[string]string) []Found {
	var out []Found
	for k, v := range labels {
		if siteLabel.MatchString(k) {
			out = append(out, Found{Proxy: ProxyCaddy, Router: k, Rule: v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Router < out[j].Router })
	return out
}

// isCaddyImage says the image reference is the official image or one of the same name from another registry. The
// image of caddy-docker-proxy has another name and is found by its labels.
func isCaddyImage(ref string) bool {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	return ref == "caddy" || strings.HasSuffix(ref, "/caddy")
}

// CaddyContainer describes a running Caddy that qhost did not set up: where it reads its Caddyfile from, as far as
// the container shows it, and the ports it publishes. It is nil for another container and for the Caddy stack of
// qhost, which is a container of the deploy service named after the recipe.
func CaddyContainer(d control.ContainerDetail) *Found {
	if !isCaddyImage(d.Image) || (d.Kind == control.ContainerKindOwn && d.Project == recipe.CaddyRecipeName) {
		return nil
	}
	var parts []string
	for _, m := range d.Mounts {
		if m.Destination == "/etc/caddy/Caddyfile" || m.Destination == "/etc/caddy" {
			src := m.Source
			if src == "" {
				src = "volume " + m.Name
			}
			parts = append(parts, fmt.Sprintf("%s from %s", m.Destination, src))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "default Caddyfile of the image")
	}
	var ports []string
	for _, p := range d.Ports {
		if p.PublicPort != 0 {
			ports = append(ports, fmt.Sprint(p.PublicPort))
		}
	}
	if len(ports) > 0 {
		parts = append(parts, "published ports "+strings.Join(ports, ", "))
	}
	return &Found{Proxy: ProxyCaddy, Router: "caddy", Rule: containerRule + d.Image + ", " + strings.Join(parts, ", ")}
}
