package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// inverseContainers turns the firewall for containers off. The undo removes the block from the files as they are now,
// since every later change of a port wrote it again, and closes the ports the setup opened that are still open. Its
// Commands are the way back from a failed setup: the recorded files return as they were.
func (h FirewallHost) inverseContainers(prev json.RawMessage) (Plan, error) {
	var st containerState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if st.Firewall == fwFirewalld {
		return h.inverseTable(st)
	}
	if st.Firewall != "" || st.Table != nil || len(st.Rules) == 0 || h.checkRecordedRules(st.Rules) != nil || checkFileState(st.File) != nil || st.File.Path != h.listPath() {
		return Plan{}, errors.New("the recorded state of the firewall for containers is not usable")
	}
	for _, p := range st.Opened {
		if _, _, err := parseFirewallPort(strconv.Itoa(p.Port), p.Protocol); err != nil || p.Reason != hostfirewall.DockerPortReason {
			return Plan{}, errors.New("the recorded ports of the firewall for containers are not usable")
		}
	}
	u := &containerUndo{h: h, st: st}
	restore, err := u.restoreCommands()
	if err != nil {
		return Plan{}, err
	}
	sentence := fmt.Sprintf("Turn the firewall for containers off: qhost removes its rules from %s and %s, reloads ufw, empties the "+
		"chain DOCKER-USER, closes the ports that were opened for containers with the reason %q and are still open, and writes the "+
		"list of open ports. Ports that containers publish can then be reached in front of the rules of ufw again, as before.",
		hostfirewall.AfterRules[0], hostfirewall.AfterRules[1], hostfirewall.DockerPortReason)
	return Plan{
		Sentence: sentence,
		Commands: restore,
		Capture:  u.capture,
		Resolve:  func(context.Context) ([]Command, error) { return u.commands(), nil },
		Check:    u.check,
	}, nil
}

// containerUndo is one turning off. Without capture, on the way back from a failed setup, it acts on the recorded
// state alone.
type containerUndo struct {
	h        FirewallHost
	st       containerState
	captured bool
	v4       bool
	close    []hostfirewall.OpenPort
	want     []byte
}

func flushChain(program string) Command {
	return Command{Argv: []string{program, "-F", dockerUserChain}}
}

func (u *containerUndo) restoreCommands() ([]Command, error) {
	cmds, err := restoreRules(u.st.Rules)
	if err != nil {
		return nil, err
	}
	cmds = append(cmds, flushChain("iptables"))
	if u.st.IPv6 {
		cmds = append(cmds, flushChain("ip6tables"))
	}
	for _, p := range u.st.Opened {
		cmds = append(cmds, ufwPorts{}.closeCommand(p.Port, p.Protocol))
	}
	list, err := restoreCommand(u.st.File)
	if err != nil {
		return nil, err
	}
	return append(cmds, list), nil
}

func (u *containerUndo) commands() []Command {
	cmds := u.h.blockCommands(blockRemove)
	if u.v4 {
		cmds = append(cmds, flushChain("iptables"))
	}
	if u.st.IPv6 {
		cmds = append(cmds, flushChain("ip6tables"))
	}
	for _, p := range u.close {
		cmds = append(cmds, ufwPorts{}.closeCommand(p.Port, p.Protocol))
	}
	in, _ := json.Marshal(writeInput{Content: u.want})
	return append(cmds, Command{Argv: []string{stepFileWrite, u.h.listPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel})
}

func (u *containerUndo) capture(ctx context.Context) (json.RawMessage, error) {
	if _, err := os.Stat(u.h.Root + firewallDir); err != nil {
		return nil, Refusef("%s does not exist, so the list of open ports cannot be written; nothing was undone", firewallDir)
	}
	files, _, err := u.h.readBlockFiles()
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if !f.Existed {
			return nil, Refusef("%s does not exist; it belongs to ufw, which qhost does not repair", f.Path)
		}
	}
	rules, err := hostfirewall.ReadUFWRules(u.h.Env.FS)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	open := hostfirewall.OpenPorts(rules)
	if u.close, err = u.h.closable(ctx, open, u.st.Opened); err != nil {
		return nil, err
	}
	u.want = hostfirewall.PortsFileContent(slices.DeleteFunc(open, func(p hostfirewall.OpenPort) bool { return slices.Contains(u.close, p) }), false)
	if _, _, err := hostfirewall.ReadPortsFile(u.h.listPath()); err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	u.st.Rules = files
	if u.st.File, err = captureFile(u.h.listPath()); err != nil {
		return nil, err
	}
	_, u.v4 = u.h.dockerUser(ctx, "iptables")
	_, u.st.IPv6 = u.h.dockerUser(ctx, "ip6tables")
	u.captured = true
	return json.Marshal(u.st)
}

// closable are the ports of opened that are still open with the reason the setup gave them, without a port of the SSH
// server, which is never closed. When the ports of the SSH server cannot be read, nothing is closed and the undo refuses.
func (h FirewallHost) closable(ctx context.Context, open, opened []hostfirewall.OpenPort) ([]hostfirewall.OpenPort, error) {
	var out []hostfirewall.OpenPort
	for _, p := range opened {
		if slices.Contains(open, p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	ssh, err := h.SSHPorts(ctx)
	if err != nil || len(ssh) == 0 {
		return nil, Refusef("qhost cannot read the port of the SSH server (sshd -T), so it cannot be sure that the ports it closes are not the one you log in with")
	}
	return slices.DeleteFunc(out, func(p hostfirewall.OpenPort) bool { return slices.Contains(ssh, p.Port) }), nil
}

func (u *containerUndo) check(ctx context.Context) error {
	for _, p := range u.h.afterRules() {
		st, err := captureFile(p)
		if err != nil {
			return err
		}
		if hostfirewall.HasContainerBlock(st.Content) {
			return fmt.Errorf("%s still holds the rules for containers", p)
		}
	}
	closed := u.st.Opened
	if u.captured {
		closed = u.close
	}
	rules, err := hostfirewall.ReadUFWRules(u.h.Env.FS)
	if err != nil {
		return err
	}
	open := hostfirewall.OpenPorts(rules)
	for _, p := range closed {
		if slices.Contains(open, p) {
			return fmt.Errorf("ufw still opens port %d (%s) after the change", p.Port, p.Protocol)
		}
	}
	if u.want != nil {
		if got, err := os.ReadFile(u.h.listPath()); err != nil || string(got) != string(u.want) {
			return fmt.Errorf("%s does not hold the list of open ports after the change", hostfirewall.PortsFile)
		}
	}
	return u.h.checkChains(ctx, u.st.IPv6, false)
}
