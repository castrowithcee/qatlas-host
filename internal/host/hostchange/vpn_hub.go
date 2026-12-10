package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The VPN actions make this host the hub of the own WireGuard network and take it away again, as root. The hub is one
// interface (vpnhub.Interface) with its key only in /etc/wireguard/qhost0.conf (root, 0600), turned on as wg-quick@qhost0,
// forwarding between the members through a file in /etc/sysctl.d, one forwarding rule that ufw keeps, limited to the
// network of the VPN, the port opened through the firewall actions with the reason WireGuard, and the state file
// vpnhub.StatePath without any key. The package wireguard-tools comes first, from the recipe "wireguard".
//
// The forwarding rule is a ufw route rule, so ufw keeps it in its own user rules and the policy for forwarded traffic
// (DEFAULT_FORWARD_POLICY) and the files before.rules and after.rules stay as they are. Like the opening of a port, the
// actions change the firewall only when ufw leads it, and refuse otherwise.
const (
	// ActionVPNHubSetup is "vpn.hub-setup <dns-name> <network> <port>"; an empty network or port means the default.
	ActionVPNHubSetup = "vpn.hub-setup"
	// ActionVPNHubRemove is "vpn.hub-remove" and takes no arguments: it removes the hub the state file names.
	ActionVPNHubRemove = "vpn.hub-remove"
)

// The kinds of the parts of the actions in the journal.
const (
	vpnPartConfig   = "vpn-config"
	vpnPartSysctl   = "vpn-sysctl-file"
	vpnPartForward  = "vpn-forward-now"
	vpnPartRoute    = "vpn-route"
	vpnPartPort     = "vpn-port"
	vpnPartService  = "vpn-service"
	vpnPartState    = "vpn-state"
	forwardingProc  = "/proc/sys/net/ipv4/ip_forward"
	forwardingKey   = "net.ipv4.ip_forward"
	vpnRouteBlocked = "ufw already has a forwarding rule for the network %s on %s: qhost does not take over a rule it did not make"
)

// VPNHost names what the VPN actions read from the host. Tests point it at an invented host.
type VPNHost struct {
	Firewall FirewallHost
	Services hostservices.Reader
	// Routes returns the IPv4 routes of the host without the default route.
	Routes func() ([]netip.Prefix, error)
	// WireGuardInstalled says whether wg and wg-quick are there.
	WireGuardInstalled func() bool
	// Forwarding reads net.ipv4.ip_forward: "0" or "1".
	Forwarding func() (string, error)
	// LivePeers returns the public keys of the peers of a running interface, as root.
	LivePeers func(ctx context.Context, iface string) ([]string, error)
}

// DefaultVPNHost is the real host.
func DefaultVPNHost() VPNHost {
	return VPNHost{
		Firewall: DefaultFirewallHost(), Services: hostservices.Reader{},
		Routes: func() ([]netip.Prefix, error) { return vpnhub.ReadRoutes(os.DirFS("/")) },
		WireGuardInstalled: func() bool {
			_, e1 := exec.LookPath("wg")
			_, e2 := exec.LookPath("wg-quick")
			return e1 == nil && e2 == nil
		},
		Forwarding: func() (string, error) {
			b, err := os.ReadFile(forwardingProc)
			return strings.TrimSpace(string(b)), err
		},
		LivePeers: func(ctx context.Context, iface string) ([]string, error) {
			out, err := exec.CommandContext(ctx, "wg", "show", iface, "dump").Output()
			defer clear(out) // the first line holds the private key
			return vpnhub.LivePeerKeys(out), err
		},
	}
}

// VPNHubSetupArgs are the arguments of ActionVPNHubSetup for checked settings.
func VPNHubSetupArgs(s vpnhub.Settings) []string {
	return []string{s.DNSName, s.Network.String(), fmt.Sprint(s.Port)}
}

