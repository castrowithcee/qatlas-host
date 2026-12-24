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

// inverseTable turns the firewall for containers off where firewalld leads. The undo stops and disables the unit,
// removes the table and both files as they are now, since every later change of a port wrote the file again, and
// closes the ports the setup opened that are still open with its reason. Its Commands are the way back from a failed
// setup: the recorded list and reasons return as they were.
func (h FirewallHost) inverseTable(st containerState) (Plan, error) {
	if err := h.checkRecordedTable(st); err != nil {
		return Plan{}, err
	}
	u := &tableUndo{h: h, st: st}
	restore, err := u.restoreCommands()
	if err != nil {
		return Plan{}, err
	}
	sentence := fmt.Sprintf("Turn the firewall for containers off: qhost stops and disables the unit %s, removes the nftables table %s, "+
		"deletes the unit and %s, closes the ports that were opened for containers with the reason %q and are still open in the "+
		"default zone of firewalld, never the port of the SSH server, removes their reasons from %s and writes the list of open ports. "+
		"firewalld is not reloaded. Ports that containers publish can then be reached past the zones of firewalld again, as before.",
		hostfirewall.ContainerUnit, hostfirewall.ContainerTableName, hostfirewall.ContainerTableFile, hostfirewall.DockerPortReason,
		hostfirewall.ReasonsFile)
	if st.Table.Cut {
		return Plan{Sentence: sentence, Commands: restore, Check: u.check}, nil
	}
	return Plan{
		Sentence: sentence,
		Commands: restore,
		Capture:  u.capture,
		Resolve:  func(context.Context) ([]Command, error) { return u.commands(), nil },
		Check:    u.check,
	}, nil
}

// checkRecordedTable refuses a recorded state that an undo cannot use.
func (h FirewallHost) checkRecordedTable(st containerState) error {
	t := st.Table
	bad := errors.New("the recorded state of the firewall for containers is not usable")
	if t == nil || len(st.Rules) > 0 || len(st.Opened) > 0 || st.IPv6 || !hostfirewall.ValidZone(t.Zone) {
		return bad
	}
	files := map[string]fileState{h.listPath(): st.File, h.tablePath(): t.Table, h.unitPath(): t.Unit}
	if t.Reasons != nil {
		files[h.reasonsPath()] = *t.Reasons
	}
	for path, f := range files {
		if f.Path != path || checkFileState(f) != nil {
			return bad
		}
	}
	for _, p := range t.Added {
		if _, _, err := parseFirewallPort(strconv.Itoa(p.Port), p.Protocol); err != nil || !validLayers(p.Layers) {
			return errors.New("the recorded ports of the firewall for containers are not usable")
		}
	}
	return nil
}

// tableUndo is one turning off. Without capture, on the way back from a failed setup, it acts on the recorded state.
type tableUndo struct {
	h        FirewallHost
	st       containerState
	captured bool
	unit     bool
	close    []addedPort
	want     []byte
	reasons  []byte
}

// removeCommands stop the unit where its file is there, remove the table whether it is loaded or not and both files.
func (u *tableUndo) removeCommands(unit bool) []Command {
	var cmds []Command
	if unit {
		cmds = append(cmds, Command{Argv: []string{"systemctl", "disable", "--now", "--", hostfirewall.ContainerUnit}})
	}
	return append(cmds, tableUnload, Command{Argv: []string{"rm", "-f", "--", u.h.unitPath(), u.h.tablePath()}},
		Command{Argv: []string{"systemctl", "daemon-reload"}})
}

func (u *tableUndo) closeCommands(ports []addedPort) []Command {
	var cmds []Command
	for _, p := range ports {
		for _, l := range p.Layers {
			cmds = append(cmds, firewalldCommand(u.st.Table.Zone, l, false, "port", p.spec()))
		}
	}
	return cmds
}

func (u *tableUndo) restoreCommands() ([]Command, error) {
	t := u.st.Table
	cmds := u.removeCommands(t.Unit.After != nil && t.Unit.After.Exists)
	cmds = append(cmds, u.closeCommands(t.Added)...)
	files := []fileState{u.st.File}
	if t.Reasons != nil {
		files = append(files, *t.Reasons)
	}
	for _, f := range files {
		in, err := restoreCommand(f)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, in)
	}
	return cmds, nil
}

func (u *tableUndo) commands() []Command {
	cmds := append(u.removeCommands(u.unit), u.closeCommands(u.close)...)
	write := func(path string, content []byte) {
		in, _ := json.Marshal(writeInput{Content: content})
		cmds = append(cmds, Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: in, SecretLabel: contentLabel})
	}
	if u.reasons != nil {
		write(u.h.reasonsPath(), u.reasons)
	}
	write(u.h.listPath(), u.want)
	return cmds
}

