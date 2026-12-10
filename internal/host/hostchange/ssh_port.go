package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

// The port actions move the SSH server to another port in two steps, so that the host is never left without a port
// that is known to work. ssh.port <port> lets SSH listen on the new port next to the old one and is taken back at
// its deadline unless a login on the new port confirms it; ssh.port-finish <port>, run from such a login, then drops
// the old port. The firewall is changed by firewall.open before and firewall.close after them, because the root
// helper that takes a change back after its deadline cannot change the firewall.
const (
	// ActionSSHPort is "ssh.port <port>".
	ActionSSHPort = "ssh.port"
	// ActionSSHPortFinish is "ssh.port-finish <port>".
	ActionSSHPortFinish = "ssh.port-finish"

	SSHPortDropIn = "/etc/ssh/sshd_config.d/00-qhost-port.conf"
	// SSHSocketDropIn sorts after addresses.conf, which sshd-socket-generator writes from sshd_config, so its empty
	// ListenStream= drops the generated addresses and the file alone says where ssh.socket listens.
	SSHSocketDropIn = "/etc/systemd/system/ssh.socket.d/qhost-port.conf"
	sshSocketDir    = "/etc/systemd/system/ssh.socket.d"

	// SSHPortRevertAfter is the deadline of ssh.port unless --revert-after sets another.
	SSHPortRevertAfter = 10 * time.Minute
	// SSHPortReason is the reason of the firewall rule that opens the new port.
	SSHPortReason = "SSH server"
)

// What a person must know before changing the port, in both languages.
var (
	SSHPortProviderNote = hostservices.Note{
		EN: "A firewall of your provider, for example in its web panel, is outside this host, and qhost can neither see nor change it: open the new port there too before you log in on it, or the login fails and the change is taken back at its deadline.",
		DE: "Eine Firewall deines Anbieters, etwa in seinem Webpanel, liegt außerhalb dieses Hosts, und qhost kann sie weder sehen noch ändern: Gib den neuen Port auch dort frei, bevor du dich darüber anmeldest, sonst scheitert die Anmeldung, und die Änderung wird nach ihrer Frist zurückgenommen.",
	}
	SSHPortForeignFirewallNote = hostservices.Note{
		EN: "qhost does not lead the firewall of this host, it leads ufw and firewalld only: open the new port in that firewall yourself before you log in on it, and close the old port there afterwards.",
		DE: "qhost führt die Firewall dieses Hosts nicht, es führt nur ufw und firewalld: Gib den neuen Port dort selbst frei, bevor du dich darüber anmeldest, und schließe den alten Port danach dort.",
	}
)

// sshPortState is the journaled state: the ports before the change and both drop-ins before it.
type sshPortState struct {
	Port   int        `json:"port"`
	Ports  []int      `json:"ports"`
	Socket bool       `json:"socket"`
	NewDir bool       `json:"new_dir,omitempty"`
	Config fileState  `json:"config"`
	Unit   *fileState `json:"unit,omitempty"`
}

// sshPortChange is one run of a port action: Capture fills in what the host is, Resolve turns it into commands.
type sshPortChange struct {
	h      SSHHost
	finish bool
	st     sshPortState
	// hosts are the addresses ssh.socket listens on, want the ports after the change, config and unit the content
	// of the drop-ins.
	hosts        []string
	want         []int
	config, unit []byte
}

func (h SSHHost) planPort(finish bool) func([]string, []byte) (Plan, error) {
	return func(args []string, _ []byte) (Plan, error) {
		id := ActionSSHPort
		if finish {
			id = ActionSSHPortFinish
		}
		if len(args) != 1 {
			return Plan{}, Argf("%s needs the new port of SSH", id)
		}
		port, _, err := parseFirewallPort(args[0], "tcp")
		if err != nil {
			return Plan{}, err
		}
		c := &sshPortChange{h: h, finish: finish, st: sshPortState{Port: port}}
		plan := Plan{
			Sentence:     c.sentence(),
			Commands:     c.preview(),
			PartialSteps: true,
			Capture:      c.capture,
			Resolve:      func(context.Context) ([]Command, error) { return c.commands(), nil },
			Seal:         c.seal,
			Check:        c.check,
		}
		if !finish {
			plan.RevertAfter = SSHPortRevertAfter
		}
		return plan, nil
	}
}

