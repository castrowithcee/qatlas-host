package vpnhub

import (
	"strings"
	"testing"
)

func TestDeviceConfig(t *testing.T) {
	hub := Hub{Interface: Interface, DNSName: "vpn.example.org", Network: "10.99.0.0/24", Address: "10.99.0.1", Port: 51820, PublicKey: demoKey(0)}
	m := Member{Name: "phone", Address: "10.99.0.4", PublicKey: demoKey(1), Device: true}
	conf, err := DeviceConfig(hub, m, demoKey(2), "")
	want := "[Interface]\nAddress = 10.99.0.4/24\nPrivateKey = " + demoKey(2) + "\n\n[Peer]\nPublicKey = " + demoKey(0) +
		"\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.99.0.0/24\nPersistentKeepalive = 25\n"
	if err != nil || string(conf) != want {
		t.Fatalf("%v\n%s", err, conf)
	}
	m.Internet = true
	conf, _ = DeviceConfig(hub, m, "", "192.0.2.53")
	if !strings.Contains(string(conf), "AllowedIPs = 0.0.0.0/0\n") || strings.Contains(string(conf), "PrivateKey =") || !strings.Contains(string(conf), "\nDNS = 192.0.2.53\n") {
		t.Errorf("own key for the internet:\n%s", conf)
	}
	for _, bad := range []string{"dns.example.org", "192.0.2.053", "0.0.0.0", "192.0.2.53\nPostUp = x", "fe80::1%eth0"} {
		if _, err := DeviceConfig(hub, m, "", bad); err == nil {
			t.Errorf("DNS %q", bad)
		}
	}
	hub.PublicKey = ""
	if _, err := DeviceConfig(hub, m, "", ""); err == nil {
		t.Error("a configuration without the key of the hub")
	}
}

func TestStateOfDevices(t *testing.T) {
	head := `{"format":1,"hub":{"interface":"qhost0","dns_name":"vpn.example.org","network":"10.99.0.0/24","address":"10.99.0.1","port":51820},"members":[`
	device := `{"name":"phone","address":"10.99.0.2","public_key":"` + demoKey(1) + `","joined":"2030-01-01T00:00:00Z","device":true,"internet":true}`
	if st, err := ParseState([]byte(head + device + `]}`)); err != nil || !st.Members[0].Device || !st.Members[0].Internet {
		t.Fatalf("%+v %v", st, err)
	}
	host := strings.Replace(device, `"device":true,`, "", 1)
	if _, err := ParseState([]byte(head + host + `]}`)); err == nil {
		t.Error("a host member that sends all its traffic through the hub")
	}
}

func TestNATLinesInTheConfigurationOfTheHub(t *testing.T) {
	s, _ := ParseSettings("vpn.example.org", "", "")
	conf := append(s.Config(demoKey(0)), []byte("\n[Peer]\n# qhost device phone\nPublicKey = "+demoKey(1)+"\nAllowedIPs = 10.99.0.2/32\n")...)
	on := SetNAT(conf, s.Network, true)
	want := "PrivateKey = " + demoKey(0) + "\nPostUp = iptables -w -t nat -A POSTROUTING -s 10.99.0.0/24 ! -o qhost0 -j MASQUERADE\n" +
		"PreDown = iptables -w -t nat -D POSTROUTING -s 10.99.0.0/24 ! -o qhost0 -j MASQUERADE || true\n\n[Peer]"
	if !strings.Contains(string(on), want) || !HasNAT(on, s.Network) || string(SetNAT(on, s.Network, true)) != string(on) {
		t.Fatalf("on:\n%s", on)
	}
	if off := SetNAT(on, s.Network, false); string(off) != string(conf) || HasNAT(off, s.Network) {
		t.Errorf("off:\n%s", off)
	}
}
