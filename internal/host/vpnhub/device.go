package vpnhub

import (
	"errors"
	"fmt"
	"net/netip"
)

// AllTraffic is AllowedIPs of a device that sends all its traffic through the hub.
const AllTraffic = "0.0.0.0/0"

// CheckDNSServer refuses what is not an IP address in its usual written form.
func CheckDNSServer(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" || a.String() != s || !a.IsValid() || a.IsUnspecified() {
		return netip.Addr{}, fmt.Errorf("%q is not the IP address of a DNS server, such as 192.168.1.1 or 9.9.9.9", s)
	}
	return a, nil
}

// ownKeyLine stands in a configuration of a device in place of the private key that the app of the device made.
const ownKeyLine = "# PrivateKey: made by the WireGuard app of this device and kept there; copy the other values into its tunnel"

// DeviceConfig is the configuration of the interface of a device: its address, its private key and the hub as its only
// peer, for the network of the hub or, for a device with Internet, for all its traffic. An empty private key leaves a
// comment in its place, for a device whose app made its own key. A DNS server, given for a device with Internet, becomes
// its DNS line.
func DeviceConfig(h Hub, m Member, privateKey, dns string) ([]byte, error) {
	network, err := netip.ParsePrefix(h.Network)
	addr, aerr := netip.ParseAddr(m.Address)
	if err != nil || aerr != nil || CheckKey(h.PublicKey) != nil || (privateKey != "" && CheckKey(privateKey) != nil) {
		return nil, errors.New("the hub or the device is not complete enough for a configuration")
	}
	key := ownKeyLine
	if privateKey != "" {
		key = "PrivateKey = " + privateKey
	}
	allowed := network.Masked().String()
	if m.Internet {
		allowed = AllTraffic
	}
	if dns != "" {
		if _, err := CheckDNSServer(dns); err != nil {
			return nil, err
		}
		key += "\nDNS = " + dns
	}
	return []byte(fmt.Sprintf("[Interface]\nAddress = %s\n%s\n\n[Peer]\nPublicKey = %s\nEndpoint = %s:%d\nAllowedIPs = %s\nPersistentKeepalive = 25\n",
		netip.PrefixFrom(addr, network.Bits()), key, h.PublicKey, h.DNSName, h.Port, allowed)), nil
}
