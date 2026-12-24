package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The moving of the hub takes it to another host in two actions, so that no member and no device changes: on the old hub
// vpn.hub-export reads the private key of the hub as root, puts it with the network, the port, the DNS name and every
// member into a package that only the password of the admin opens, and hands that package over as the output of the
// change; the command writes it to a file of the admin. On the new host vpn.hub-import opens the package as root and sets
// the hub up like vpn.hub-setup does (hubParts), but with the key and the members of the package instead of a new key.
// The old hub is taken away afterwards with vpn.hub-remove, which deletes its key. The password and the package reach the
// actions only as the secret input, never as an argument, and the private key appears nowhere but in the configuration
// file and the encrypted package.
const (
	// ActionVPNHubExport is "vpn.hub-export" with the password of the package as secret input.
	ActionVPNHubExport = "vpn.hub-export"
	// ActionVPNHubImport is "vpn.hub-import <dns-name> <network> <port> <hosts> <devices> <internet>" with MoveInput as
	// secret input; the arguments are what the package holds, as MoveArgs makes them, and the step refuses a package
	// that holds anything else.
	ActionVPNHubImport = "vpn.hub-import"
)

// MoveInput is the secret input of vpn.hub-import: the text of the package and its password.
type MoveInput struct {
	Password string `json:"password"`
	Package  string `json:"package"`
}

// previewMoveInput stands in for the secret input where the plan is only shown.
var previewMoveInput, _ = MoveSecret([]byte("preview"), []byte("preview only"))

// MoveSecret is the secret input of vpn.hub-import for the text of a package and its password.
func MoveSecret(pkg, password []byte) ([]byte, error) {
	return json.Marshal(MoveInput{Password: string(password), Package: string(pkg)})
}

// MoveArgs are the arguments of vpn.hub-import for the content of a package.
func MoveArgs(m vpnhub.Move) []string {
	hosts, devices, internet := m.Counts()
	return []string{m.DNSName, m.Network, fmt.Sprint(m.Port), fmt.Sprint(hosts), fmt.Sprint(devices), fmt.Sprint(internet)}
}

type moveArgs struct {
	settings                  vpnhub.Settings
	hosts, devices, internets int
}

func parseMoveArgs(args []string) (moveArgs, error) {
	bad := Argf("%s needs the DNS name, network and port of the hub and the number of hosts, devices and devices with internet that its package holds", ActionVPNHubImport)
	if len(args) != 6 {
		return moveArgs{}, bad
	}
	s, err := vpnhub.ParseSettings(args[0], args[1], args[2])
	if err != nil {
		return moveArgs{}, Argf("%v", err)
	}
	var n [3]int
	for i := range n {
		if n[i], err = strconv.Atoi(args[3+i]); err != nil || n[i] < 0 || strconv.Itoa(n[i]) != args[3+i] {
			return moveArgs{}, bad
		}
	}
	if n[2] > n[1] {
		return moveArgs{}, bad
	}
	return moveArgs{settings: s, hosts: n[0], devices: n[1], internets: n[2]}, nil
}

func (h VPNHost) planExport(args []string, secret []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments; its password comes from standard input", ActionVPNHubExport)
	}
	if len(secret) < vpnhub.MinMovePassword {
		return Plan{}, Argf("the password of the moving package has at least %d characters", vpnhub.MinMovePassword)
	}
	sentence := fmt.Sprintf("Make a moving package of this hub, so that another host can take over as the hub without any member or device "+
		"changing. qhost reads the private key of the hub from %s as root and puts it with the DNS name, the network, the port and every member "+
		"and device with its internet setting from %s into a package that only your password opens (PBKDF2 with SHA-256, then AES-256-GCM). "+
		"The package is handed to the command, which writes it to a new file that belongs to you (mode 0600, never over an existing file). "+
		"The private key is not shown, journaled or logged, and nothing changes on this host: the hub keeps running until you remove it. "+
		"Whoever has the file and the password can run the hub, so keep them apart and delete the file after the move.",
		vpnhub.ConfigPath, vpnhub.StatePath)
	return Plan{
		Sentence: sentence, Live: true, Redact: [][]byte{secret},
		NotReversible: "it changes nothing on this host; the package is a file that you delete yourself",
		Commands:      []Command{{Argv: []string{stepVPNMove, "export"}, Builtin: true, Secret: secret, SecretLabel: "<password>"}},
		Capture: func(context.Context) (json.RawMessage, error) {
			if _, err := h.hubState(); err != nil {
				return nil, err
			}
			if cur, err := captureFile(vpnPath(vpnhub.ConfigPath)); err != nil || !cur.Existed {
				return nil, Refusef("%s cannot be read; there is no hub to move", vpnhub.ConfigPath)
			}
			return json.RawMessage(noFileState), nil
		},
	}, nil
}

