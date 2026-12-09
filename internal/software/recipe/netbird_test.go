package recipe

import (
	"errors"
	"net/netip"
	"testing"
)

func netbirdSrc(led bool, addrs ...string) NetbirdSource {
	return NetbirdSource{
		Addresses: func() ([]netip.Addr, error) {
			var out []netip.Addr
			for _, a := range addrs {
				out = append(out, netip.MustParseAddr(a))
			}
			return out, nil
		},
		State: func() ([]byte, error) {
			if !led {
				return nil, nil
			}
			return NewState().With(NetbirdRecipeName, &Entry{Origin: OriginInstalled, Settings: map[string]string{"management-url": "https://netbird.example.org"}}).Marshal()
		},
	}
}

func TestReadNetbird(t *testing.T) {
	for name, tc := range map[string]struct {
		src    NetbirdSource
		state  NetbirdState
		led    bool
		server string
	}{
		"nothing":             {netbirdSrc(false), NetbirdAbsent, false, ""},
		"led, no address yet": {netbirdSrc(true), NetbirdWaiting, true, "https://netbird.example.org"},
		"led and connected":   {netbirdSrc(true, "100.64.0.7"), NetbirdConnected, true, "https://netbird.example.org"},
		"there before, shown": {netbirdSrc(false, "100.64.0.7"), NetbirdConnected, false, ""},
	} {
		st, err := ReadNetbird(tc.src)
		if err != nil || st.State != tc.state || st.Led != tc.led || st.Server != tc.server {
			t.Errorf("%s: %+v %v", name, st, err)
		}
	}
}

func TestReadNetbirdPassesReadErrorsOn(t *testing.T) {
	bad := errors.New("boom")
	if _, err := ReadNetbird(NetbirdSource{Addresses: func() ([]netip.Addr, error) { return nil, bad }, State: func() ([]byte, error) { return nil, nil }}); !errors.Is(err, bad) {
		t.Fatalf("err %v", err)
	}
}

func TestNetbirdRunningRefusesAClientThatIsThere(t *testing.T) {
	old := interfaceAddresses
	defer func() { interfaceAddresses = old }()
	interfaceAddresses = func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("100.64.0.7")}, nil }
	if NetbirdRunning() == nil {
		t.Fatal("a running NetBird was not refused")
	}
	interfaceAddresses = func() ([]netip.Addr, error) { return nil, nil }
	if err := NetbirdRunning(); err != nil {
		t.Fatal(err)
	}
}
