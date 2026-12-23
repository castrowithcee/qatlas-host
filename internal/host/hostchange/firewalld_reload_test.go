package hostchange

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

type portSpan struct {
	low, high int
	proto     string
}

func readPortSpan(entry string) portSpan {
	ports, proto, _ := strings.Cut(entry, "/")
	s := portSpan{proto: proto}
	if n, _ := fmt.Sscanf(ports, "%d-%d", &s.low, &s.high); n == 1 {
		s.high = s.low
	}
	return s
}

func (s portSpan) String() string {
	if s.low == s.high {
		return fmt.Sprintf("%d/%s", s.low, s.proto)
	}
	return fmt.Sprintf("%d-%d/%s", s.low, s.high, s.proto)
}

// withPortSpan adds a port or range as firewalld does: one that a range contains is passed over, and one that touches
// others is joined with them.
func withPortSpan(entries []string, value string) []string {
	add := readPortSpan(value)
	var out []string
	for _, e := range entries {
		s := readPortSpan(e)
		switch {
		case s.proto == add.proto && s.low <= add.low && s.high >= add.high:
			return entries
		case s.proto != add.proto || s.high+1 < add.low || s.low > add.high+1:
			out = append(out, e)
		default:
			add.low, add.high = min(add.low, s.low), max(add.high, s.high)
		}
	}
	return append(out, add.String())
}

// withoutPortSpan removes a port or range as firewalld does: a range around it splits.
func withoutPortSpan(entries []string, value string) []string {
	gone := readPortSpan(value)
	var out []string
	for _, e := range entries {
		s := readPortSpan(e)
		if s.proto != gone.proto || s.high < gone.low || s.low > gone.high {
			out = append(out, e)
			continue
		}
		if s.low < gone.low {
			out = append(out, portSpan{s.low, gone.low - 1, s.proto}.String())
		}
		if s.high > gone.high {
			out = append(out, portSpan{gone.high + 1, s.high, s.proto}.String())
		}
	}
	return out
}

func TestReloadFirewalldKeepsThePortsOfTheRunningFirewall(t *testing.T) {
	for name, c := range map[string]struct{ running, permanent []string }{
		"range running, port permanent": {[]string{"2000-3000"}, []string{"2222"}},
		"port running, range permanent": {[]string{"2222"}, []string{"2000-3000"}},
		"ranges overlap":                {[]string{"2000-2500"}, []string{"2222-3000"}},
		"range in both, port permanent": {[]string{"2000-3000"}, []string{"2000-3000", "2222"}},
		"port in both, range permanent": {[]string{"2222"}, []string{"2222", "2000-3000"}},
	} {
		for _, proto := range []string{"tcp", "udp"} {
			for _, list := range []string{"ports", "source-ports"} {
				t.Run(name+" "+proto+" "+list, func(t *testing.T) {
					_, f, _ := newVPNFirewalldFixture(t)
					want := map[string][]string{}
					for layer, ports := range map[string][]string{layerRuntime: c.running, layerPermanent: c.permanent} {
						entries := []string{"8443/tcp"}
						for _, p := range ports {
							entries = append(entries, p+"/"+proto)
						}
						f.layers[layer].objects["--zone=public"][list] = entries
						want[layer] = slices.Sorted(slices.Values(entries))
					}
					if err := reloadFirewalld(t.Context(), vpnFirewalldEnv()); err != nil {
						t.Fatal(err)
					}
					for layer := range want {
						if got := slices.Sorted(slices.Values(f.layers[layer].objects["--zone=public"][list])); !slices.Equal(got, want[layer]) {
							t.Errorf("%s configuration: %v, want %v", layer, got, want[layer])
						}
					}
				})
			}
		}
	}
}
