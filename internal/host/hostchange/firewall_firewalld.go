package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// Where firewalld leads the firewall, firewall.open and firewall.close change the default zone of firewalld twice: in
// the running firewall and in the permanent configuration that firewalld loads when it starts, so that a restart loses
// nothing. qhost never reloads firewalld, which would drop what others changed in the running firewall only. firewalld
// has no comment per rule, so the reason goes into hostfirewall.ReasonsFile, the file of the reason actions. A change
// records the zone, the configurations it changed and the reason the file held before, so that its undo takes back
// exactly that.

// The firewalls the actions lead.
const (
	fwUFW       = "ufw"
	fwFirewalld = "firewalld"
)

// The two configurations of firewalld.
const (
	layerRuntime   = "runtime"
	layerPermanent = "permanent"
)

// zonePlaceholder stands for the default zone in a preview, which is read as root only; firewall-cmd refuses it.
const zonePlaceholder = "<default-zone>"

// firewalldState is the part of firewallState that only firewalld has. Layers are the configurations the change
// touched, Kept the reason the file held for the port before an opening, which the undo writes back, and Reasons the
// file of reasons before the change, nil when the change leaves it as it is, and Table the file of the table of the
// firewall for containers before the change while it is set up (firewall_table.go).
type firewalldState struct {
	Zone string `json:"zone,omitempty"`
	// Service is the service of the zone the closing removes instead of a port: ssh, once SSH left the port it opens.
	Service string     `json:"service,omitempty"`
	Layers  []string   `json:"layers,omitempty"`
	Kept    string     `json:"kept_reason,omitempty"`
	Reasons *fileState `json:"reasons,omitempty"`
	Table   *fileState `json:"table,omitempty"`
}

func firewalldOpenSentence(port int, proto, reason string) string {
	return fmt.Sprintf("Open port %d (%s) in the firewall for everyone. firewalld leads this host, so qhost runs firewall-cmd to add the port "+
		"to the default zone of firewalld, once in the running firewall and once in its permanent configuration, so that a restart keeps it. "+
		"firewalld has no comment per rule, so qhost saves the reason %q in %s. Then it writes the list of open ports to %s. "+
		"Whatever listens on this port can be reached from the internet afterwards. Undo closes the port again.",
		port, proto, reason, hostfirewall.ReasonsFile, hostfirewall.PortsFile)
}

func firewalldCloseSentence(port int, proto string) string {
	return fmt.Sprintf("Close port %d (%s) in the firewall: firewalld leads this host, so qhost runs firewall-cmd to remove the port from "+
		"the default zone of firewalld, in the running firewall and in its permanent configuration, removes its reason from %s and then "+
		"writes the list of open ports to %s. Where the service ssh of the zone opens the port, qhost removes that service instead. "+
		"Whatever listens on this port can no longer be reached from the internet, unless another service of the zone opens it; qhost "+
		"does not change other services. The port of the SSH server is never closed. "+
		"Undo opens the port again with the same reason.", port, proto, hostfirewall.ReasonsFile, hostfirewall.PortsFile)
}

// firewalldCommand adds or removes the port spec, such as 8080/tcp, or the service in one configuration of the zone.
func firewalldCommand(zone, layer string, open bool, kind, spec string) Command {
	op := "--remove-" + kind + "="
	if open {
		op = "--add-" + kind + "="
	}
	argv := []string{hostfirewall.FirewallCmd}
	if layer == layerPermanent {
		argv = append(argv, "--permanent")
	}
	return Command{Argv: append(argv, "--zone="+zone, op+spec)}
}

// firewalldCommands change the configurations the capture chose; before it, the preview names both.
func (c *firewallChange) firewalldCommands() []Command {
	zone, layers := c.st.Zone, c.st.Layers
	if zone == "" {
		zone = zonePlaceholder
	}
	if len(layers) == 0 {
		layers = []string{layerRuntime, layerPermanent}
	}
	kind := "port"
	if c.st.Service != "" {
		kind = "service"
	}
	var cmds []Command
	for _, l := range layers {
		cmds = append(cmds, firewalldCommand(zone, l, c.open, kind, c.st.entry()))
	}
	return cmds
}

// entry is what the change adds to or removes from the zone: the port or the service.
func (st firewallState) entry() string {
	if st.Service != "" {
		return st.Service
	}
	return strconv.Itoa(st.Port) + "/" + st.Protocol
}