// RegisterVPNActions adds the VPN actions, reading the host through h.
func RegisterVPNActions(r *Registry, h VPNHost) error {
	for _, d := range []Definition{
		{ID: ActionVPNHubSetup, Plan: h.planSetup, Inverse: h.inverse}, {ID: ActionVPNHubRemove, Plan: h.planRemove},
		{ID: ActionVPNMemberInvite, Plan: h.planInvite, Inverse: h.inverse}, {ID: ActionVPNMemberAdd, Plan: h.planMemberAdd, Inverse: h.inverse},
		{ID: ActionVPNMemberRemove, Plan: h.planMemberRemove, Inverse: h.inverse}, {ID: ActionVPNJoin, Plan: h.planJoin, Inverse: h.inverse},
		{ID: ActionVPNTakeOver, Plan: h.planTakeOver, Inverse: h.inverse},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	return nil
}

func (h VPNHost) statePath() string { return vpnPath(vpnhub.StatePath) }

func (h VPNHost) planSetup(args []string, _ []byte) (Plan, error) {
	if len(args) != 3 {
		return Plan{}, Argf("%s needs the DNS name of the hub, its network and its port (an empty network or port means the default)", ActionVPNHubSetup)
	}
	s, err := vpnhub.ParseSettings(args[0], args[1], args[2])
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	hub := vpnhub.NewHub(s)
	state, err := vpnhub.State{Hub: &hub}.Marshal()
	if err != nil {
		return Plan{}, err
	}
	sysctl, err := planFileWriteWith(FileArgs(vpnPath(vpnhub.SysctlPath)), []byte(vpnhub.SysctlContent), captureFile)
	if err != nil {
		return Plan{}, err
	}
	stateFile, err := planFileWriteWith(FileArgs(h.statePath()), state, captureFile)
	if err != nil {
		return Plan{}, err
	}
	port := h.Firewall.ufwPortPlan(true, &firewallState{Port: s.Port, Protocol: "udp", Reason: vpnhub.FirewallReason})
	svc, err := h.serviceUpPart()
	if err != nil {
		return Plan{}, err
	}
	parts := []recipePart{
		{vpnPartConfig, h.configPart([]string{stepVPNHub, "config-write", s.HubAddress().String(), fmt.Sprint(s.Port)}, s.Network)}, {vpnPartSysctl, sysctl}, {vpnPartForward, h.forwardPart()},
		{vpnPartRoute, h.routePart(s.Network, true)}, {vpnPartPort, port}, {vpnPartService, svc}, {vpnPartState, stateFile},
	}
	sentence := fmt.Sprintf("Make this host the hub of your own WireGuard network, reachable as %s. qhost makes the private key of the hub "+
		"on this host with wg genkey and keeps it only in %s (root only); it is never shown, journaled or logged. It turns on forwarding "+
		"of IPv4 in %s so that members reach each other through the hub, adds one ufw rule that forwards traffic only inside the network %s "+
		"(ufw keeps it; the forwarding policy of ufw and its before.rules and after.rules stay as they are), opens port %d (udp) in the "+
		"firewall with the reason %q, starts the interface %s as %s now and at every boot, and writes %s without any key. "+
		"The hub has the address %s. Undo takes all of it back.",
		s.DNSName, vpnhub.ConfigPath, vpnhub.SysctlPath, s.Network, s.Port, vpnhub.FirewallReason, vpnhub.Interface, vpnhub.Unit,
		vpnhub.StatePath, s.HubAddress().Addr())
	return composePlan(sentence, nil, parts), nil
}

// configPart makes the key and the configuration with the built-in step argv, of a hub or of a member. It refuses
// everything that would make it wrong or double: a hub or a membership already set up, a missing wireguard-tools, a
// network that overlaps a route, a configuration that is there.
func (h VPNHost) configPart(argv []string, network netip.Prefix) Plan {
	return Plan{
		Commands: []Command{{Argv: argv, Builtin: true}},
		Capture: func(context.Context) (json.RawMessage, error) {
			st, err := vpnhub.Read(h.statePath())
			switch {
			case err != nil:
				return nil, Refusef("%v", err)
			case st.Hub != nil:
				return nil, Refusef("this host is the hub %s already; remove it first with %s", st.Hub.DNSName, ActionVPNHubRemove)
			case st.Membership != nil:
				return nil, Refusef("this host is a member of the hub %s already", st.Membership.HubDNSName)
			case !h.WireGuardInstalled():
				return nil, Refusef("WireGuard is not installed: install the recipe wireguard first (wireguard-tools)")
			}
			if _, err := os.Lstat(vpnPath(vpnhub.ConfigPath)); !errors.Is(err, fs.ErrNotExist) {
				return nil, Refusef("%s exists already and is not overwritten; it may hold a key in use. Move it away or remove it yourself", vpnhub.ConfigPath)
			}
			routes, err := h.Routes()
			if err != nil {
				return nil, Refusef("the routes of this host cannot be read: %v", err)
			}
			if err := vpnhub.CheckOverlap(network, routes); err != nil {
				return nil, Refusef("%v", err)
			}
			return json.RawMessage(noFileState), nil
		},
		Check: func(context.Context) error {
			fi, err := os.Lstat(vpnPath(vpnhub.ConfigPath))
			if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
				return fmt.Errorf("%s is missing or not root-only (0600) after the change", vpnhub.ConfigPath)
			}
			return nil
		},
	}
}

