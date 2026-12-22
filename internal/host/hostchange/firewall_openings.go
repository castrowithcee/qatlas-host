package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// openingsChange opens several ports for everyone as one change, or closes them again as its undo, in the firewall that
// leads the host and the way firewall.open does for one: with a reason, the list of open ports and the firewall for
// containers. It only adds rules, so no connection that is possible before it is cut by it.

// opening is one port or range that the change opened. Layers are the configurations of firewalld it was added to and
// Kept the reason the file of reasons held for the port before.
type opening struct {
	Port   string   `json:"port"`
	Reason string   `json:"reason"`
	Layers []string `json:"layers,omitempty"`
	Kept   string   `json:"kept_reason,omitempty"`
}

func (o opening) allow() hostfirewall.Allow {
	a, _ := hostfirewall.ParseAllow(o.Port)
	return a
}

// openingsState is the journaled state: what the change added, and the files before it that exist or that it writes.
type openingsState struct {
	Firewall string      `json:"firewall"`
	Zone     string      `json:"zone,omitempty"`
	Openings []opening   `json:"openings"`
	List     *fileState  `json:"list,omitempty"`
	Reasons  *fileState  `json:"reasons,omitempty"`
	Rules    []fileState `json:"rules,omitempty"`
	Table    *fileState  `json:"table,omitempty"`
}

// openingsChange is one run. todo is what its commands open or close; list and table are the files after it, nil while
// they stay, and reasons is the step that writes the file of reasons. containers says that the block of the firewall for
// containers is on. stay are the ports an undo leaves open, because SSH needs them, and gone the openings that are closed
// already, as after an undo that stopped halfway.
type openingsChange struct {
	h           FirewallHost
	open        bool
	st          *openingsState
	todo        []opening
	list, table []byte
	reasons     *Command
	wantReasons []byte
	containers  bool
	stay        []string
	gone        []opening
}

func (c *openingsChange) portCommands() []Command {
	var out []Command
	for _, o := range c.todo {
		a := o.allow()
		switch {
		case c.st.Firewall == fwFirewalld:
			layers, zone := o.Layers, c.st.Zone
			if zone == "" { // the preview, before the capture read the zone
				layers, zone = []string{layerRuntime, layerPermanent}, zonePlaceholder
			}
			for _, l := range layers {
				out = append(out, firewalldCommand(zone, l, c.open, "port", a.FirewalldSpec()))
			}
		case c.open:
			out = append(out, Command{Argv: []string{"ufw", "allow", a.String(), "comment", o.Reason}})
		default:
			out = append(out, Command{Argv: []string{"ufw", "--force", "delete", "allow", a.String()}})
		}
	}
	return out
}

func writeStep(path string, content []byte) Command {
	in, _ := json.Marshal(writeInput{Content: content})
	return Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: in, SecretLabel: contentLabel}
}

func (c *openingsChange) commands() []Command {
	cmds := c.portCommands()
	if c.list != nil {
		cmds = append(cmds, writeStep(c.h.listPath(), c.list))
	}
	if c.reasons != nil {
		cmds = append(cmds, *c.reasons)
	}
	if c.containers {
		cmds = append(cmds, c.h.blockCommands(blockWrite)...)
	}
	if c.table != nil {
		cmds = append(cmds, c.h.tableCommands(c.table)...)
	}
	return cmds
}

// preview names every step that Resolve may return.
func (c *openingsChange) preview() []Command {
	cmds := append(c.portCommands(), writeStep(c.h.listPath(), hostfirewall.PortsFileContent(nil, false)))
	if c.st.Firewall == fwFirewalld {
		cmds = append(cmds, writeStep(c.h.reasonsPath(), hostfirewall.ReasonsFileContent(nil)))
	}
	return cmds
}

