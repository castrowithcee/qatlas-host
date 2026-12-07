// Package removal works out what is missing after a channel or a credential is removed, from data the service
// already answers. The command line and the terminal interface show the result as the warning of a removal
// proposal. It only computes and reads nothing itself.
package removal

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/registrylogin"
)

// GitHubCredential is the credential that holds the GitHub token for the release notes.
const GitHubCredential = "github.com"

// registryPrefix starts the name of every credential that holds a registry login.
const registryPrefix = "registry."

// ChannelLoss returns the events that reach no other channel once the channel name is gone, in the order of its
// own list, and whether it is the only channel left that exists then: no message of any event goes out after it.
func ChannelLoss(channels []control.NotifyChannelInfo, name string) (events []string, none bool) {
	var own []string
	others := 0
	for _, ch := range channels {
		if ch.Name == name {
			own = ch.Events
			continue
		}
		others++
	}
	for _, e := range own {
		covered := slices.ContainsFunc(channels, func(ch control.NotifyChannelInfo) bool {
			return ch.Name != name && slices.Contains(ch.Events, e)
		})
		if !covered {
			events = append(events, e)
		}
	}
	return events, others == 0
}

// IsRegistryCredential says the credential holds the login of a registry.
func IsRegistryCredential(name string) bool { return strings.HasPrefix(name, registryPrefix) }

// RegistryStacks returns the stacks, sorted, that run an image from the registry whose login is the credential.
func RegistryStacks(credential string, stacks []control.StackStatus) []string {
	var out []string
	for _, s := range stacks {
		for _, img := range s.Images {
			if imageCredential(img.Image) == credential && !slices.Contains(out, s.Name) {
				out = append(out, s.Name)
			}
		}
	}
	slices.Sort(out)
	return out
}

// imageCredential is the name of the credential that logs in at the registry of an image reference; empty when the
// reference has none.
func imageCredential(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	repo, err := registry.ParseRepo(ref)
	if err != nil {
		return ""
	}
	name, _ := registrylogin.Name(repo.Host)
	return name
}

// ChannelOfCredential returns the channel whose address, token or signing key the credential holds; false for
// any other credential.
func ChannelOfCredential(name string) (string, bool) {
	channel, ok := strings.CutPrefix(name, notifier.SecretName(""))
	if !ok {
		return "", false
	}
	channel = strings.TrimSuffix(channel, ".key")
	return channel, channel != ""
}