type vpnForwardState struct {
	Was string `json:"was"`
}

// forwardPart turns forwarding on at once; the file in /etc/sysctl.d does it at boot. The undo returns the value the
// host had, so a host that forwarded before (Docker) keeps doing so.
func (h VPNHost) forwardPart() Plan {
	return Plan{
		Commands: []Command{{Argv: []string{"sysctl", "-w", forwardingKey + "=1"}}},
		Capture: func(context.Context) (json.RawMessage, error) {
			was, err := h.Forwarding()
			if err != nil || (was != "0" && was != "1") {
				return nil, Refusef("net.ipv4.ip_forward of this host cannot be read")
			}
			return json.Marshal(vpnForwardState{Was: was})
		},
		Check: func(context.Context) error {
			if now, err := h.Forwarding(); err != nil || now != "1" {
				return errors.New("net.ipv4.ip_forward is not 1 after the change")
			}
			return nil
		},
	}
}

func routeSpec(n netip.Prefix) []string {
	return []string{"route", "allow", "in", "on", vpnhub.Interface, "out", "on", vpnhub.Interface, "from", n.String(), "to", n.String()}
}

// routePart adds (add) or deletes the one ufw rule that forwards inside the network of the VPN, with its comment. ufw
// deletes a route rule as "ufw route delete allow ...": "ufw delete route ..." is invalid syntax there.
func (h VPNHost) routePart(n netip.Prefix, add bool) Plan {
	argv := append([]string{"ufw"}, routeSpec(n)...)
	if add {
		argv = append(argv, "comment", vpnhub.RouteComment)
	} else {
		argv = append([]string{"ufw", "route", "delete"}, routeSpec(n)[1:]...)
	}
	return Plan{
		Commands: []Command{{Argv: argv}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.Firewall.ufwLeads(ctx); err != nil {
				return nil, err
			}
			has, err := hasUFWRoute(h.Firewall.Env.FS, n)
			switch {
			case err != nil:
				return nil, Refusef("the rules of the firewall cannot be read: %v", err)
			case add && has:
				return nil, Refusef(vpnRouteBlocked, n, vpnhub.Interface)
			case !add && !has:
				return json.RawMessage(noFileState), nil // nothing to delete, as after a rule taken away by hand
			}
			return json.Marshal(vpnRouteState{Network: n.String()})
		},
		Check: func(context.Context) error {
			if has, err := hasUFWRoute(h.Firewall.Env.FS, n); err != nil || has != add {
				return fmt.Errorf("the forwarding rule of ufw for %s is not as wanted after the change", n)
			}
			return nil
		},
	}
}

type vpnRouteState struct {
	Network string `json:"network"`
}

// hasUFWRoute reads user.rules for the route rule that routePart makes, e.g.
//
//	### tuple ### route:allow any any 10.99.0.0/24 any 10.99.0.0/24 in_qhost0!out_qhost0
func hasUFWRoute(fsys fs.FS, n netip.Prefix) (bool, error) {
	data, err := fs.ReadFile(fsys, "etc/ufw/user.rules")
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) >= 10 && strings.Join(f[:3], " ") == "### tuple ###" && f[3] == "route:allow" &&
			f[6] == n.String() && f[8] == n.String() && f[9] == "in_"+vpnhub.Interface+"!out_"+vpnhub.Interface {
			return true, nil
		}
	}
	return false, nil
}

