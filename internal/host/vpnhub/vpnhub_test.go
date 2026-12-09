package vpnhub

import (
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

func TestParseSettings(t *testing.T) {
	s, err := ParseSettings(" VPN.Example.org. ", "", "")
	if err != nil || s.DNSName != "vpn.example.org" || s.Network.String() != DefaultNetwork || s.Port != DefaultPort {
		t.Fatalf("defaults: %+v %v", s, err)
	}
	if got := s.HubAddress().String(); got != "10.99.0.1/24" {
		t.Errorf("hub address %s", got)
	}
	bad := [][3]string{
		{"", "", ""}, {"vpn", "", ""}, {"203.0.113.7", "", ""}, {"-a.example.org", "", ""}, {"a_b.example.org", "", ""},
		{"vpn.example.org", "8.8.8.0/24", ""}, {"vpn.example.org", "10.0.0.5/24", ""}, {"vpn.example.org", "10.0.0.0/8", ""},
		{"vpn.example.org", "10.0.0.0/30", ""}, {"vpn.example.org", "fd00::/64", ""}, {"vpn.example.org", "", "0"},
		{"vpn.example.org", "", "70000"}, {"vpn.example.org", "", "051820"}, {"vpn.example.org", "", "x"},
	}
	for _, b := range bad {
		if _, err := ParseSettings(b[0], b[1], b[2]); err == nil {
			t.Errorf("%q accepted", b)
		}
	}
}

func TestConfigHoldsTheGivenKeyOnly(t *testing.T) {
	s, _ := ParseSettings("vpn.example.org", "192.168.77.0/24", "51999")
	got := string(s.Config("KEY-GIVEN-AT-RUNTIME"))
	for _, want := range []string{"Address = 192.168.77.1/24", "ListenPort = 51999", "PrivateKey = KEY-GIVEN-AT-RUNTIME"} {
		if !strings.Contains(got, want) {
			t.Errorf("config lacks %q:\n%s", want, got)
		}
	}
}

// route lines as the kernel prints them: 0x0000A8C0 is 192.168.0.0, 0x00FFFFFF is /24.
const routeFile = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
	"eth0\t00000000\t0100A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
	"eth0\t0000A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n" +
	"docker0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n"

func TestReadRoutesAndOverlap(t *testing.T) {
	routes, err := ReadRoutes(fstest.MapFS{"proc/net/route": {Data: []byte(routeFile)}})
	if err != nil || len(routes) != 2 || routes[0].String() != "192.168.0.0/24" || routes[1].String() != "172.17.0.0/16" {
		t.Fatalf("routes %v %v", routes, err)
	}
	for network, overlaps := range map[string]bool{"192.168.0.0/24": true, "192.168.0.0/16": true, "172.17.4.0/24": true, "10.99.0.0/24": false, "192.168.1.0/24": false} {
		err := CheckOverlap(netip.MustParsePrefix(network), routes)
		if (err != nil) != overlaps {
			t.Errorf("%s: overlap=%v err=%v", network, overlaps, err)
		}
	}
}

func TestStateRoundTripAndRefusals(t *testing.T) {
	s, _ := ParseSettings("vpn.example.org", "", "")
	hub := NewHub(s)
	data, err := State{Hub: &hub}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "key") {
		t.Errorf("state mentions a key:\n%s", data)
	}
	back, err := ParseState(data)
	if err != nil || back.Hub == nil || *back.Hub != hub || back.Format != Format {
		t.Fatalf("round trip %+v %v", back, err)
	}
	if st, err := ParseState(nil); err != nil || st.Hub != nil {
		t.Errorf("empty: %+v %v", st, err)
	}
	if _, err := ParseState([]byte(`{"format":2,"hub":{}}`)); !formatnum.Is(err) {
		t.Errorf("newer format: %v", err)
	}
	if _, err := ParseState([]byte(`{"hub":{}}`)); !formatnum.Is(err) {
		t.Errorf("no format: %v", err)
	}
	for _, bad := range []string{
		`{"format":1,"extra":1}`,
		`{"format":1,"hub":{"interface":"qhost0","dns_name":"vpn","network":"10.99.0.0/24","address":"10.99.0.1","port":1}}`,
		`{"format":1,"hub":{"interface":"eth0","dns_name":"vpn.example.org","network":"10.99.0.0/24","address":"10.99.0.1","port":1}}`,
	} {
		if _, err := ParseState([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