// captureOpen refuses what cannot be opened as asked and records the state before. reason is why a port was open.
func (c *openingsChange) captureOpen(ctx context.Context, reason func(hostfirewall.Allow) string) (json.RawMessage, error) {
	h := c.h
	kind, err := h.backend(ctx)
	if err != nil {
		return nil, turnOnFirst(err)
	}
	if kind != c.st.Firewall {
		return nil, Refusef("this change is for %s, but %s leads the firewall of this host now, so qhost changes nothing", c.st.Firewall, kind)
	}
	view, err := h.openingView(ctx, kind, "")
	if err != nil {
		return nil, err
	}
	ssh, err := h.sshPortsHere(ctx)
	if err != nil {
		return nil, err
	}
	c.st.Zone = view.zone
	for i := range c.todo {
		o := &c.todo[i]
		v := view.judge(o.allow(), ssh)
		switch {
		case v.present:
			return nil, Refusef("%s is already open for everyone. Nothing was changed", o.Port)
		case v.problem != "":
			return nil, Refusef("%s is not opened: %s. Nothing was changed", o.Port, v.problem)
		case v.clash != "":
			return nil, Refusef("%s overlaps with %s of the same run, and firewalld would merge both. Leave one of them out. Nothing was changed", o.Port, v.clash)
		}
		view.plan(o.allow())
		o.Reason = reason(o.allow())
		if kind == fwFirewalld {
			o.Layers = v.layers
		}
	}
	if err := c.filesAfter(view); err != nil {
		return nil, err
	}
	for f, content := range map[*fileState][]byte{c.st.List: c.list, c.st.Reasons: c.wantReasons} {
		if f != nil {
			f.writes(ctx, content)
		}
	}
	c.st.Openings = slices.Clone(c.todo)
	return json.Marshal(c.st)
}

// sshPortsHere are the ports of the SSH server; without them nothing can tell which port the admin needs.
func (h FirewallHost) sshPortsHere(ctx context.Context) ([]int, error) {
	ports, err := h.SSHPorts(ctx)
	if err != nil || len(ports) == 0 {
		return nil, Refusef("qhost cannot read the port of the SSH server (sshd -T), so it cannot be sure which port you log in with and changes nothing")
	}
	return ports, nil
}

// filesAfter makes the files as they are after the change and, for an opening, records them before it.
func (c *openingsChange) filesAfter(view openingView) error {
	if c.st.Firewall == fwFirewalld {
		return c.firewalldFilesAfter(view.running)
	}
	files, on, err := c.h.readBlockFiles()
	if err != nil {
		return err
	}
	rules, err := hostfirewall.ReadUFWRules(c.h.Env.FS)
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	c.containers = on
	if on && c.open {
		c.st.Rules = files
	}
	ports := hostfirewall.OpenPorts(rules)
	for _, o := range c.todo {
		a := o.allow()
		if a.Low != a.High {
			continue // the list names single ports only
		}
		ports = slices.DeleteFunc(ports, func(p hostfirewall.OpenPort) bool { return p.Port == a.Low && p.Protocol == a.Protocol })
		if c.open {
			ports = append(ports, hostfirewall.OpenPort{Port: a.Low, Protocol: a.Protocol, Reason: o.Reason})
		}
	}
	return c.listAfter(ports, on)
}

func (c *openingsChange) firewalldFilesAfter(running []string) error {
	reasons, err := c.reasonsAfter()
	if err != nil {
		return err
	}
	running = slices.Clone(running)
	for _, o := range c.todo {
		spec := o.allow().FirewalldSpec()
		if !slices.Contains(o.Layers, layerRuntime) {
			continue
		}
		running = slices.DeleteFunc(running, func(p string) bool { return p == spec })
		if c.open {
			running = append(running, spec)
		}
	}
	table, _, on, err := c.h.readTable()
	if err != nil {
		return err
	}
	if on {
		if c.open {
			c.st.Table = &table
		}
		c.table = hostfirewall.ContainerTableContent(hostfirewall.FirewalldOpenPorts(running, nil))
	}
	return c.listAfter(hostfirewall.FirewalldOpenPorts(running, reasons), on)
}

