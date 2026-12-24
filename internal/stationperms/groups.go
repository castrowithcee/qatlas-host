package stationperms

import (
	"maps"
	"slices"
	"time"
)

const (
	// GroupServices restarts services.
	GroupServices = "services"
	// GroupUpdates refreshes the list of packages and installs updates.
	GroupUpdates = "updates"
	// GroupRecipes installs and sets up software from a recipe, one that never touches what no group may hold.
	GroupRecipes = "recipes"
	// GroupProfiles assigns a profile and makes the changes of its updates, recipes and purpose areas, also where the group
	// of the recipes or updates is off. The profile stands beside the order, which names its checksum. What it wants of an
	// administrator, SSH or the firewall is never done by an order.
	GroupProfiles = "profiles"
	// GroupStacks acts on every stack of the system engine, also on later ones. Its deploy service runs these orders, never a
	// station runner. A stack of a rootless engine belongs to its user, who allows it there.
	GroupStacks = "stacks"
)

// groups maps each group to the actions of the host it holds. The mapping is part of the program and never read from
// the host. An action that stands in no group always needs an approval. Never in a group: administrators, users, SSH
// keys and settings, the firewall, the VPN, secrets, control stations, free commands and the restart of the host.
var groups = map[string][]string{
	GroupServices: {"service.restart"},
	GroupUpdates:  {"packages.refresh", "packages.upgrade", "packages.upgrade-security"},
	GroupRecipes:  {"recipe.install", "recipe.configure"},
	GroupProfiles: {"profile.receive"},
	GroupStacks:   {"stack.restart", "container.restart", "update.check", "update.run"},
}

// networked are the groups whose actions download something, so that only they run with the network.
var networked = []string{GroupUpdates, GroupRecipes, GroupProfiles}

// NeedsNetwork reports whether action belongs to the station runner with network and to no other.
func NeedsNetwork(action string) bool {
	return slices.ContainsFunc(networked, func(g string) bool { return slices.Contains(groups[g], action) })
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