func (c *sshPortChange) sentence() string {
	p := c.st.Port
	files := fmt.Sprintf("qhost writes %s, and on a host where ssh.socket starts SSH (Ubuntu 22.10 and later) also %s, "+
		"checks the configuration with sshd -t and reloads ssh or restarts ssh.socket. Sessions that are open stay open.", SSHPortDropIn, SSHSocketDropIn)
	if c.finish {
		return fmt.Sprintf("Let the SSH server listen on port %d only and drop the old port, the second step of moving SSH to port %d. "+
			"%s It runs only from a login that came in on port %d, once the change of ssh.port is confirmed. Then close the old port "+
			"in the firewall: with firewall.close where ufw or firewalld leads it, by hand in any other firewall and at the provider.", p, p, files, p)
	}
	return fmt.Sprintf("Let the SSH server listen on port %d next to its current port, the first step of moving SSH to port %d. %s "+
		"Where ufw or firewalld leads the firewall, port %d must be open in it first (firewall.open %d tcp); another firewall is not changed by qhost. %s "+
		"Unless a new login on port %d confirms the change with qhost host confirm, it is taken back at its deadline; after the confirmation "+
		"ssh.port-finish %d drops the old port.", p, p, files, p, p, SSHPortProviderNote.EN, p, p)
}

// commands are the steps for the host Capture found.
func (c *sshPortChange) commands() []Command {
	write := func(path string, content []byte, preview bool) Command {
		in, _ := json.Marshal(writeInput{Content: content})
		if preview {
			// The preview has no content: run without a capture, as the redo of a failed undo would, it fails at once.
			in = []byte("not captured")
		}
		return Command{Argv: []string{stepFileWrite, c.h.Root + path}, Builtin: true, Secret: in, SecretLabel: contentLabel}
	}
	preview := c.config == nil
	cmds := []Command{write(SSHPortDropIn, c.config, preview)}
	if c.st.Socket {
		if c.st.NewDir {
			cmds = append(cmds, Command{Argv: []string{stepFolderCreate, c.h.Root + sshSocketDir}, Builtin: true})
		}
		cmds = append(cmds, write(SSHSocketDropIn, c.unit, preview))
	}
	return append(append(cmds, Command{Argv: []string{"sshd", "-t"}}), reloadSSH(c.st.Socket)...)
}

// preview names every step either kind of host runs.
func (c *sshPortChange) preview() []Command {
	both := *c
	both.st.Socket, both.st.NewDir = true, true
	return append(both.commands(), reloadSSH(false)...)
}

// reloadSSH makes SSH read its configuration again. A socket learns new addresses only when it is started anew;
// restarting it ends the listening ssh.service, which the next connection starts again, and keeps open sessions.
func reloadSSH(socket bool) []Command {
	if socket {
		return []Command{{Argv: []string{"systemctl", "daemon-reload"}}, {Argv: []string{"systemctl", "restart", "ssh.socket"}}}
	}
	return []Command{{Argv: []string{"systemctl", "reload", "ssh"}}}
}

func (c *sshPortChange) capture(ctx context.Context) (json.RawMessage, error) {
	h := c.h
	if err := h.refusePortUnsafe(ctx); err != nil {
		return nil, err
	}
	socket, err := h.socketMode(ctx)
	if err != nil {
		return nil, err
	}
	ports, err := h.sshdPorts(ctx)
	if err != nil {
		return nil, err
	}
	if socket {
		if c.hosts, err = h.socketHosts(ctx, ports); err != nil {
			return nil, err
		}
	}
	c.st.Ports, c.st.Socket = ports, socket
	if c.finish {
		err = c.finishTarget(ctx)
	} else {
		err = c.startTarget(ctx)
	}
	if err != nil {
		return nil, err
	}
	return c.captureFiles()
}

func (c *sshPortChange) startTarget(ctx context.Context) error {
	p, ports := c.st.Port, c.st.Ports
	switch {
	case len(ports) != 1:
		return Refusef("SSH listens on the ports %v; qhost moves SSH from a single port only. If a change of the port waits, "+
			"confirm it and run ssh.port-finish first", ports)
	case ports[0] == p:
		return Refusef("SSH listens on port %d already", p)
	case tcpListening(c.h.Env.FS)[p]:
		return Refusef("another program listens on port %d; choose another port", p)
	}
	if err := c.h.refuseClosedInFirewall(ctx, p); err != nil {
		return err
	}
	c.want = []int{ports[0], p}
	slices.Sort(c.want)
	return nil
}

func (c *sshPortChange) finishTarget(ctx context.Context) error {
	p, ports := c.st.Port, c.st.Ports
	if len(ports) < 2 || !slices.Contains(ports, p) {
		return Refusef("SSH does not listen on port %d next to another port (it listens on %v); ssh.port-finish ends a move "+
			"that ssh.port started", p, ports)
	}
	entries, err := c.h.Changes()
	if err != nil {
		return err
	}
	if e, ok := PortTrial(entries); ok {
		return Refusef("the change %s of the SSH port still waits for its confirmation; confirm it first with "+
			"'sudo qhost host confirm %s' from a new login on port %d", e.ID, e.ID, p)
	}
	got, err := c.h.LoginPort()
	switch {
	case err != nil:
		return Refusef("qhost cannot tell which port this login came in on (%v); run this in an SSH login on port %d", err, p)
	case got != p:
		return Refusef("this login came in on port %d; run this from a login on port %d, which shows that the new port can be reached", got, p)
	}
	c.want = []int{p}
	return nil
}