// reasonsAfter returns the reasons after the change and plans the step that writes them, if any changes. A range has no
// place in that file, which names single ports.
func (c *openingsChange) reasonsAfter() ([]hostfirewall.PortReason, error) {
	reasons, _, err := hostfirewall.ReadReasons(c.h.Env.FS)
	if err != nil {
		return nil, Refusef("%v. qhost leaves it as it is", err)
	}
	changed := false
	for i, o := range slices.Concat(c.todo, c.gone) {
		a := o.allow()
		if a.Low != a.High {
			continue
		}
		current, want := hostfirewall.ReasonOf(reasons, a.Protocol, a.Low), o.Kept
		if c.open {
			c.todo[i].Kept, want = current, o.Reason
		}
		if want == current || i >= len(c.todo) && current != o.Reason {
			continue
		}
		changed = true
		reasons = slices.DeleteFunc(reasons, func(r hostfirewall.PortReason) bool { return r.Port == a.Low && r.Protocol == a.Protocol })
		if want != "" {
			reasons = append(reasons, hostfirewall.PortReason{Port: a.Low, Protocol: a.Protocol, Reason: want})
		}
	}
	if !changed {
		return reasons, nil
	}
	if _, err := os.Stat(c.h.Root + reasonsDir); err != nil {
		return nil, Refusef("%s does not exist, and qhost does not create it. It keeps the reasons of ports there, since firewalld has no comment per rule", reasonsDir)
	}
	if c.open {
		before, err := captureFile(c.h.reasonsPath())
		if err != nil {
			return nil, err
		}
		c.st.Reasons = &before
	}
	c.wantReasons = hostfirewall.ReasonsFileContent(reasons)
	step := writeStep(c.h.reasonsPath(), c.wantReasons)
	c.reasons = &step
	return reasons, nil
}

// listAfter makes the list of open ports where its folder exists, as turning the firewall on does.
func (c *openingsChange) listAfter(ports []hostfirewall.OpenPort, containers bool) error {
	path := c.h.listPath()
	if _, err := os.Stat(c.h.Root + firewallDir); err != nil {
		return nil
	}
	if _, _, err := hostfirewall.ReadPortsFile(path); err != nil {
		return Refusef("%v. qhost leaves it as it is", err)
	}
	if c.open {
		before, err := captureFile(path)
		if err != nil {
			return err
		}
		c.st.List = &before
	}
	c.list = hostfirewall.PortsFileContent(sortedPorts(ports), containers)
	return nil
}

// seal records the files as they are now and, after a command that failed, only the openings that were made, so that
// taking them back touches nothing else.
func (c *openingsChange) seal(ctx context.Context) (json.RawMessage, error) {
	view, err := c.h.openingView(ctx, c.st.Firewall, c.st.Zone)
	if err != nil {
		return nil, err
	}
	var made []opening
	for _, o := range c.todo {
		layers := view.holds(o)
		if len(layers) == 0 {
			continue
		}
		if c.st.Firewall == fwFirewalld {
			o.Layers = layers
		}
		made = append(made, o)
	}
	c.st.Openings = made
	for _, f := range []*fileState{c.st.List, c.st.Reasons} {
		if f == nil {
			continue
		}
		after, err := resultOf(f.Path)
		if err != nil {
			return nil, err
		}
		f.After = &after
	}
	return json.Marshal(c.st)
}

// check reads the firewall and the files again. Without files, after a restore, only the firewall counts.
func (c *openingsChange) check(ctx context.Context) error {
	view, err := c.h.openingView(ctx, c.st.Firewall, c.st.Zone)
	if err != nil {
		return err
	}
	for _, o := range c.todo {
		got := view.holds(o)
		switch want := max(len(o.Layers), 1); {
		case c.open && len(got) != want:
			return fmt.Errorf("the firewall does not show %s open for everyone after the change", o.Port)
		case !c.open && len(got) > 0:
			return fmt.Errorf("the firewall still opens %s after the change", o.Port)
		}
	}
	for path, want := range map[string][]byte{c.h.listPath(): c.list, c.h.reasonsPath(): c.wantReasons} {
		if want == nil {
			continue
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != string(want) {
			return fmt.Errorf("%s does not hold what it must after the change", strings.TrimPrefix(path, c.h.Root))
		}
	}
	if c.containers {
		return c.h.checkBlockFiles()
	}
	if c.table != nil {
		return c.h.checkTable(ctx, c.table)
	}
	return nil
}

// turnOnFirst names the way out when no firewall that qhost leads is on.
func turnOnFirst(err error) error {
	var ref *RefusedError
	if !errors.As(err, &ref) {
		return err
	}
	return Refusef("%s. Where no firewall is on, run 'sudo qhost host apply %s --confirm', confirm it from a new login and then repeat this step", ref.Msg, ActionFirewallEnable)
}