func (h VPNHost) serviceUpPart() (Plan, error) {
	p, err := recipeActions{rd: h.Services}.serviceUpPart(vpnhub.Unit)
	if err != nil {
		return Plan{}, err
	}
	check := p.plan.Check
	p.plan.Check = func(ctx context.Context) error {
		if err := check(ctx); err != nil {
			return err
		}
		if _, err := os.Stat(vpnPath("/sys/class/net/" + vpnhub.Interface)); err != nil {
			return fmt.Errorf("the interface %s does not exist after the start", vpnhub.Interface)
		}
		return nil
	}
	return p.plan, nil
}

// portOrSkip opens or closes the port of the hub like the firewall action, but passes over a port that is open or
// closed already, as after a rule taken away by hand or one an admin made before a takeover: nothing changes then and
// no other rule is touched. skipped says, after the capture, that it passed over the port.
func (h VPNHost) portOrSkip(open bool, port int) (p Plan, skipped func() bool) {
	p = h.Firewall.ufwPortPlan(open, &firewallState{Port: port, Protocol: "udp", Reason: vpnhub.FirewallReason})
	capture, resolve, seal, check := p.Capture, p.Resolve, p.Seal, p.Check
	missing := false // the port is as wanted already
	p.Capture = func(ctx context.Context) (json.RawMessage, error) {
		if err := h.Firewall.ufwLeads(ctx); err != nil {
			return nil, err
		}
		ports, err := ufwPorts{h.Firewall.Env}.openPorts()
		if err != nil {
			return nil, Refusef("the rules of the firewall cannot be read: %v", err)
		}
		if slices.ContainsFunc(ports, func(o hostfirewall.OpenPort) bool { return o.Port == port && o.Protocol == "udp" }) == open {
			missing = true
			return json.RawMessage(noFileState), nil
		}
		missing = false
		return capture(ctx)
	}
	p.Resolve = func(ctx context.Context) ([]Command, error) {
		if missing {
			return nil, nil
		}
		return resolve(ctx)
	}
	p.Seal = func(ctx context.Context) (json.RawMessage, error) {
		if missing {
			return json.RawMessage(noFileState), nil
		}
		return seal(ctx)
	}
	p.Check = func(ctx context.Context) error {
		if missing {
			return nil
		}
		return check(ctx)
	}
	return p, func() bool { return missing }
}

// inverse takes a setup back: the inverse of every part, last part first.
func (h VPNHost) inverse(prev json.RawMessage) (Plan, error) {
	var js recipeJournalState
	if err := decodeState(prev, &js); err != nil {
		return Plan{}, err
	}
	plan := Plan{PartialSteps: true, Sentence: "Take the VPN change back: restore the previous state of what it changed, in reverse order. " +
		"A private key that it made is deleted with its configuration."}
	var checks []func(context.Context) error
	for i := len(js.Parts) - 1; i >= 0; i-- {
		p, err := h.inversePart(js.Parts[i])
		if err != nil {
			return Plan{}, err
		}
		plan.Commands = append(plan.Commands, p.Commands...)
		plan.Live = plan.Live || p.Live
		plan.Redact = append(plan.Redact, p.Redact...)
		if p.Check != nil {
			checks = append(checks, p.Check)
		}
	}
	plan.Check = func(ctx context.Context) error {
		for _, c := range checks {
			if err := c(ctx); err != nil {
				return err
			}
		}
		return nil
	}
	return plan, nil
}

func (h VPNHost) inversePart(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case vpnPartConfig:
		return Plan{Commands: []Command{removeFileCommand(vpnFileConfig)}}, nil
	case vpnPartSysctl, vpnPartState:
		return inverseFileWrite(ps.State)
	case vpnPartForward:
		var st vpnForwardState
		if err := decodeState(ps.State, &st); err != nil || (st.Was != "0" && st.Was != "1") {
			return Plan{}, errors.New("the recorded state of the forwarding is not usable")
		}
		if st.Was == "1" {
			return Plan{}, nil
		}
		return Plan{Commands: []Command{{Argv: []string{"sysctl", "-w", forwardingKey + "=0"}}}}, nil
	case vpnPartRoute:
		var st vpnRouteState
		if string(ps.State) == noFileState {
			return Plan{}, nil
		}
		n, err := decodeVPNNetwork(ps.State, &st)
		if err != nil {
			return Plan{}, err
		}
		return h.routePart(n, false), nil
	case vpnPartPort:
		return h.inversePort(ps.State)
	case vpnPartPeerConfig, vpnPartPeerLive:
		return inversePeer(ps)
	case vpnPartService:
		ps.Kind = partServiceUp // the part is the generic one that turned the unit on
		return recipeActions{rd: h.Services}.inverseService(ps)
	}
	return h.inverseTakeOverPart(ps)
}

