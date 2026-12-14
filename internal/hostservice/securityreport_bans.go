package hostservice

import (
	"cmp"
	"context"
	"net/netip"
	"slices"
	"time"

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

// periodBans returns the tools of the report with the bans that began in the period: their number, the jails or
// scenarios and the networks with the most bans. A tool that is not read now keeps its history, and a history that
// cannot be read leaves the tools as they are with a note.
func (a *securityAssessor) periodBans(ctx context.Context, tools []notifier.SecurityBans, from, to time.Time) ([]notifier.SecurityBans, string) {
	if len(tools) == 0 {
		return tools, ""
	}
	begun, err := a.store.BansBetween(ctx, from, to)
	out := slices.Clone(tools)
	if err != nil {
		return out, "the bans of the period could not be read"
	}
	bans := make([]control.SoftwareBan, 0, len(begun))
	for _, b := range begun {
		bans = append(bans, control.SoftwareBan{Tool: b.Tool, Jail: b.Jail, Address: b.Address})
	}
	for i := range out {
		for _, b := range bans {
			if b.Tool == out[i].Tool {
				out[i].Begun++
			}
		}
		out[i].Jails, out[i].Origins = banGroups(out[i].Tool, bans)
	}
	return out, ""
}
