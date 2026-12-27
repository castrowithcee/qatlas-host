package profile

import (
	"context"
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The differences of the block firewall, which the interface translates. Those that end in a colon and a space are
// followed by a port with its protocol, by names or by the reason why an action refuses the host.
const (
	FirewallOff = "the firewall is off"
	// FirewallForeign has no step: taking over the firewall of somebody else is a decision of its own.
	FirewallForeign  = "another firewall leads this host: "
	FirewallMissing  = "closed, but wanted: "
	FirewallNoReason = "open without a reason: "
	// FirewallContainers is followed by the ports that Docker publishes past the firewall, if any.
	FirewallContainers = "the firewall does not decide for the ports of containers"
	FirewallExtra      = "open, but not in the profile: "
	// The rest has no step: rules that open more than one port with one protocol, a port of SSH that is open for some
	// senders only, which is somebody's choice, and what an action refuses, with its reason.
	FirewallExtraByHand = "open, but not in the profile, to close by hand: "
	FirewallSSHShut     = "wanted for everyone, but the firewall restricts this port of SSH: "
	FirewallByHand      = "to settle in the firewall by hand: "
)

// NoReason is the reason of a port for which the host that the profile was exported from records none. A host where such
// a port is open without a reason fits.
const NoReason = "no reason recorded"

// The notes of the block firewall. None is a difference and none has a step.
const (
	// FirewallKept are open ports that the profile does not name and that qhost never closes: of SSH and of its own VPN.
	FirewallKept = "stays open although the profile does not name it: "
	// FirewallSSHOpens is the port SSH moves to, which the block ssh opens.
	FirewallSSHOpens  = "opened by the building block ssh: "
	FirewallScoped    = "open for some senders only: "
	FirewallZones     = "zones of firewalld that are not compared: "
	FirewallPublished = "closed, although Docker publishes it for a container: "
)

// FirewallNotes are the prefixes of the notes.
var FirewallNotes = []string{FirewallKept, FirewallSSHOpens, FirewallScoped, FirewallZones, FirewallPublished}

// PortUse is what is known of an open port: the reason in the firewall, the programs that listen on it, and whether
// Docker publishes it for a container. The reason and the names are text of others.
type PortUse struct {
	Reason    string   `json:"reason,omitempty"`
	Listening []string `json:"listening,omitempty"`
	Docker    bool     `json:"docker,omitempty"`
}

// FirewallNeed is where the firewall differs from the wanted ports, what else a person should know, and the steps that
// bring it there. Every port that is closed is a step of its own.
type FirewallNeed struct {
	Differences, Notes []string
	Steps              []Step
}

// FirewallPlanner compares the wanted ports, which may be none, with the firewall.
type FirewallPlanner func([]FirewallPort) FirewallNeed

// ReadsAsRoot: the rules of the firewall, the port of SSH and the programs that listen are readable by root only.
func (firewallBlock) ReadsAsRoot() {}

// Read returns the FirewallPlanner of the host.
func (firewallBlock) Read(ctx context.Context, e Env) (any, error) {
	if e.Firewall == nil {
		return nil, errors.New("no access to the firewall")
	}
	return e.Firewall(ctx, e.ssh)
}

func firewallNeed(want *yaml.Node, have any) (FirewallNeed, error) {
	plan, ok := have.(FirewallPlanner)
	if !ok {
		return FirewallNeed{}, errors.New("no access to the firewall")
	}
	f := decodeFirewall(want)
	if f == nil || len((firewallBlock{}).Validate(want, Options{})) > 0 {
		return FirewallNeed{}, errors.New("the entry firewall of the profile does not fit the format")
	}
	n := plan(f.Ports)
	for _, list := range [][]string{n.Differences, n.Notes} {
		for i, text := range list {
			// "; " separates the differences.
			list[i] = strings.ReplaceAll(text, "; ", ", ")
		}
	}
	return n, nil
}

// readable reports an entry that cannot be compared, so that it is neither a match nor a difference.
func (firewallBlock) readable(want *yaml.Node, have any) error {
	_, err := firewallNeed(want, have)
	return err
}

// Compare names where the firewall differs from the entry.
func (firewallBlock) Compare(want *yaml.Node, have any) []string {
	n, err := firewallNeed(want, have)
	if err != nil {
		return []string{err.Error()}
	}
	return n.Differences
}

func (firewallBlock) notes(want *yaml.Node, have any) []string {
	n, _ := firewallNeed(want, have)
	return n.Notes
}

// Plan turns the firewall on, opens what is missing and closes what is not wanted.
func (firewallBlock) Plan(_ context.Context, _ Env, want *yaml.Node, have any) ([]Step, error) {
	n, err := firewallNeed(want, have)
	if err != nil {
		return nil, err
	}
	return n.Steps, nil
}