func decodeVPNNetwork(raw json.RawMessage, st *vpnRouteState) (netip.Prefix, error) {
	if err := decodeState(raw, st); err != nil {
		return netip.Prefix{}, err
	}
	n, err := vpnhub.CheckNetwork(st.Network)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("the recorded network cannot be restored: %w", err)
	}
	return n, nil
}

func removeFileCommand(kind string) Command {
	return Command{Argv: []string{stepVPNHub, "remove-file", kind}, Builtin: true}
}

// planRemove removes the hub the state file names. The plan reads that file (readable for the group qhost), so the
// commands name the real network and port; the capture reads it again and refuses a hub that changed since.
func (h VPNHost) planRemove(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments: it removes the hub that %s names", ActionVPNHubRemove, vpnhub.StatePath)
	}
	st, err := vpnhub.Read(h.statePath())
	if err != nil {
		return Plan{}, Refusef("%v", err)
	}
	if st.Hub == nil {
		return Plan{}, Refusef("this host is not the hub of a WireGuard network; there is nothing to remove")
	}
	s, err := st.Hub.Settings()
	if err != nil {
		return Plan{}, Refusef("%v", err)
	}
	same := func(context.Context) (json.RawMessage, error) {
		if now, err := vpnhub.Read(h.statePath()); err != nil || now.Hub == nil || *now.Hub != *st.Hub {
			return nil, Refusef("%s changed since the plan was made; start again", vpnhub.StatePath)
		}
		return json.RawMessage(noFileState), nil
	}
	down := Plan{
		Commands: []Command{{Argv: []string{"systemctl", "disable", "--now", "--", vpnhub.Unit}}},
		Capture:  same,
		Check: func(ctx context.Context) error {
			sv, err := h.Services.Show(ctx, vpnhub.Unit)
			if errors.Is(err, hostservices.ErrNotFound) || (err == nil && sv.Active == "inactive") {
				return nil
			}
			return fmt.Errorf("%s still runs after it was turned off", vpnhub.Unit)
		},
	}
	gone := func(kind string, notReversible string) Plan {
		path, _ := vpnFilePath(kind)
		return Plan{Commands: []Command{removeFileCommand(kind)}, NotReversible: notReversible,
			Check: func(context.Context) error {
				if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
					return fmt.Errorf("%s is still there after the change", path)
				}
				return nil
			}}
	}
	port, portPart := h.removePortPart(*st.Hub)
	parts := append([]recipePart{{vpnPartService, down}, {vpnPartRoute, h.routePart(s.Network, false)}}, portPart...)
	parts = append(parts, []recipePart{
		{vpnPartSysctl, gone(vpnFileSysctl, "")},
		{vpnPartConfig, gone(vpnFileConfig, "the private key of the hub is deleted with its configuration and not kept; setting the hub up "+
			"again makes a new key, which every member has to learn")},
		{vpnPartState, gone(vpnFileState, "")},
	}...)
	sentence := fmt.Sprintf("Remove the WireGuard hub %s from this host: stop and turn off %s, delete the ufw forwarding rule for %s, %s, "+
		"and delete %s, %s (with the private key of the hub) and %s. Forwarding of IPv4 stays on, since other services may need it. "+
		"Members can no longer connect, and a new hub makes a new key.",
		st.Hub.DNSName, vpnhub.Unit, s.Network, port, vpnhub.SysctlPath, vpnhub.ConfigPath, vpnhub.StatePath)
	return composePlan(sentence, nil, parts), nil
}

// removePortPart closes the port of the hub, unless a rule opened it before qhost took the hub over; it returns what
// happens to the port in words for the sentence.
func (h VPNHost) removePortPart(hub vpnhub.Hub) (string, []recipePart) {
	if hub.PortKept {
		return fmt.Sprintf("leave port %d (udp) open, since a rule opened it before qhost took the hub over", hub.Port), nil
	}
	closePort, _ := h.portOrSkip(false, hub.Port)
	return fmt.Sprintf("close port %d (udp) in the firewall", hub.Port), []recipePart{{vpnPartPort, closePort}}
}