// PortTrial is the change of ssh.port in entries that still waits for its confirmation or its deadline.
func PortTrial(entries []Entry) (Entry, bool) {
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.Action == ActionSSHPort && e.RevertOpen() })
	if i < 0 {
		return Entry{}, false
	}
	return entries[i], true
}

// captureFiles builds the drop-ins for the ports wanted and records both as they are.
func (c *sshPortChange) captureFiles() (json.RawMessage, error) {
	var b strings.Builder
	b.WriteString("# Written by qhost: the ports of SSH. Remove this file and reload ssh to go back.\n")
	for _, p := range c.want {
		fmt.Fprintf(&b, "Port %d\n", p)
	}
	c.config = []byte(b.String())
	var err error
	if c.st.Config, err = captureFile(c.h.Root + SSHPortDropIn); err != nil {
		return nil, err
	}
	if c.st.Socket {
		b.Reset()
		b.WriteString("# Written by qhost: where ssh.socket listens for SSH. Remove this file, run systemctl daemon-reload and " +
			"restart ssh.socket to go back.\n[Socket]\nListenStream=\n")
		for _, p := range c.want {
			for _, host := range c.hosts {
				fmt.Fprintf(&b, "ListenStream=%s:%d\n", host, p)
			}
		}
		c.unit = []byte(b.String())
		_, err := os.Stat(c.h.Root + sshSocketDir)
		c.st.NewDir = errors.Is(err, fs.ErrNotExist)
		unit, err := captureFileOrMissingFolder(c.h.Root + SSHSocketDropIn)
		if err != nil {
			return nil, err
		}
		c.st.Unit = &unit
	}
	return json.Marshal(c.st)
}

func (c *sshPortChange) seal(context.Context) (json.RawMessage, error) {
	after, err := resultOf(c.st.Config.Path)
	if err != nil {
		return nil, err
	}
	c.st.Config.After = &after
	if c.st.Unit != nil {
		after, err := resultOf(c.st.Unit.Path)
		if err != nil {
			return nil, err
		}
		c.st.Unit.After = &after
	}
	return json.Marshal(c.st)
}

func (c *sshPortChange) check(ctx context.Context) error {
	if err := checkWritten(c.st.Config, c.config); err != nil {
		return err
	}
	ports, err := c.h.sshdPorts(ctx)
	if err != nil {
		return err
	}
	if !slices.Equal(ports, c.want) {
		return fmt.Errorf("sshd -T reports the ports %v after the change, not %v; another file of the configuration sets Port", ports, c.want)
	}
	if c.st.Unit == nil {
		return nil
	}
	if err := checkWritten(*c.st.Unit, c.unit); err != nil {
		return err
	}
	listens, err := c.h.socketListens(ctx)
	if err != nil {
		return err
	}
	if got := listenPorts(listens); !slices.Equal(got, c.want) {
		return fmt.Errorf("ssh.socket listens on the ports %v after the change, not %v", got, c.want)
	}
	return nil
}

func (h SSHHost) inversePort(prev json.RawMessage) (Plan, error) {
	var st sshPortState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	bad := errors.New("the recorded state of the SSH port is not usable")
	files := []fileState{st.Config}
	paths := []string{h.Root + SSHPortDropIn}
	if st.Socket != (st.Unit != nil) || len(st.Ports) == 0 {
		return Plan{}, bad
	}
	if st.Unit != nil {
		files, paths = append(files, *st.Unit), append(paths, h.Root+SSHSocketDropIn)
	}
	var cmds []Command
	for i, f := range files {
		if checkFileState(f) != nil || f.Path != paths[i] {
			return Plan{}, bad
		}
		if !f.Existed && f.After != nil && !f.After.Exists {
			continue // the change never wrote it
		}
		input, err := json.Marshal(f)
		if err != nil {
			return Plan{}, err
		}
		label := previousContentLabel
		if !f.Existed {
			label = recordedStateLabel
		}
		cmds = append(cmds, Command{Argv: []string{stepFileRestore, f.Path}, Builtin: true, Secret: input, SecretLabel: label})
	}
	cmds = append(cmds, reloadSSH(st.Socket)...)
	if st.NewDir {
		cmds = append(cmds, Command{Argv: []string{stepFolderRemove, h.Root + sshSocketDir}, Builtin: true})
	}
	ports := make([]string, len(st.Ports))
	for i, p := range st.Ports {
		ports[i] = strconv.Itoa(p)
	}
	sentence := fmt.Sprintf("Take the change of the SSH port back: put %s and, where ssh.socket starts SSH, %s back as they were "+
		"and reload ssh, so that SSH listens on port %s again. Sessions that are open stay open.", SSHPortDropIn, SSHSocketDropIn,
		strings.Join(ports, " and "))
	return Plan{Sentence: sentence, Commands: cmds}, nil
}
