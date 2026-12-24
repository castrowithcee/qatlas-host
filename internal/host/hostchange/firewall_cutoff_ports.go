package hostchange

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// cutOffPort completes the state of an opening (open) or a closing that did not finish. While the port differs from
// before, the undo of a change that ran to its end is right: it changes the port where that is still needed and writes
// the rest for the ports that are open then. Once the port is as before, the files follow (portBack).
func (h FirewallHost) cutOffPort(open bool) func(context.Context, *firewallState) error {
	return func(ctx context.Context, st *firewallState) error {
		if err := st.settleFiles(); err != nil {
			return err
		}
		if st.Table != nil {
			if err := st.Table.settle(nil); err != nil {
				return err
			}
		}
		st.PortBack = h.portAsBefore(ctx, st, open)
		return nil
	}
}

// portAsBefore says that the change of the port does not stand. Rules that cannot be read count as changed: the undo
// refuses them.
func (h FirewallHost) portAsBefore(ctx context.Context, st *firewallState, open bool) bool {
	if st.Firewall == fwFirewalld {
		read := h.firewalldPorts
		if st.Service != "" {
			read = h.firewalldServices
		}
		ports, err := read(ctx, st.Zone)
		return err == nil && !slices.ContainsFunc(st.Layers, func(l string) bool { return slices.Contains(ports[l], st.entry()) == open })
	}
	ports, err := ufwPorts{h.Env}.openPorts()
	if err != nil {
		return false
	}
	at := (&firewallChange{st: st}).indexIn(ports)
	if open {
		return at < 0 || ports[at].Reason != st.Reason
	}
	return at >= 0
}

// portBack is the rest of the undo when the port is as before: the recorded files return, and the firewall for
// containers follows the rules as they are.
func (h FirewallHost) portBack(st firewallState) (Plan, error) {
	files := []fileState{st.File}
	if st.Reasons != nil {
		files = append(files, *st.Reasons)
	}
	cmds, err := restoreFiles(files)
	if err != nil {
		return Plan{}, err
	}
	if len(st.Rules) > 0 {
		cmds = append(cmds, h.blockCommands(blockWrite)...)
	}
	table, err := h.restoreTable(st.Table)
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: port %d (%s) is as it was before, so only the files written along with it return.", st.Port, st.Protocol),
		Commands: append(cmds, table...),
	}, err
}

func restoreFiles(files []fileState) ([]Command, error) {
	var cmds []Command
	for _, f := range files {
		cmd, err := restoreCommand(f)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}
	return cmds, nil
}

// cutOffFrom: the rule of an opening is not there, or that of a closing is there still or again.
func (h FirewallHost) cutOffFrom(open bool) func(context.Context, *fromRule) error {
	return func(_ context.Context, r *fromRule) error {
		rules, err := h.readFromRules()
		if err != nil {
			return nil // the undo refuses it
		}
		cur, found := findFromRule(rules, *r)
		if open && (!found || cur.Reason != r.Reason) || !open && found {
			return errNothingStands
		}
		return nil
	}
}

// cutOffContainers completes the state of a firewall for containers that was not set up to its end. The undo of ufw
// reads the host itself and only has to know when it has nothing to do.
func (h FirewallHost) cutOffContainers(ctx context.Context, st *containerState) error {
	if st.Firewall == fwFirewalld {
		return h.cutOffTable(ctx, st)
	}
	_, on, err := h.readBlockFiles()
	rules, rulesErr := hostfirewall.ReadUFWRules(h.Env.FS)
	if err != nil || rulesErr != nil {
		return nil // the undo refuses it
	}
	open := hostfirewall.OpenPorts(rules)
	if on || h.checkChains(ctx, st.IPv6, false) != nil || slices.ContainsFunc(st.Opened, func(p hostfirewall.OpenPort) bool { return slices.Contains(open, p) }) {
		return nil
	}
	if list, err := captureFile(h.listPath()); err != nil || list.Existed != st.File.Existed || !bytes.Equal(list.Content, st.File.Content) {
		return nil
	}
	return errNothingStands
}

// cutOffTable leaves the ports that are still open, and has the recorded files return. The undo of a setup that ran to its
// end tells its ports by the reasons, which may not be written yet here.
func (h FirewallHost) cutOffTable(ctx context.Context, st *containerState) error {
	if err := h.checkRecordedTable(*st); err != nil {
		return err
	}
	now := containerState{Table: &tableState{Added: st.Table.Added}}
	u := &tableUndo{h: h, st: now}
	if err := u.captureFiles(); err != nil {
		return err
	}
	ports, err := h.firewalldPorts(ctx, st.Table.Zone)
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	var reasons []hostfirewall.PortReason
	for _, p := range st.Table.Added {
		reasons = append(reasons, hostfirewall.PortReason{Port: p.Port, Protocol: p.Protocol, Reason: hostfirewall.DockerPortReason})
	}
	if err := u.closable(ctx, ports, reasons); err != nil {
		return err
	}
	st.Table.Added, st.Table.Cut = u.close, true
	unit, err := resultOf(h.unitPath())
	if err != nil {
		return err
	}
	st.Table.Unit.After = &unit
	if st.Table.Reasons != nil {
		if err := st.Table.Reasons.settle(nil); err != nil {
			return err
		}
	}
	return st.File.settle(nil)
}

// cutOffSetup completes the files of a takeover that was not set up to its end. ufw held no rules before, so those of the
// takeover are the only ones a rule file may have. ufw.conf stays without After, see seal.
func (h TakeoverHost) cutOffSetup(ctx context.Context, st *takeoverSetupState) error {
	same := true
	for i := range st.Files {
		f := &st.Files[i]
		now, err := captureFileOrMissingFolder(f.Path)
		same = same && err == nil && now.Existed == f.Existed && bytes.Equal(now.Content, f.Content)
		if !strings.HasSuffix(f.Path, ".rules") {
			continue
		}
		if err := f.settle(func(now []byte) bool { return !slices.ContainsFunc(hostfirewall.ParseUFWTuples(now), st.foreignRule) }); err != nil {
			return err
		}
	}
	if !same || h.unit(ctx, "ufw.service") != st.Units["ufw.service"] {
		return nil
	}
	if t, err := h.read(ctx, st.Kind); err == nil && slices.Equal(t.Policies, st.Policies) {
		return errNothingStands
	}
	return nil
}

func (st *takeoverSetupState) foreignRule(t hostfirewall.UFWTuple) bool {
	return t.Comment != hostfirewall.TakeoverComment(st.Kind)
}
