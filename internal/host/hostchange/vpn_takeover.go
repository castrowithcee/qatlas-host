package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// ActionVPNTakeOver is "vpn.take-over <interface> [<dns-name> <network> <port>]": qhost takes over a WireGuard that
// is there already, as the hub with its DNS name, network and port, or with the interface alone as a member. The
// model knows one interface, so the configuration keeps its key, address, port and peers and only gets the name of
// qhost: the unit of wg-quick for the interface is stopped and turned off, /etc/wireguard/<interface>.conf moves to
// qhost0.conf and the unit of qhost0 starts. The plan reads nothing; the capture reads the configuration as root and refuses one that
// does not fit the model or does not match the arguments. The private key is never read out of the file.
const ActionVPNTakeOver = "vpn.take-over"

const (
	vpnPartOldService = "vpn-old-service"
	vpnPartMove       = "vpn-move"
)

// VPNTakeOverArgs are the arguments of ActionVPNTakeOver for a checked configuration; dnsName is for a hub only.
func VPNTakeOverArgs(iface string, t vpnhub.Takeover, dnsName string) []string {
	if t.Role != vpnhub.RoleHub {
		return []string{iface}
	}
	return []string{iface, dnsName, t.Network.String(), fmt.Sprint(t.Port)}
}

// takeOverWant is what the arguments say the configuration is: a hub with settings, or a member when hub is nil.
type takeOverWant struct {
	iface string
	hub   *vpnhub.Settings
}

func (h VPNHost) planTakeOver(args []string, _ []byte) (Plan, error) {
	if len(args) != 1 && len(args) != 4 {
		return Plan{}, Argf("%s needs the interface, and for a hub its DNS name, network and port", ActionVPNTakeOver)
	}
	w := takeOverWant{iface: args[0]}
	if err := vpnhub.CheckInterfaceName(w.iface); err != nil {
		return Plan{}, Argf("%v", err)
	}
	if w.iface == vpnhub.Interface {
		return Plan{}, Argf("%s is the interface of qhost already", w.iface)
	}
	if len(args) == 4 {
		s, err := vpnhub.ParseSettings(args[1], args[2], args[3])
		if err != nil {
			return Plan{}, Argf("%v", err)
		}
		w.hub = &s
	}
	old := vpnhub.UnitOf(w.iface)
	svc, err := h.serviceUpPart()
	if err != nil {
		return Plan{}, err
	}
	parts := []recipePart{{vpnPartOldService, h.oldUnitDownPart(old)}, {vpnPartMove, movePart(w.iface, vpnhub.Interface)}}
	state := h.stateStepPart(stepVPNTakeOver, "", func(st vpnhub.State) bool { return st.Membership != nil }, "member-state")
	if w.hub != nil {
		var hubParts []recipePart
		if hubParts, state, err = h.takeOverHubParts(*w.hub); err != nil {
			return Plan{}, err
		}
		parts = append(parts, hubParts...)
	}
	parts = append(parts, recipePart{vpnPartService, svc}, recipePart{vpnPartState, state})
	return composePlan(w.sentence(h.Firewall.leading(), old), h.takeOverGuard(w), parts), nil
}

// The last argument of the step hub-state: whether qhost opened the port or a rule opened it before.
const (
	hubOpensPort = "opens-port"
	hubKeepsPort = "keeps-port"
)

// takeOverHubParts are the parts of the hub that qhost leads, forwarding, the firewall rule inside the network and the
// port, which stays as it is where a rule opens it already, and the part that records the hub. The state remembers a
// port that was open before, so that removing the hub leaves it open; the command of the step says which, once the
// capture knows.
func (h VPNHost) takeOverHubParts(s vpnhub.Settings) ([]recipePart, Plan, error) {
	sysctl, err := planFileWriteWith(FileArgs(vpnPath(vpnhub.SysctlPath)), []byte(vpnhub.SysctlContent), captureFile)
	if err != nil {
		return nil, Plan{}, err
	}
	port, kept := h.portOrSkip(true, s.Port)
	argv := append(append([]string{"hub-state"}, VPNHubSetupArgs(s)...), hubOpensPort)
	state := h.stateStepPart(stepVPNTakeOver, s.DNSName, func(st vpnhub.State) bool {
		return st.Hub != nil && st.Hub.DNSName == s.DNSName && st.Hub.PortKept == kept()
	}, argv...)
	state.Resolve = func(context.Context) ([]Command, error) {
		a := slices.Clone(argv)
		if kept() {
			a[len(a)-1] = hubKeepsPort
		}
		return []Command{{Argv: append([]string{stepVPNTakeOver}, a...), Builtin: true}}, nil
	}
	return []recipePart{{vpnPartSysctl, sysctl}, {vpnPartForward, h.forwardPart()}, {vpnPartRoute, h.routePart(h.Firewall.leading(), s.Network, true, false)},
		{vpnPartPort, port}}, state, nil
}

