package recipe

import (
	"slices"
	"strings"
	"testing"
)

func TestAddressListReadsAddressesAndRanges(t *testing.T) {
	got := prefixes("192.0.2.10, 198.51.100.7/24 2001:db8::1,,2001:db8::/32")
	want := []string{"192.0.2.10/32", "198.51.100.0/24", "2001:db8::1/128", "2001:db8::/32"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestAddressListRefusesWhatIsNoAddress(t *testing.T) {
	for _, v := range []string{"", " , ", "example.org", "localhost", "192.0.2.300", "192.0.2.0/33", "fe80::1%eth0",
		"::ffff:192.0.2.1", "192.0.2.1\n- 0.0.0.0/0", "192.0.2.1\"", "192.0.2.1#", "[2001:db8::1]", "192.0.2.1/24/8",
		strings.Repeat("192.0.2.1 ", 65)} {
		if _, err := AddressList(v); err == nil {
			t.Errorf("%q was accepted", v)
		} else if v != "" && strings.Contains(err.Error(), v) {
			t.Errorf("the error holds the value: %v", err)
		}
		if p := prefixes(v); p != nil {
			t.Errorf("%q rendered %q", v, p)
		}
	}
}
