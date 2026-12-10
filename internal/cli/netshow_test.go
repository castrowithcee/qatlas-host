package cli

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
)

type netDNS map[string][]netip.Addr

func (d netDNS) LookupNetIP(_ context.Context, network, host string) ([]netip.Addr, error) {
	if a, ok := d[network+" "+host]; ok {
		return a, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

// useNetFixture replaces the sources of 'network show' by an invented host with no network access.
func useNetFixture(t *testing.T, state string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "network.json")
	if state != "" {
		if err := os.WriteFile(path, []byte(state), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	old, oldEnv := netSources, hostEnv
	t.Cleanup(func() { netSources, hostEnv = old, oldEnv })
	// The command is for administrators; the test stands in for one, whoever runs it.
	hostEnv.euid = func() int { return 1000 }
	hostEnv.admin = func(int) (bool, error) { return true, nil }
	netSources = func() netshow.Sources {
		return netshow.Sources{
			StatePath: path,
			Interfaces: func() ([]netshow.Interface, error) {
				return []netshow.Interface{{Name: "eth0", Up: true, Addrs: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24"), netip.MustParsePrefix("2001:db8::10/64")}}}, nil
			},
			Routes: func() ([]netshow.Route, error) {
				return []netshow.Route{{Dest: netip.MustParsePrefix("0.0.0.0/0"), Gateway: netip.MustParseAddr("192.0.2.1"), Iface: "eth0", Default: true}}, nil
			},
			RouteDomains: func() ([]string, error) { return []string{"app.example.org"}, nil },
			Fetch:        func(context.Context, string) ([]byte, error) { return nil, errors.New("no network in tests") },
			Resolver:     netDNS{"ip4 app.example.org": {netip.MustParseAddr("192.0.2.10")}, "ip4 away.example.org": {netip.MustParseAddr("192.0.2.99")}},
			Probe: func(context.Context, string) (netshow.CertInfo, error) {
				return netshow.CertInfo{NotAfter: time.Now().Add(90 * 24 * time.Hour), ForName: true}, nil
			},
			Now: time.Now,
		}
	}
}

func TestNetworkShowJSON(t *testing.T) {
	useNetFixture(t, `{"format":1,"domains":["away.example.org"]}`)
	code, out, errOut := run(t, "network", "show", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	m := decode(t, out)
	if m["public_lookup"] != false || !strings.Contains(m["public_address"].(string), "not asked") {
		t.Errorf("public: %v", m)
	}
	domains := m["domains"].([]any)
	if len(domains) != 2 || domains[0].(map[string]any)["dns"] != "here" || domains[1].(map[string]any)["dns"] != "elsewhere" {
		t.Errorf("domains: %v", domains)
	}
	if notes := m["notes"].([]any); len(notes) != 1 || !strings.Contains(notes[0].(string), "away.example.org") {
		t.Errorf("notes: %v", notes)
	}
	if ifs := m["interfaces"].([]any); len(ifs) != 1 {
		t.Errorf("interfaces: %v", ifs)
	}
}

func TestNetworkShowTable(t *testing.T) {
	useNetFixture(t, "")
	code, out, _ := run(t, "network", "show")
	if code != 0 || !strings.Contains(out, "eth0 (up)") || !strings.Contains(out, "app.example.org") || !strings.Contains(out, "DNS here 192.0.2.10") {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestNetworkChangesPreviewAndRun(t *testing.T) {
	f := newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionNetworkDomainAdd, hostchange.ActionNetworkDomainRemove, hostchange.ActionNetworkPublic} {
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo " + id + " " + strings.Join(args, " ") + ".", NotReversible: "demo",
				Commands: []hostchange.Command{{Argv: []string{"demo-" + id}}}}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	if code, _, errOut := run(t, "network", "domain", "add", "blog.example.org"); code != 2 || !strings.Contains(errOut, "network.domain-add blog.example.org") || len(f.w.calls) != 0 {
		t.Fatalf("preview: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	if code, _, _ := run(t, "network", "domain", "remove", "blog.example.org", "--confirm"); code != 0 || len(f.w.calls) != 1 {
		t.Fatalf("remove: code %d, ran %v", code, f.w.calls)
	}
	if code, _, errOut := run(t, "network", "public", "on", "--service", "https://ip.example.com", "--confirm"); code != 0 || len(f.w.calls) != 2 {
		t.Fatalf("public: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	if code, _, _ := run(t, "network", "public", "maybe", "--confirm"); code == 0 {
		t.Error("public accepted maybe")
	}
}
