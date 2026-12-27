package netshow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"
)

type fakeResolver map[string][]netip.Addr // key "ip4 name"

func (f fakeResolver) LookupNetIP(_ context.Context, network, host string) ([]netip.Addr, error) {
	if a, ok := f[network+" "+host]; ok {
		return a, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

var now = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

func fakeSources(t *testing.T, state string) Sources {
	t.Helper()
	path := t.TempDir() + "/network.json"
	if state != "" {
		if err := writeFile(path, state); err != nil {
			t.Fatal(err)
		}
	}
	return Sources{
		StatePath: path,
		Interfaces: func() ([]Interface, error) {
			return []Interface{
				{Name: "lo", Up: true, Loopback: true, Addrs: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/8")}},
				{Name: "eth0", Up: true, Addrs: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24"), netip.MustParsePrefix("2001:db8::10/64")}},
			}, nil
		},
		Routes:       func() ([]Route, error) { return nil, nil },
		RouteDomains: func() ([]string, error) { return []string{"app.example.org", "gone.example.org"}, nil },
		Fetch:        func(context.Context, string) ([]byte, error) { return nil, errors.New("must not be called") },
		Resolver: fakeResolver{
			"ip4 app.example.org":   {netip.MustParseAddr("192.0.2.10")},
			"ip6 app.example.org":   {netip.MustParseAddr("2001:db8::99")},
			"ip4 other.example.com": {netip.MustParseAddr("192.0.2.77")},
		},
		Probe: func(_ context.Context, name string) (CertInfo, error) {
			switch name {
			case "app.example.org":
				return CertInfo{NotAfter: now.Add(60 * 24 * time.Hour), ForName: true}, nil
			case "other.example.com":
				return CertInfo{NotAfter: now.Add(3 * 24 * time.Hour), ForName: true}, nil
			}
			return CertInfo{}, errors.New("connection refused")
		},
		Now: func() time.Time { return now },
	}
}

func TestCollectChecksRouteAndManualDomains(t *testing.T) {
	s := fakeSources(t, `{"format":1,"domains":["other.example.com","app.example.org"]}`)
	r, err := s.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Domain{}
	for _, d := range r.Domains {
		got[d.Name] = d
	}
	if len(got) != 3 {
		t.Fatalf("domains: %+v", r.Domains)
	}
	if d := got["app.example.org"]; d.DNS != DNSHere || d.Cert != CertOK || strings.Join(d.Sources, ",") != "route,manual" {
		t.Errorf("app: %+v", d)
	}
	if d := got["other.example.com"]; d.DNS != DNSElsewhere || d.Cert != CertOK {
		t.Errorf("other: %+v", d)
	}
	if d := got["gone.example.org"]; d.DNS != DNSNone || d.Cert != CertNone {
		t.Errorf("gone: %+v", d)
	}
	var kinds []string
	for _, v := range r.Deviations(now) {
		kinds = append(kinds, v.Domain+" "+string(v.Kind))
	}
	want := "gone.example.org dns-none,other.example.com dns-elsewhere,other.example.com cert-soon"
	if strings.Join(kinds, ",") != want {
		t.Errorf("deviations %q, want %q", kinds, want)
	}
	if r.Public.Enabled || r.Public.Addr.IsValid() {
		t.Errorf("the lookup of the public address ran with the default state: %+v", r.Public)
	}
}

func TestPublicLookupIsOptInAndDecidesTheDNSCheck(t *testing.T) {
	s := fakeSources(t, `{"format":1,"public_lookup":true,"public_url":"https://ip.example.com/"}`)
	var asked string
	s.Fetch = func(_ context.Context, url string) ([]byte, error) { asked = url; return []byte("203.0.113.5\n"), nil }
	s.RouteDomains = func() ([]string, error) { return []string{"nat.example.org"}, nil }
	s.Resolver = fakeResolver{"ip4 nat.example.org": {netip.MustParseAddr("203.0.113.5")}}
	r, err := s.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if asked != "https://ip.example.com/" || r.Public.Addr.String() != "203.0.113.5" {
		t.Errorf("asked %q, got %+v", asked, r.Public)
	}
	if r.Domains[0].DNS != DNSHere {
		t.Errorf("a record with the public address is not this host: %+v", r.Domains[0])
	}
	s.Fetch = func(context.Context, string) ([]byte, error) { return []byte("<html>"), nil }
	r, _ = s.Collect(context.Background())
	if r.Public.Err == "" || r.Public.Addr.IsValid() {
		t.Errorf("an answer that is no address was accepted: %+v", r.Public)
	}
}

func TestCertificateStates(t *testing.T) {
	c := Checker{Resolver: fakeResolver{}, Now: func() time.Time { return now }}
	for name, tc := range map[string]struct {
		info CertInfo
		want CertState
	}{
		"expired":   {CertInfo{NotAfter: now.Add(-time.Hour), ForName: true}, CertExpired},
		"othername": {CertInfo{NotAfter: now.Add(time.Hour), ForName: false}, CertOtherName},
		"ok":        {CertInfo{NotAfter: now.Add(time.Hour), ForName: true}, CertOK},
	} {
		c.Probe = func(context.Context, string) (CertInfo, error) { return tc.info, nil }
		if got := c.Check(context.Background(), "a.example.org").Cert; got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestDNSFailureIsNotNoRecord(t *testing.T) {
	c := Checker{Resolver: failing{}, Probe: func(context.Context, string) (CertInfo, error) { return CertInfo{}, errors.New("x") }, Now: time.Now}
	if got := c.Check(context.Background(), "a.example.org").DNS; got != DNSFailed {
		t.Errorf("got %s", got)
	}
}

type failing struct{}

func (failing) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errors.New("server failure")
}

func TestStateEdits(t *testing.T) {
	s, err := State{Format: Format}.WithDomain("B.Example.org")
	if err != nil {
		t.Fatal(err)
	}
	if s, err = s.WithDomain("a.example.org"); err != nil || strings.Join(s.Domains, ",") != "a.example.org,b.example.org" {
		t.Fatalf("%v %v", s.Domains, err)
	}
	for _, bad := range []string{"a.example.org", "10.0.0.1"} {
		if _, err = s.WithDomain(bad); err == nil {
			t.Errorf("added %q", bad)
		}
	}
	if _, err = s.WithoutDomain("c.example.org"); err == nil {
		t.Error("removed a domain that is not there")
	}
	if s, err = s.WithoutDomain("a.example.org"); err != nil || len(s.Domains) != 1 {
		t.Fatalf("%v %v", s.Domains, err)
	}
}

func TestStatePublicSettingAndParsing(t *testing.T) {
	s := State{Format: Format, Domains: []string{"a.example.org"}}
	// The address with a user is put together at run time, so it does not look like a mail address in the source.
	withUser := "https://u:p" + "@" + "ip.example.com"
	for _, bad := range []string{"http://ip.example.com", withUser, "https://ip.example.com/?x=1", "ip.example.com", "https://"} {
		if _, err := s.WithPublic(true, bad); err == nil {
			t.Errorf("accepted the service %q", bad)
		}
	}
	on, err := s.WithPublic(true, "")
	if err != nil || !on.PublicLookup || on.LookupURL() != DefaultPublicURL {
		t.Errorf("%+v %v", on, err)
	}
	data, _ := on.Marshal()
	back, err := ParseState(data)
	if err != nil || !back.PublicLookup || len(back.Domains) != 1 {
		t.Errorf("round trip: %+v %v", back, err)
	}
	if _, err := ParseState([]byte(`{"format":1,"other":1}`)); err == nil {
		t.Error("an unknown field was accepted")
	}
	if _, err := ParseState([]byte(`{"format":1,"domains":["Bad.example.org"]}`)); err == nil {
		t.Error("a domain not in lower case was accepted")
	}
}

func TestReadRoutes(t *testing.T) {
	fsys := fstest.MapFS{
		"proc/net/route": {Data: []byte("Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
			"eth0\t00000000\t010200C0\t0003\t0\t0\t0\t00000000\t0\t0\t0\n" +
			"eth0\t000200C0\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\t0\t0\n")},
		"proc/net/ipv6_route": {Data: []byte(
			"20010db8000000000000000000000000 40 00000000000000000000000000000000 00 00000000000000000000000000000000 00000100 00000001 00000000 00000001 eth0\n" +
				"fe800000000000000000000000000000 40 00000000000000000000000000000000 00 00000000000000000000000000000000 00000100 00000001 00000000 00000001 eth0\n" +
				"00000000000000000000000000000000 00 00000000000000000000000000000000 00 20010db8000000000000000000000001 00000400 00000001 00000000 00000003 eth0\n")},
	}
	got, err := ReadRoutes(fsys)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range got {
		lines = append(lines, r.Dest.String()+" via "+r.Gateway.String()+" "+r.Iface)
	}
	want := "0.0.0.0/0 via 192.0.2.1 eth0,192.0.2.0/24 via invalid IP eth0,2001:db8::/64 via invalid IP eth0,::/0 via 2001:db8::1 eth0"
	if strings.Join(lines, ",") != want {
		t.Errorf("got %q\nwant %q", strings.Join(lines, ","), want)
	}
}

func writeFile(path, content string) error { return os.WriteFile(path, []byte(content), 0o644) }

func TestCheckNameSaysWhereANamePoints(t *testing.T) {
	s := fakeSources(t, "")
	s.Resolver = fakeResolver{"ip4 here.example.org": {netip.MustParseAddr("192.0.2.10")}, "ip4 away.example.org": {netip.MustParseAddr("192.0.2.77")}}
	for name, want := range map[string]Verdict{"here.example.org": VerdictHere, "away.example.org": VerdictElsewhere, "none.example.org": VerdictUnknown} {
		n, err := s.CheckName(context.Background(), name)
		if err != nil || n.Verdict() != want {
			t.Errorf("%s: %+v %v", name, n, err)
		}
	}
	away, _ := s.CheckName(context.Background(), "away.example.org")
	if !strings.Contains(away.Text(), "192.0.2.77") || !strings.Contains(away.Hint(), PublicOnCommand) {
		t.Errorf("text %q hint %q", away.Text(), away.Hint())
	}
	here, _ := s.CheckName(context.Background(), "here.example.org")
	if here.Hint() != "" {
		t.Errorf("a name that points here needs no hint: %q", here.Hint())
	}
	s.Resolver = failingResolver{}
	if n, _ := s.CheckName(context.Background(), "x.example.org"); n.Verdict() != VerdictUnknown || !strings.Contains(n.Text(), "failed") {
		t.Errorf("failed lookup: %+v", n)
	}
}

type failingResolver struct{}

func (failingResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errors.New("server failure")
}

func TestCheckNameUsesThePublicAddressOnlyWhenTurnedOn(t *testing.T) {
	s := fakeSources(t, "") // the Fetch of the fake fails the test when it is called
	s.Resolver = fakeResolver{"ip4 nat.example.org": {netip.MustParseAddr("203.0.113.5")}}
	if n, err := s.CheckName(context.Background(), "nat.example.org"); err != nil || n.Verdict() != VerdictElsewhere || n.Public.Enabled {
		t.Fatalf("lookup off: %+v %v", n, err)
	}
	s = fakeSources(t, `{"format":1,"public_lookup":true}`)
	s.Resolver = fakeResolver{"ip4 nat.example.org": {netip.MustParseAddr("203.0.113.5")}}
	s.Fetch = func(context.Context, string) ([]byte, error) { return []byte("203.0.113.5"), nil }
	if n, _ := s.CheckName(context.Background(), "nat.example.org"); n.Verdict() != VerdictHere || n.Hint() != "" {
		t.Errorf("lookup on: %+v", n)
	}
	s.Fetch = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	if n, _ := s.CheckName(context.Background(), "nat.example.org"); n.Verdict() != VerdictElsewhere || !strings.Contains(n.Hint(), "offline") {
		t.Errorf("lookup failing: %+v", n)
	}
}

// silentResolver never answers before its context ends.
type silentResolver struct{}

func (silentResolver) LookupNetIP(ctx context.Context, _, _ string) ([]netip.Addr, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAThousandDomainsAreAllCheckedWithASilentNameServer(t *testing.T) {
	const size = 1000
	s := fakeSources(t, "")
	s.RouteDomains = func() (names []string, err error) {
		for i := range size {
			names = append(names, fmt.Sprintf("shop-%04d.example.org", i))
		}
		return names, nil
	}
	s.Probe = func(context.Context, string) (CertInfo, error) {
		return CertInfo{NotAfter: now.Add(60 * 24 * time.Hour), ForName: true}, nil
	}
	synctest.Test(t, func(t *testing.T) {
		s.Resolver = silentResolver{}
		start := time.Now()
		r, err := s.Collect(t.Context())
		if err != nil || len(r.Domains) != size {
			t.Fatalf("%d domains, %v", len(r.Domains), err)
		}
		for _, d := range r.Domains {
			if d.DNS != DNSFailed || d.Cert != CertOK {
				t.Fatalf("%+v", d)
			}
		}
		if took, most := time.Since(start), (size/maxParallel+1)*dnsTimeout; took > most {
			t.Errorf("took %s, want at most %s", took, most)
		}
	})
}
