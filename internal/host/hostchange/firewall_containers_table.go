package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// Where firewalld leads, firewall.containers sets up the table of hostfirewall.ContainerTableFile and its unit: first
// it opens every port that Docker publishes and the running default zone does not list, in the configurations that
// lack it, with the reason hostfirewall.DockerPortReason, then it writes the file for the ports of the running zone and
// the unit, and enables and starts the unit, which loads the table. firewalld is never reloaded.

// tableState is the part of containerState that only firewalld has: the default zone, the ports the setup opened with
// the configurations it opened each in, and the files of the reasons, the table and the unit before the change.
type tableState struct {
	Zone    string      `json:"zone"`
	Added   []addedPort `json:"added,omitempty"`
	Reasons *fileState  `json:"reasons,omitempty"`
	Table   fileState   `json:"table"`
	Unit    fileState   `json:"unit"`
	// Cut says that the setup did not finish, so that the undo goes by this state alone (firewall_cutoff_ports.go).
	Cut bool `json:"cut,omitempty"`
}

// addedPort is a port that the setup opened in the configurations Layers.
type addedPort struct {
	Port     int      `json:"port"`
	Protocol string   `json:"protocol"`
	Layers   []string `json:"layers"`
}

func (p addedPort) spec() string {
	if p.Port == 0 {
		return "<port>/" + p.Protocol
	}
	return strconv.Itoa(p.Port) + "/" + p.Protocol
}

func (h FirewallHost) planTable() Plan {
	s := &tableSetup{h: h, st: containerState{Firewall: fwFirewalld, Table: &tableState{}}}
	sentence := fmt.Sprintf("Let the firewall decide for the ports of containers too. firewalld lets every connection that Docker "+
		"sends on to a published port of a container pass before its zones apply, so today firewalld does not protect them. First qhost "+
		"opens every port that Docker publishes now and that the default zone of firewalld does not list as a port, with firewall-cmd in "+
		"the running firewall and in its permanent configuration, saves the reason %q for it in %s and writes the list of open ports to "+
		"%s, so that everything that runs stays reachable. Then it writes the nftables table %s to %s and the unit %s, which "+
		"loads the table at every start after firewalld and before Docker, enables the unit and starts it. The table lets a new "+
		"connection reach a container through a published port only when the default zone lists that port; this holds for a "+
		"container that connects through an address of the host as well. firewalld is not reloaded and its rules stay as they are. "+
		"From then on a port that a container newly publishes stays closed until you open it, like any other port. Undo removes the "+
		"table, the unit and the file again and closes the ports opened here.",
		hostfirewall.DockerPortReason, hostfirewall.ReasonsFile, hostfirewall.PortsFile, hostfirewall.ContainerTableName,
		hostfirewall.ContainerTableFile, hostfirewall.ContainerUnit)
	// The preview names a placeholder port and zone, which firewall-cmd refuses: a run of this plan without the state its
	// capture reads stops at the first command and changes nothing.
	s.st.Table.Added = []addedPort{{Protocol: "<protocol>", Layers: []string{layerRuntime, layerPermanent}}}
	preview := s.commands()
	s.st.Table.Added = nil
	return Plan{
		Sentence: sentence,
		Commands: preview,
		Capture:  s.capture,
		Resolve:  func(context.Context) ([]Command, error) { return s.commands(), nil },
		Seal:     s.seal,
		Check:    s.check,
	}
}

// tableSetup is one setup, planned. Capture refuses a host where it cannot be done safely, finds the ports to open and
// makes the files; the commands then follow from that.
type tableSetup struct {
	h                                FirewallHost
	st                               containerState
	wantList, wantReasons, wantTable []byte
}

