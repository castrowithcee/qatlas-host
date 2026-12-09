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

// PortsFormat is the format number of the file.
const PortsFormat = 1

// OpenPort is a single port that a rule of the firewall opens for every sender. Reason is empty only for a rule that
// was made without qhost and carries no comment.
type OpenPort struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Reason   string `json:"reason"`
}

type portsDoc struct {
	Format int        `json:"format"`
	Ports  []OpenPort `json:"ports"`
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

// PortsFileContent is the content of the file for these ports.
func PortsFileContent(ports []OpenPort) []byte {
	if ports == nil {
		ports = []OpenPort{}
	}
	b, _ := json.MarshalIndent(portsDoc{Format: PortsFormat, Ports: ports}, "", "  ")
	return append(b, '\n')
}

// ReadPortsFile reads the file at path; ok is false when it does not exist. A format number this version does not
// read is an error that matches formatnum.ErrFormat.
func ReadPortsFile(path string) (ports []OpenPort, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := formatnum.CheckJSON(path, "format", data, PortsFormat); err != nil {
		return nil, false, err
	}
	var d portsDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, false, fmt.Errorf("%s is malformed: %w", path, err)
	}
	return d.Ports, true, nil
}
