// Package breakin says when a login is a suspicion of a break-in, and holds the setting of the automatic reaction to one.
// The security watch of the host service, which raises the suspicion, and the reaction, which runs as root and proves it
// again, judge by the same rule.
package breakin

import (
	"net/netip"
	"time"
)

const (
	// Window is how far before a successful login the failed logins and bans of its address count against it.
	Window = 24 * time.Hour
	// MinFailures failed logins in Window make a login suspicious, as many as a burst has.
	MinFailures = 10
	// BanLag is how long after the login a ban still counts: the watch and the blocking tools see one a moment late.
	BanLag = time.Minute
)

// Suspicious says whether a successful login of an address that is not known as a harmless origin is a suspicion.
func Suspicious(failures int, banned bool) bool { return failures >= MinFailures || banned }

// OriginKey is the form an address is compared in, so that the spellings of one IPv6 address are one origin. An address
// that is no IP address, which sshd does not print, is not an origin.
func OriginKey(from string) (string, bool) {
	addr, err := netip.ParseAddr(from)
	if err != nil {
		return "", false
	}
	return addr.Unmap().String(), true
}