func (c *firewallChange) reasonsCommand() Command {
	content := c.wantReasons
	if content == nil {
		content = hostfirewall.ReasonsFileContent(nil)
	}
	in, _ := json.Marshal(writeInput{Content: content})
	return Command{Argv: []string{stepFileWrite, c.h.reasonsPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel}
}

// firewalldPorts reads the ports of the zone in the running firewall and in the permanent configuration.
func (h FirewallHost) firewalldPorts(ctx context.Context, zone string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, l := range []string{layerRuntime, layerPermanent} {
		ports, err := hostfirewall.FirewalldPorts(ctx, h.Env, zone, l == layerPermanent)
		if err != nil {
			return nil, err
		}
		out[l] = ports
	}
	return out, nil
}

// captureFirewalld refuses what cannot be done and chooses the configurations to change: an opening those that lack
// the port, a closing those that hold it. An undo keeps to the configurations its change touched.
func (c *firewallChange) captureFirewalld(ctx context.Context) error {
	st := c.st
	if _, err := os.Stat(c.h.Root + reasonsDir); err != nil {
		return Refusef("%s does not exist; qhost does not create it. It keeps the reasons of ports there, since firewalld has no comment per rule", reasonsDir)
	}
	undo := len(st.Layers) > 0
	if !undo {
		zone, err := hostfirewall.FirewalldDefaultZone(ctx, c.h.Env)
		if err != nil {
			return Refusef("the default zone of firewalld cannot be read: %v", err)
		}
		st.Zone = zone
	}
	ports, err := c.h.firewalldPorts(ctx, st.Zone)
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	entries, err := c.zoneEntries(ctx, ports, undo)
	if err != nil {
		return err
	}
	layers := c.layersToChange(entries, undo)
	// A file of another format or a damaged one is never overwritten.
	reasons, _, err := hostfirewall.ReadReasons(c.h.Env.FS)
	if err != nil {
		return Refusef("%v; qhost leaves it as it is", err)
	}
	current := hostfirewall.ReasonOf(reasons, st.Protocol, st.Port)
	want := st.Kept
	switch {
	case c.open && len(layers) == 0:
		return Refusef("port %d (%s) is already open in the zone %s of firewalld; its reason is %q", st.Port, st.Protocol, st.Zone, current)
	case c.open:
		st.Kept, want = current, st.Reason
	case len(layers) == 0:
		return Refusef("nothing to close: the zone %s of firewalld does not list port %d (%s); qhost does not close a port that a service "+
			"of the zone other than ssh opens", st.Zone, st.Port, st.Protocol)
	default:
		if err := c.h.refuseSSHPort(ctx, st.Port); err != nil {
			return err
		}
		st.Reason = current
	}
	st.Layers = layers
	if err := c.firewalldFiles(ports[layerRuntime], reasons, current, want); err != nil {
		return err
	}
	st.Rules = nil
	return nil
}

// refuseRange refuses a port that a range of the zone holds: firewalld would add no port of its own, and removing the
// port would split the range, which qhost did not make. An undo looks at the configurations its change touched only.
func (c *firewallChange) refuseRange(ports map[string][]string) error {
	st := c.st
	if c.pastRanges || st.Service != "" {
		return nil
	}
	var in []string
	for _, l := range []struct{ layer, name string }{{layerRuntime, "running firewall"}, {layerPermanent, "permanent configuration"}} {
		r := hostfirewall.FirewalldRangeOf(ports[l.layer], st.Port, st.Protocol)
		if r != "" && (len(st.Layers) == 0 || slices.Contains(st.Layers, l.layer)) {
			in = append(in, r+" in the "+l.name)
		}
	}
	switch {
	case len(in) == 0:
		return nil
	case c.open:
		return Refusef("port %d (%s) is already open in the zone %s of firewalld as part of a range (%s); qhost leaves the range as it is",
			st.Port, st.Protocol, st.Zone, strings.Join(in, ", "))
	}
	return Refusef("a range of the zone %s of firewalld opens port %d (%s): %s; qhost never splits a range, so change it in firewalld yourself",
		st.Zone, st.Port, st.Protocol, strings.Join(in, ", "))
}

// layersToChange are the configurations whose port differs from what the change wants; an undo keeps to the
// configurations its change touched.
func (c *firewallChange) layersToChange(ports map[string][]string, undo bool) []string {
	key := c.st.entry()
	var layers []string
	for _, l := range []string{layerRuntime, layerPermanent} {
		if slices.Contains(ports[l], key) != c.open && (!undo || slices.Contains(c.st.Layers, l)) {
			layers = append(layers, l)
		}
	}
	return layers
}

// firewalldFiles makes the list of open ports and the file of reasons as they are after the change and records both
// files before it. The list holds the ports of the running firewall.
func (c *firewallChange) firewalldFiles(running []string, reasons []hostfirewall.PortReason, current, want string) error {
	st := c.st
	at := slices.IndexFunc(reasons, func(r hostfirewall.PortReason) bool { return r.Port == st.Port && r.Protocol == st.Protocol })
	if at >= 0 {
		reasons = slices.Delete(reasons, at, at+1)
	}
	if want != "" {
		reasons = append(reasons, hostfirewall.PortReason{Port: st.Port, Protocol: st.Protocol, Reason: want})
	}
	st.Reasons, c.wantReasons = nil, nil
	if want != current {
		c.wantReasons = hostfirewall.ReasonsFileContent(reasons)
		rs, err := captureFile(c.h.reasonsPath())
		if err != nil {
			return err
		}
		st.Reasons = &rs
	}
	key := strconv.Itoa(st.Port) + "/" + st.Protocol
	open := slices.Contains(running, key)
	if st.Service == "" && slices.Contains(st.Layers, layerRuntime) {
		open = c.open
	}
	running = slices.DeleteFunc(slices.Clone(running), func(p string) bool { return p == key })
	if open {
		running = append(running, key)
	}
	// The list says that the firewall for containers is on while the table of qhost is set up.
	if err := c.captureTable(running); err != nil {
		return err
	}
	c.want = hostfirewall.PortsFileContent(hostfirewall.FirewalldOpenPorts(running, reasons), c.st.Table != nil)
	if _, _, err := hostfirewall.ReadPortsFile(c.h.listPath()); err != nil {
		return Refusef("%v; qhost leaves it as it is", err)
	}
	var err error
	if st.File, err = captureFile(c.h.listPath()); err != nil {
		return err
	}
	return nil
}

// checkFirewalld checks the configurations the change touched and, once resolved, the file of reasons.
func (c *firewallChange) checkFirewalld(ctx context.Context) error {
	st, read := c.st, c.h.firewalldPorts
	if st.Service != "" {
		read = c.h.firewalldServices
	}
	ports, err := read(ctx, st.Zone)
	if err != nil {
		return err
	}
	key, state := st.entry(), "closed"
	if c.open {
		state = "open"
	}
	for _, l := range st.Layers {
		if slices.Contains(ports[l], key) != c.open {
			return fmt.Errorf("the %s configuration of the zone %s of firewalld does not show port %d (%s) %s after the change",
				l, st.Zone, st.Port, st.Protocol, state)
		}
	}
	if c.wantReasons == nil {
		return nil
	}
	if got, err := os.ReadFile(c.h.reasonsPath()); err != nil || string(got) != string(c.wantReasons) {
		return fmt.Errorf("%s does not hold the reasons after the change", hostfirewall.ReasonsFile)
	}
	return nil
}

// checkRecordedFirewalld refuses a recorded state whose parts of firewalld cannot be taken back: an unknown
// firewall, a zone firewall-cmd could take for an option, unknown configurations or a file of reasons of another path.
func (h FirewallHost) checkRecordedFirewalld(st firewallState) error {
	bad := errors.New("the recorded state of firewalld is not usable")
	switch st.Firewall {
	case fwUFW:
		if st.firewalldState.Zone+st.Service != "" || len(st.Layers) > 0 || st.Kept != "" || st.Reasons != nil {
			return bad
		}
		return nil
	case fwFirewalld:
	default:
		return bad
	}
	if !hostfirewall.ValidZone(st.Zone) || !validLayers(st.Layers) || !validClosedService(st) {
		return bad
	}
	if st.Kept != "" {
		if _, err := checkFirewallReason(st.Kept); err != nil {
			return fmt.Errorf("the recorded reason cannot be restored: %w", err)
		}
	}
	if st.Reasons != nil && (checkFileState(*st.Reasons) != nil || st.Reasons.Path != h.reasonsPath()) {
		return fmt.Errorf("the recorded state of %s is not usable", hostfirewall.ReasonsFile)
	}
	return nil
}

// checkRecordedTableFile refuses a recorded file of the table that is not the one of this host or not of firewalld.
func (h FirewallHost) checkRecordedTableFile(st firewallState) error {
	if st.Table != nil && (st.Firewall != fwFirewalld || checkFileState(*st.Table) != nil || st.Table.Path != h.tablePath()) {
		return fmt.Errorf("the recorded state of %s is not usable", hostfirewall.ContainerTableFile)
	}
	return nil
}

// validLayers says layers names one or both configurations of firewalld, each once.
func validLayers(layers []string) bool {
	return slices.Equal(layers, []string{layerRuntime}) || slices.Equal(layers, []string{layerPermanent}) ||
		slices.Equal(layers, []string{layerRuntime, layerPermanent})
}