// network is the network of the hub as text, empty for a member.
func (w takeOverWant) network() string {
	if w.hub == nil {
		return ""
	}
	return w.hub.Network.String()
}

func (w takeOverWant) sentence(leads, old string) string {
	from := vpnhub.ConfigPathOf(w.iface)
	keep := fmt.Sprintf("qhost keeps its configuration with the private key, the address and the peers as they are and only gives it the "+
		"name of qhost: it stops and turns off %s, moves %s to %s (root only; the private key is not read out, shown, journaled or "+
		"logged) and starts %s now and at every boot. ", old, from, vpnhub.ConfigPath, vpnhub.Unit)
	named, forward := "ufw has a rule for the interface "+w.iface, "one ufw rule that forwards only inside "+w.network()
	foreign := "a forwarding rule of ufw for the network"
	if leads == fwFirewalld {
		named = "a zone or a direct rule of firewalld names the interface " + w.iface
		forward, foreign = policyForwarding(w.network()), "a policy "+vpnPolicy+" in firewalld"
	}
	rules := fmt.Sprintf(" qhost refuses while %s, since it would no longer apply, and while the running "+
		"interface has peers that its file does not hold, since they would be lost. Undo puts the old name and %s back as they were.", named, old)
	if w.hub == nil {
		return fmt.Sprintf("Take over the WireGuard interface %s as a member of the hub that is its only peer. ", w.iface) + keep +
			"The connection to the hub is down for a moment in between. qhost records the membership with the DNS name, port and public " +
			"key of the hub and the public key of this host in " + vpnhub.StatePath + "; it has no invitation and needs no answer." + rules
	}
	s := *w.hub
	return fmt.Sprintf("Take over the WireGuard interface %s as the hub of your own WireGuard network %s with port %d, reachable as %s. ",
		w.iface, s.Network, s.Port, s.DNSName) + keep + fmt.Sprintf("The VPN is down for a moment in between; the peers connect again by "+
		"themselves, since key, address and port stay. Each peer becomes a member named after its address, such as peer-%s. Like a new "+
		"hub, qhost turns on forwarding of IPv4 in %s, adds %s and opens port %d (udp) with the "+
		"reason %q, unless a rule opens it already, which then stays as it is, also when the hub is removed later; %s that qhost did not "+
		"make is refused. It writes %s with the hub and its members and no key but the public ones.",
		strings.ReplaceAll(s.Network.Addr().Next().Next().String(), ".", "-"), vpnhub.SysctlPath, forward, s.Port, vpnhub.FirewallReason,
		foreign, vpnhub.StatePath) + rules
}

// takeOverGuard refuses a host that has a hub or a membership already, and a configuration that is not there, is
// readable by others than root, does not fit the model or the arguments, runs without its unit or is named by the
// firewall.
func (h VPNHost) takeOverGuard(w takeOverWant) func(context.Context) error {
	return func(ctx context.Context) error {
		st, err := vpnhub.Read(h.statePath())
		switch {
		case err != nil:
			return Refusef("%v", err)
		case st.Hub != nil || st.Membership != nil:
			return Refusef("qhost leads a WireGuard on this host already, as %s; it takes over no second one", vpnhub.Interface)
		case !h.WireGuardInstalled():
			return Refusef("WireGuard is not installed: wg and wg-quick are missing")
		}
		for _, p := range []string{vpnhub.ConfigPath, "/sys/class/net/" + vpnhub.Interface} {
			if _, err := os.Lstat(vpnPath(p)); !errors.Is(err, fs.ErrNotExist) {
				return Refusef("%s exists already; qhost does not take over a second interface next to it", p)
			}
		}
		t, err := checkTakeOverConfig(w)
		if err != nil {
			return err
		}
		if err := h.oldInterfaceStopsWithUnit(ctx, w.iface); err != nil {
			return err
		}
		if err := h.noUnsavedPeers(ctx, w.iface, t); err != nil {
			return err
		}
		if h.Firewall.leading() == fwFirewalld {
			return h.noFirewalldRuleFor(ctx, w.iface)
		}
		return h.noUFWRuleFor(w.iface)
	}
}