func (s *tableSetup) commands() []Command {
	h, t := s.h, s.st.Table
	zone := t.Zone
	if zone == "" {
		zone = zonePlaceholder
	}
	var cmds []Command
	for _, p := range t.Added {
		for _, l := range p.Layers {
			cmds = append(cmds, firewalldCommand(zone, l, true, "port", p.spec()))
		}
	}
	write := func(path string, content []byte) {
		in, _ := json.Marshal(writeInput{Content: content})
		cmds = append(cmds, Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: in, SecretLabel: contentLabel})
	}
	// The preview, before the capture made the files, names the file of reasons; the capture leaves it out when it stays.
	if s.wantList == nil || s.wantReasons != nil {
		write(h.reasonsPath(), s.wantReasons)
	}
	write(h.listPath(), s.wantList)
	write(h.tablePath(), s.wantTable)
	write(h.unitPath(), []byte(hostfirewall.ContainerUnitContent))
	return append(cmds, Command{Argv: []string{"systemctl", "daemon-reload"}},
		Command{Argv: []string{"systemctl", "enable", "--now", "--", hostfirewall.ContainerUnit}})
}

func (s *tableSetup) capture(ctx context.Context) (json.RawMessage, error) {
	h, t := s.h, s.st.Table
	if err := h.refuseTableHost(ctx); err != nil {
		return nil, err
	}
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, h.Env)
	if err != nil {
		return nil, Refusef("the default zone of firewalld cannot be read: %v", err)
	}
	t.Zone = zone
	ports, err := h.firewalldPorts(ctx, zone)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	published, err := h.published(ctx, true)
	if err != nil {
		return nil, err
	}
	running := slices.Clone(ports[layerRuntime])
	for _, p := range published {
		key := strconv.Itoa(p.Port) + "/" + p.Protocol
		if slices.Contains(running, key) {
			continue
		}
		layers := []string{layerRuntime}
		if !slices.Contains(ports[layerPermanent], key) {
			layers = append(layers, layerPermanent)
		}
		t.Added = append(t.Added, addedPort{Port: p.Port, Protocol: p.Protocol, Layers: layers})
		running = append(running, key)
	}
	if err := s.makeFiles(running); err != nil {
		return nil, err
	}
	s.st.File.writes(ctx, s.wantList)
	if t.Reasons != nil {
		t.Reasons.writes(ctx, s.wantReasons)
	}
	return json.Marshal(s.st)
}

// refuseTableHost refuses a host where the table cannot be set up safely: another firewall leads, a folder is missing,
// Docker does not run or writes its rules another way, nft is missing, or the table or its unit exists already.
func (h FirewallHost) refuseTableHost(ctx context.Context) error {
	kind, err := h.backend(ctx)
	if err != nil {
		return err
	}
	if kind != fwFirewalld {
		return Refusef("this change is for firewalld, but %s leads the firewall of this host now, so qhost changes nothing", kind)
	}
	for _, d := range []string{firewallDir, reasonsDir} {
		if _, err := os.Stat(h.Root + d); err != nil {
			return Refusef("%s does not exist; qhost does not create it. Set up the deploy service with 'sudo qhost deploy-service setup' and install qhost as its installer does", d)
		}
	}
	if !hostfirewall.ServiceActive(ctx, h.Env, "docker") {
		return Refusef("Docker does not run as a service of the system (systemctl is-active docker); start it first, so that qhost sees which ports its containers publish")
	}
	if err := refuseDockerBackend(hostfirewall.DockerBackend(h.Env.FS)); err != nil {
		return err
	}
	if out, err := h.Env.Run(ctx, "iptables", "-V"); err != nil || !strings.Contains(string(out), "nf_tables") {
		return Refusef("iptables of this host is not iptables-nft (iptables -V names no nf_tables), so the rules of Docker cannot be told apart from the table of qhost; qhost does not turn the firewall for containers on there")
	}
	if _, err := fs.Stat(h.Env.FS, strings.TrimPrefix(hostfirewall.Nft, "/")); err != nil {
		return Refusef("%s is missing; install the package nftables first", hostfirewall.Nft)
	}
	return h.refuseTableThere(ctx)
}

