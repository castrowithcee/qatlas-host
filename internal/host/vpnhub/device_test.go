package vpnhub

import (
	"strings"
	"testing"
)

func TestDeviceConfig(t *testing.T) {
	hub := Hub{Interface: Interface, DNSName: "vpn.example.org", Network: "10.99.0.0/24", Address: "10.99.0.1", Port: 51820, PublicKey: demoKey(0)}
	m := Member{Name: "phone", Address: "10.99.0.4", PublicKey: demoKey(1), Device: true}
	conf, err := DeviceConfig(hub, m, demoKey(2))
	want := "[Interface]\nAddress = 10.99.0.4/24\nPrivateKey = " + demoKey(2) + "\n\n[Peer]\nPublicKey = " + demoKey(0) +
		"\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.99.0.0/24\nPersistentKeepalive = 25\n"
	if err != nil || string(conf) != want {
		t.Fatalf("%v\n%s", err, conf)
	}
	m.Internet = true
	conf, _ = DeviceConfig(hub, m, "")
	if !strings.Contains(string(conf), "AllowedIPs = 0.0.0.0/0\n") || strings.Contains(string(conf), "PrivateKey =") {
		t.Errorf("own key for the internet:\n%s", conf)
	}
	hub.PublicKey = ""
	if _, err := DeviceConfig(hub, m, ""); err == nil {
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