// checkTakeOverConfig reads the configuration as root and drops its content, with the private key, at once.
func checkTakeOverConfig(w takeOverWant) (vpnhub.Takeover, error) {
	path := vpnhub.ConfigPathOf(w.iface)
	cur, err := captureFile(vpnPath(path))
	switch {
	case err != nil:
		return vpnhub.Takeover{}, Refusef("%s cannot be read: %v", path, err)
	case !cur.Existed:
		return vpnhub.Takeover{}, Refusef("%s does not exist; qhost takes over only an interface with its configuration there", path)
	case cur.Meta.Mode&0o077 != 0:
		clear(cur.Content)
		return vpnhub.Takeover{}, Refusef("%s can be read by others than root and so exposes its private key; make it root only with chmod 600 first", path)
	}
	t, err := takeOverOf(cur.Content)
	if err != nil {
		return vpnhub.Takeover{}, Refusef("%s does not fit the model of qhost: %v", path, err)
	}
	switch {
	case w.hub == nil && t.Role != vpnhub.RoleMember:
		return vpnhub.Takeover{}, Refusef("%s is a hub, not a member; take it over with the DNS name of the hub", path)
	case w.hub != nil && t.Role != vpnhub.RoleHub:
		return vpnhub.Takeover{}, Refusef("%s is a member, not a hub; take it over without a DNS name", path)
	case w.hub != nil && (t.Network != w.hub.Network || t.Port != w.hub.Port):
		return vpnhub.Takeover{}, Refusef("%s has the network %s and port %d, not %s and %d; start again", path, t.Network, t.Port, w.hub.Network, w.hub.Port)
	}
	return t, nil
}

// noUnsavedPeers refuses a running interface with peers that its configuration does not hold, which the interface of
// qhost would lose when it starts from the file.
func (h VPNHost) noUnsavedPeers(ctx context.Context, iface string, t vpnhub.Takeover) error {
	if _, err := os.Lstat(vpnPath("/sys/class/net/" + iface)); err != nil {
		return nil // an interface that is down has no peers but those of its file
	}
	live, err := h.LivePeers(ctx, iface)
	if err != nil {
		return Refusef("the peers of the running interface %s cannot be read with wg show: %v", iface, err)
	}
	if err := t.CheckLivePeers(iface, live); err != nil {
		return Refusef("%v", err)
	}
	return nil
}

// takeOverOf reads a configuration as a takeover and clears the content, which holds the private key.
func takeOverOf(content []byte) (vpnhub.Takeover, error) {
	defer clear(content)
	c, err := vpnhub.ParseWGConfig(content)
	if err != nil {
		return vpnhub.Takeover{}, err
	}
	return vpnhub.CheckTakeover(c)
}

// oldInterfaceStopsWithUnit refuses an interface that runs without its unit: stopping the unit would leave it up, and
// the new interface could not take its port.
func (h VPNHost) oldInterfaceStopsWithUnit(ctx context.Context, iface string) error {
	if _, err := os.Lstat(vpnPath("/sys/class/net/" + iface)); err != nil {
		return nil
	}
	s, err := h.Services.Show(ctx, vpnhub.UnitOf(iface))
	if err == nil && s.Active == "active" {
		return nil
	}
	return Refusef("the interface %s runs, but not as %s; take it down with wg-quick down %s first", iface, vpnhub.UnitOf(iface), iface)
}

