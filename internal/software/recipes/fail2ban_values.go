package recipes

import (
	"errors"
	"net/netip"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The values of the fail2ban settings are written into a file that root's fail2ban reads, so each one is
// checked against the exact syntax it may have, not only for line breaks.

var fail2banCount = regexp.MustCompile(`^[1-9][0-9]{0,3}$`)

// validDuration accepts a duration as fail2ban reads it. Zero and -1 (never unban) are left out on purpose: a
// permanent ban is too easy to lock oneself out with.
func validDuration(v string) error {
	_, err := recipe.ParseDuration(v)
	return err
}

func validCount(v string) error {
	if !fail2banCount.MatchString(v) {
		return errors.New("the value must be a whole number from 1 to 9999")
	}
	return nil
}

const maxIgnoreEntries = 64

// validAddresses accepts IP addresses and CIDR ranges separated by spaces or commas. Host names and IPv6 zones
// are refused: they would need name lookups when fail2ban starts.
func validAddresses(v string) error {
	entries := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == ',' })
	if len(entries) == 0 || len(entries) > maxIgnoreEntries {
		return errors.New("the value must hold 1 to 64 IP addresses or ranges")
	}
	for _, e := range entries {
		if strings.Contains(e, "/") {
			p, err := netip.ParsePrefix(e)
			if err != nil || p.Addr().Zone() != "" {
				return errors.New("the value has an entry that is no IP range such as 192.0.2.0/24")
			}
			continue
		}
		if a, err := netip.ParseAddr(e); err != nil || a.Zone() != "" {
			return errors.New("the value has an entry that is no IP address")
		}
	}
	return nil
}
