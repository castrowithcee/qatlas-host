package routefound

import (
	"regexp"
	"slices"
	"strings"
)

var (
	hostMatcher = regexp.MustCompile(`Host(?:SNI)?\(([^)]*)\)`)
	quoted      = regexp.MustCompile("[`\"']([^`\"']+)[`\"']")
)

// containerRule begins the Rule of a Found of CaddyContainer.
const containerRule = "image "

// Domains are the domains the labels name, in lower case: those of the Host matchers of a Traefik rule, or the
// addresses of a Caddy site. A service that traefik.enable turns off names none.
func (f Found) Domains() []string {
	var out []string
	switch {
	case f.Unnamed() || strings.EqualFold(f.Enable, "false"):
	case f.Proxy == ProxyCaddy:
		for _, a := range strings.FieldsFunc(f.Rule, func(r rune) bool { return r == ' ' || r == ',' }) {
			if _, rest, ok := strings.Cut(a, "://"); ok {
				a = rest
			}
			a, _, _ = strings.Cut(a, "/")
			a, _, _ = strings.Cut(a, ":")
			out = append(out, a)
		}
	default:
		for _, m := range hostMatcher.FindAllStringSubmatch(f.Rule, -1) {
			for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
				out = append(out, q[1])
			}
		}
	}
	for i, d := range out {
		out[i] = strings.ToLower(d)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Unnamed tells whether f is a Caddy whose Caddyfile holds its domains, which nobody reads here.
func (f Found) Unnamed() bool {
	return f.Proxy == ProxyCaddy && strings.HasPrefix(f.Rule, containerRule)
}