// refuseTableThere refuses when the files, the table or a unit of the same name exist already.
func (h FirewallHost) refuseTableThere(ctx context.Context) error {
	_, _, on, err := h.readTable()
	switch {
	case err != nil:
		return err
	case on:
		return Refusef("the firewall for containers is on already")
	}
	loaded, err := h.tableLoaded(ctx)
	switch {
	case err != nil:
		return Refusef("%v", err)
	case loaded:
		return Refusef("nftables holds a table %s that qhost did not set up; qhost leaves it as it is", hostfirewall.ContainerTableName)
	}
	for _, d := range []string{"run/systemd/system/", "usr/lib/systemd/system/", "lib/systemd/system/"} {
		if _, err := fs.Stat(h.Env.FS, d+hostfirewall.ContainerUnit); err == nil {
			return Refusef("a unit %s exists already in /%s; qhost leaves it as it is", hostfirewall.ContainerUnit, d)
		}
	}
	return nil
}

// makeFiles makes the reasons, the list and the table for the ports of the running zone after the change and records
// the files before it.
func (s *tableSetup) makeFiles(running []string) error {
	h, t := s.h, s.st.Table
	reasons, _, err := hostfirewall.ReadReasons(h.Env.FS)
	if err != nil {
		return Refusef("%v; qhost leaves it as it is", err)
	}
	if len(t.Added) > 0 {
		for _, p := range t.Added {
			reasons = slices.DeleteFunc(reasons, func(r hostfirewall.PortReason) bool { return r.Port == p.Port && r.Protocol == p.Protocol })
			reasons = append(reasons, hostfirewall.PortReason{Port: p.Port, Protocol: p.Protocol, Reason: hostfirewall.DockerPortReason})
		}
		s.wantReasons = hostfirewall.ReasonsFileContent(reasons)
		rs, err := captureFile(h.reasonsPath())
		if err != nil {
			return err
		}
		t.Reasons = &rs
	}
	s.wantList = hostfirewall.PortsFileContent(hostfirewall.FirewalldOpenPorts(running, reasons), true)
	s.wantTable = hostfirewall.ContainerTableContent(hostfirewall.FirewalldOpenPorts(running, nil))
	if _, _, err := hostfirewall.ReadPortsFile(h.listPath()); err != nil {
		return Refusef("%v; qhost leaves it as it is", err)
	}
	if s.st.File, err = captureFile(h.listPath()); err != nil {
		return err
	}
	t.Table, t.Unit, _, err = h.readTable()
	return err
}

// seal records the files as the run left them, so that the way back from a failed setup knows what it wrote.
func (s *tableSetup) seal(context.Context) (json.RawMessage, error) {
	t := s.st.Table
	files := []*fileState{&s.st.File, &t.Table, &t.Unit}
	if t.Reasons != nil {
		files = append(files, t.Reasons)
	}
	for _, f := range files {
		after, err := resultOf(f.Path)
		if err != nil {
			return nil, err
		}
		f.After = &after
	}
	return json.Marshal(s.st)
}

func (s *tableSetup) check(ctx context.Context) error {
	h, t := s.h, s.st.Table
	ports, err := h.firewalldPorts(ctx, t.Zone)
	if err != nil {
		return err
	}
	for _, p := range t.Added {
		for _, l := range p.Layers {
			if !slices.Contains(ports[l], p.spec()) {
				return fmt.Errorf("the %s configuration of the zone %s of firewalld does not show port %d (%s) open after the change", l, t.Zone, p.Port, p.Protocol)
			}
		}
	}
	for path, want := range map[string][]byte{h.listPath(): s.wantList, h.reasonsPath(): s.wantReasons, h.unitPath(): []byte(hostfirewall.ContainerUnitContent)} {
		if got, err := os.ReadFile(path); want != nil && (err != nil || string(got) != string(want)) {
			return fmt.Errorf("%s does not hold what qhost wrote after the change", strings.TrimPrefix(path, h.Root))
		}
	}
	if err := h.checkTable(ctx, s.wantTable); err != nil {
		return err
	}
	if !hostfirewall.ServiceActive(ctx, h.Env, hostfirewall.ContainerUnit) {
		return fmt.Errorf("the unit %s is not active after the change", hostfirewall.ContainerUnit)
	}
	return nil
}