func (u *tableUndo) capture(ctx context.Context) (json.RawMessage, error) {
	h, t := u.h, u.st.Table
	for _, d := range []string{firewallDir, reasonsDir} {
		if _, err := os.Stat(h.Root + d); err != nil {
			return nil, Refusef("%s does not exist, so the list of open ports cannot be written; nothing was undone", d)
		}
	}
	if err := u.captureFiles(); err != nil {
		return nil, err
	}
	ports, err := h.firewalldPorts(ctx, t.Zone)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	reasons, _, err := hostfirewall.ReadReasons(h.Env.FS)
	if err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	if err := u.closable(ctx, ports, reasons); err != nil {
		return nil, err
	}
	running := ports[layerRuntime]
	for _, p := range u.close {
		reasons = slices.DeleteFunc(reasons, func(r hostfirewall.PortReason) bool { return r.Port == p.Port && r.Protocol == p.Protocol })
		if slices.Contains(p.Layers, layerRuntime) {
			running = slices.DeleteFunc(slices.Clone(running), func(s string) bool { return s == p.spec() })
		}
	}
	u.want = hostfirewall.PortsFileContent(hostfirewall.FirewalldOpenPorts(running, reasons), false)
	t.Reasons = nil
	if len(u.close) > 0 {
		u.reasons = hostfirewall.ReasonsFileContent(reasons)
		rs, err := captureFile(h.reasonsPath())
		if err != nil {
			return nil, err
		}
		t.Reasons = &rs
	}
	if _, _, err := hostfirewall.ReadPortsFile(h.listPath()); err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	if u.st.File, err = captureFile(h.listPath()); err != nil {
		return nil, err
	}
	u.captured = true
	return json.Marshal(u.st)
}

// captureFiles records the file of the table and the unit as they are now and refuses either when qhost did not write
// it; a file removed by hand is no reason to stop.
func (u *tableUndo) captureFiles() error {
	t := u.st.Table
	var err error
	if t.Table, err = captureFileOrMissingFolder(u.h.tablePath()); err != nil {
		return err
	}
	if t.Unit, err = captureFileOrMissingFolder(u.h.unitPath()); err != nil {
		return err
	}
	if t.Table.Existed {
		if _, err := hostfirewall.ParseContainerTable(t.Table.Content); err != nil {
			return Refusef("%v; qhost leaves it as it is", err)
		}
	}
	if t.Unit.Existed && string(t.Unit.Content) != hostfirewall.ContainerUnitContent {
		return Refusef("%s was changed since qhost wrote it; qhost leaves it as it is", hostfirewall.ContainerUnitPath)
	}
	u.unit = t.Unit.Existed
	return nil
}

// closable chooses the ports the setup opened that are still open with its reason, each in the configurations of the
// setup that still hold it, without a port of the SSH server, which is never closed.
func (u *tableUndo) closable(ctx context.Context, ports map[string][]string, reasons []hostfirewall.PortReason) error {
	var still []hostfirewall.OpenPort
	layers := map[hostfirewall.OpenPort][]string{}
	for _, p := range u.st.Table.Added {
		if hostfirewall.ReasonOf(reasons, p.Protocol, p.Port) != hostfirewall.DockerPortReason {
			continue
		}
		open := dockerPortOf(p)
		for _, l := range p.Layers {
			if slices.Contains(ports[l], p.spec()) {
				layers[open] = append(layers[open], l)
			}
		}
		if len(layers[open]) > 0 {
			still = append(still, open)
		}
	}
	closing, err := u.h.closable(ctx, still, still)
	if err != nil {
		return err
	}
	u.close = nil
	for _, p := range closing {
		u.close = append(u.close, addedPort{Port: p.Port, Protocol: p.Protocol, Layers: layers[p]})
	}
	return nil
}

func dockerPortOf(p addedPort) hostfirewall.OpenPort {
	return hostfirewall.OpenPort{Port: p.Port, Protocol: p.Protocol, Reason: hostfirewall.DockerPortReason}
}

func (u *tableUndo) check(ctx context.Context) error {
	h, t := u.h, u.st.Table
	for _, p := range []string{h.tablePath(), h.unitPath()} {
		if _, err := os.Lstat(p); err == nil {
			return fmt.Errorf("%s is still there after the change", p)
		}
	}
	if loaded, err := h.tableLoaded(ctx); err != nil || loaded {
		return fmt.Errorf("nftables still holds the table %s after the change, or it cannot be read", hostfirewall.ContainerTableName)
	}
	closed := t.Added
	if u.captured {
		closed = u.close
	}
	ports, err := h.firewalldPorts(ctx, t.Zone)
	if err != nil {
		return err
	}
	for _, p := range closed {
		for _, l := range p.Layers {
			if slices.Contains(ports[l], p.spec()) {
				return fmt.Errorf("the %s configuration of the zone %s of firewalld still shows port %d (%s) open after the change", l, t.Zone, p.Port, p.Protocol)
			}
		}
	}
	for path, want := range map[string][]byte{h.listPath(): u.want, h.reasonsPath(): u.reasons} {
		if got, err := os.ReadFile(path); want != nil && (err != nil || string(got) != string(want)) {
			return fmt.Errorf("%s does not hold what qhost wrote after the change", path)
		}
	}
	return nil
}
