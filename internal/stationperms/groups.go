package stationperms

import (
	"maps"
	"slices"
	"time"
)

// GroupServices restarts services.
const GroupServices = "services"

// groups maps each group to the actions of the host it holds. The mapping is part of the program and never read from
// the host. An action that stands in no group always needs an approval. Never in a group: administrators, users, SSH
// keys and settings, the firewall, the VPN, secrets, control stations, free commands and the restart of the host.
var groups = map[string][]string{
	GroupServices: {"service.restart"},
}

// Groups returns the names of the groups, sorted.
func Groups() []string { return slices.Sorted(maps.Keys(groups)) }

// Actions returns the actions of group, none for a name this version does not know.
func Actions(group string) []string { return slices.Clone(groups[group]) }

// Allowed reports whether a permission of list lets the station, which holds the key with the SHA256 fingerprint key
// right now, run action at now. A permission of an invitation allows nothing here before its Key is set to the one the
// invitation vouched for.
func Allowed(list []Permission, station, key, action string, now time.Time) bool {
	return key != "" && slices.ContainsFunc(list, func(p Permission) bool {
		return p.Station == station && p.Key == key && !p.Expired(now) && slices.Contains(groups[p.Group], action)
	})
}