func (h VPNHost) planImport(args []string, secret []byte) (Plan, error) {
	a, err := parseMoveArgs(args)
	if err != nil {
		return Plan{}, err
	}
	if len(secret) == 0 {
		return Plan{}, Argf("%s needs its package and password as secret input", ActionVPNHubImport)
	}
	s, label := a.settings, "<package and password>"
	redact := [][]byte{secret}
	var in MoveInput
	if json.Unmarshal(secret, &in) == nil && in.Password != "" {
		redact = append(redact, []byte(in.Password))
	}
	argv := func(kind string) []string { return append([]string{stepVPNMove, kind}, args...) }
	kind := "config"
	if h.Firewall.leading() == fwFirewalld {
		kind = "config-no-nat" // the policy of firewalld holds the NAT
	}
	config := h.configPart(argv(kind), s.Network)
	config.Commands[0].Secret, config.Commands[0].SecretLabel = secret, label
	state := h.stateStepPart(stepVPNMove, s.DNSName, func(st vpnhub.State) bool {
		return st.Hub != nil && st.Hub.DNSName == s.DNSName && len(st.Members) == a.hosts+a.devices
	}, argv("state")[1:]...)
	state.Commands[0].Secret, state.Commands[0].SecretLabel = secret, label
	parts, err := h.hubParts(s, config, state, a.internets > 0)
	if err != nil {
		return Plan{}, err
	}
	sentence := fmt.Sprintf("Move the hub %s to this host from a moving package, so that no member and no device changes. qhost opens the package "+
		"as root with your password and puts the private key of the old hub into %s (root only; it is never shown, journaled or logged), "+
		"with the %d hosts and %d devices of the package as its peers. Like a new hub it turns on forwarding of IPv4 in %s, adds %s, "+
		"opens port %d (udp) with the reason %q, starts %s now and at every boot, and writes %s "+
		"with the members and no private key. %sOpen invitations stay on the old hub. It refuses while this host has a hub, a membership or "+
		"a file %s. The old hub keeps running with the same key until you remove it with vpn.hub-remove, once the DNS name %s points to this host. "+
		"Undo takes all of it back.",
		s.DNSName, vpnhub.ConfigPath, a.hosts, a.devices, vpnhub.SysctlPath, h.moveForwarding(s.Network), s.Port, vpnhub.FirewallReason, vpnhub.Unit, vpnhub.StatePath,
		h.moveInternetSentence(a), vpnhub.ConfigPath, s.DNSName)
	plan := composePlan(sentence, nil, parts)
	plan.Redact = append(plan.Redact, redact...)
	return plan, nil
}

// moveInternetSentence tells what the devices with internet need on the new hub, or nothing without such devices.
func (h VPNHost) moveInternetSentence(a moveArgs) string {
	if a.internets == 0 {
		return ""
	}
	if h.Firewall.leading() == fwFirewalld {
		return fmt.Sprintf("%d of the devices send all their traffic through the hub, so it also forwards and translates (NAT) their internet traffic "+
			"as the first such device does: with two rules in the same policy of firewalld. ", a.internets)
	}
	return fmt.Sprintf("%d of the devices send all their traffic through the hub, so it also forwards and translates (NAT) their internet traffic "+
		"as the first such device does: a ufw route rule from %s to the outside for %s with the comment %q, and PostUp and PreDown lines in %s "+
		"with the NAT rule. ", a.internets, vpnhub.Interface, a.settings.Network, vpnhub.InternetRouteComment, vpnhub.ConfigPath)
}