// noUFWRuleFor refuses while ufw has a rule for the interface, e.g. "### tuple ### allow tcp 22 0.0.0.0/0 any
// 0.0.0.0/0 in_wg0": after the rename it would no longer apply, and an admin could lose a way into the host.
func (h VPNHost) noUFWRuleFor(iface string) error {
	for _, f := range []string{"etc/ufw/user.rules", "etc/ufw/user6.rules"} {
		data, err := fs.ReadFile(h.Firewall.Env.FS, f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Refusef("the rules of ufw cannot be read: %v", err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Fields(line)
			if len(f) < 4 || strings.Join(f[:3], " ") != "### tuple ###" {
				continue
			}
			for _, side := range strings.FieldsFunc(strings.Join(f[3:], " "), func(r rune) bool { return r == ' ' || r == '!' }) {
				if side == "in_"+iface || side == "out_"+iface {
					return Refusef("ufw has a rule for the interface %s, which would no longer apply after the rename to %s; "+
						"add the same rule for %s and delete the old one first", iface, vpnhub.Interface, vpnhub.Interface)
				}
			}
		}
	}
	return nil
}

// oldUnitDownPart stops the unit of the old interface and takes it out of the boot; the undo puts back what the
// capture saw.
func (h VPNHost) oldUnitDownPart(unit string) Plan {
	a := recipeActions{rd: h.Services}
	return Plan{
		Commands: []Command{{Argv: []string{"systemctl", "disable", "--now", "--", unit}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := a.showService(ctx, unit)
			if err != nil {
				return nil, err
			}
			if st.Absent || (st.Boot != hostservices.BootEnabled && st.Boot != hostservices.BootDisabled) {
				return nil, Refusef("%s cannot be turned off: its unit file state is %q, not enabled or disabled", unit, st.Boot)
			}
			return json.Marshal(st)
		},
		Check: func(ctx context.Context) error {
			if s, err := h.Services.Show(ctx, unit); err != nil || running(hostservices.Service{Active: s.Active}) || s.Boot == hostservices.BootEnabled {
				return fmt.Errorf("%s still runs or starts at boot after it was turned off", unit)
			}
			return nil
		},
	}
}

type vpnMoveState struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// movePart moves the configuration of the interface from to the interface to, never over a file.
func movePart(from, to string) Plan {
	return Plan{
		Commands: []Command{{Argv: []string{stepVPNTakeOver, "move", from, to}, Builtin: true}},
		Capture:  func(context.Context) (json.RawMessage, error) { return json.Marshal(vpnMoveState{From: from, To: to}) },
		Check: func(context.Context) error {
			_, gone := os.Lstat(vpnPath(vpnhub.ConfigPathOf(from)))
			fi, err := os.Lstat(vpnPath(vpnhub.ConfigPathOf(to)))
			if !errors.Is(gone, fs.ErrNotExist) || err != nil || !fi.Mode().IsRegular() {
				return fmt.Errorf("%s did not move to %s", vpnhub.ConfigPathOf(from), vpnhub.ConfigPathOf(to))
			}
			return nil
		},
	}
}

func inverseMove(raw json.RawMessage) (Plan, error) {
	var st vpnMoveState
	if err := decodeState(raw, &st); err != nil || vpnhub.CheckInterfaceName(st.From) != nil || vpnhub.CheckInterfaceName(st.To) != nil {
		return Plan{}, errors.New("the recorded move of the configuration is not usable")
	}
	return movePart(st.To, st.From), nil
}

// inversePort closes the port that a part opened; a port that was open already stays.
func (h VPNHost) inversePort(raw json.RawMessage) (Plan, error) {
	if string(raw) == noFileState {
		return Plan{}, nil
	}
	p, err := h.Firewall.inverse(true)(raw)
	p.Capture = func(ctx context.Context) (json.RawMessage, error) { return nil, h.Firewall.keepRange(ctx, raw) }
	return p, err
}

// keepRange refuses to take back the opening of a port that a range of firewalld holds since.
func (h FirewallHost) keepRange(ctx context.Context, raw json.RawMessage) error {
	var st firewallState
	if err := decodeState(raw, &st); err != nil || st.Firewall != fwFirewalld {
		return err
	}
	ports, err := h.firewalldPorts(ctx, st.Zone)
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	return (&firewallChange{h: h, st: &st}).refuseRange(ports)
}

// inverseTakeOverPart takes back the parts that only a takeover has.
func (h VPNHost) inverseTakeOverPart(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case vpnPartMove:
		return inverseMove(ps.State)
	case vpnPartOldService:
		ps.Kind = partServiceDown // the part turned the unit of the old interface off
		return recipeActions{rd: h.Services}.inverseService(ps)
	}
	return Plan{}, fmt.Errorf("the recorded state holds the unknown part %q", ps.Kind)
}
