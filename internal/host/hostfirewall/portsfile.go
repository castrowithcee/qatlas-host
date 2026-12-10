package hostfirewall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// PortsFile lists the ports the firewall lets everyone reach, with the reason of each. qhost writes it as root after
// every change of a port, for the deploy instances, which may not read the firewall. It holds no secret and every
// local user can read it. A missing file means that no open port is known.
const PortsFile = "/etc/qhost-deploy/firewall-ports.json"

// PortsFormat is the format number of the file that qhost writes. Format 2 added ContainerFirewall; format 1 is still
// read and means that the state of the firewall for containers is unknown.
const PortsFormat = 2

// ContainerFirewall says whether the firewall also decides for the ports that containers publish. qhost writes it as
// root, because only root can read the rules; every local user reads it here. It is not tied to ufw: any firewall that
// qhost makes decide for containers sets it.
type ContainerFirewall int

const (
	// ContainersUnknown is a missing file, a file of format 1 or a file without the field. Show no hint for it.
	ContainersUnknown ContainerFirewall = iota
	// ContainersOff means that qhost wrote the file and the firewall for containers is off.
	ContainersOff
	// ContainersOn means that the firewall for containers is on.
	ContainersOn
)

// PortsList is what the file holds. Exists is false when there is no file.
type PortsList struct {
	Exists     bool
	Ports      []OpenPort
	Containers ContainerFirewall
}

// OpenPort is a single port that a rule of the firewall opens for every sender. Reason is empty only for a rule that
// was made without qhost and carries no comment.
type OpenPort struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Reason   string `json:"reason"`
}

type portsDoc struct {
	Format            int        `json:"format"`
	Ports             []OpenPort `json:"ports"`
	ContainerFirewall *bool      `json:"container_firewall,omitempty"`
}

// OpenPorts reduces ufw rules to the single ports that are open for everyone, in order, once each. A range, a rule
// for some senders only and a rule for both protocols are left out: qhost names those ports no other way.
func OpenPorts(rules []UFWRule) []OpenPort {
	var out []OpenPort
	type key struct {
		port  int
		proto string
	}
	seen := map[key]bool{}
	for _, r := range rules {
		k := key{r.Low, r.Protocol}
		if !r.Everyone || r.Low != r.High || r.Protocol == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, OpenPort{Port: r.Low, Protocol: r.Protocol, Reason: r.Reason})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Protocol < out[j].Protocol
	})
	return out
}

// PortsFileContent is the content of the file for these ports and the state of the firewall for containers.
func PortsFileContent(ports []OpenPort, containers bool) []byte {
	if ports == nil {
		ports = []OpenPort{}
	}
	b, _ := json.MarshalIndent(portsDoc{Format: PortsFormat, Ports: ports, ContainerFirewall: &containers}, "", "  ")
	return append(b, '\n')
}

// ReadPortsFile reads the file at path; ok is false when it does not exist. A format number this version does not
// read is an error that matches formatnum.ErrFormat.
func ReadPortsFile(path string) (ports []OpenPort, ok bool, err error) {
	l, err := ReadPortsList(path)
	return l.Ports, l.Exists, err
}

// ReadPortsList reads the file at path without root: format 1 and 2 are read, any other number is an error that
// matches formatnum.ErrFormat.
func ReadPortsList(path string) (PortsList, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return PortsList{}, nil
	}
	if err != nil {
		return PortsList{}, err
	}
	if err := formatnum.CheckJSON(path, "format", data, PortsFormat, 1); err != nil {
		return PortsList{}, err
	}
	var d portsDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return PortsList{}, fmt.Errorf("%s is malformed: %w", path, err)
	}
	l := PortsList{Exists: true, Ports: d.Ports}
	// Format 1 has no such field and format 2 always has it; a format 1 file that carries it is not trusted.
	if d.Format == PortsFormat && d.ContainerFirewall != nil {
		l.Containers = ContainersOff
		if *d.ContainerFirewall {
			l.Containers = ContainersOn
		}
	}
	return l, nil
}
