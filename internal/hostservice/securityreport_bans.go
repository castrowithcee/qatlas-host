package hostservice

import (
	"cmp"
	"net/netip"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// maxBanGroups is how many jails or scenarios and how many origins the report names per tool.
const maxBanGroups = 5

// banGroups counts the bans of one tool per jail (CrowdSec: scenario) and the blocked addresses per network, most
// first. Origins are networks because every address is blocked once: a /24 (IPv4) or /48 (IPv6) with several
// blocked addresses points at one source.
func banGroups(tool string, bans []control.SoftwareBan) (jails, origins []notifier.SecurityBanGroup) {
	byJail, byNet := map[string]int{}, map[string]int{}
	seen := map[string]bool{}
	for _, b := range bans {
		if b.Tool != tool {
			continue
		}
		byJail[b.Jail]++
		if !seen[b.Address] {
			seen[b.Address] = true
			byNet[network(b.Address)]++
		}
	}
	return topGroups(byJail), topGroups(byNet)
}

// network is the /24 or /48 an address is in; a range or what is no address stays as it is.
func network(address string) string {
	a, err := netip.ParseAddr(address)
	a = a.Unmap()
	if err != nil {
		return address
	}
	bits := 24
	if a.Is6() {
		bits = 48
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return address
	}
	return p.String()
}

func topGroups(m map[string]int) []notifier.SecurityBanGroup {
	var out []notifier.SecurityBanGroup
	for name, n := range m {
		out = append(out, notifier.SecurityBanGroup{Name: name, Count: n})
	}
	slices.SortFunc(out, func(a, b notifier.SecurityBanGroup) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxBanGroups)]
}
