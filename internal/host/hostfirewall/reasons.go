package hostfirewall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// ReasonsFile holds the reasons for open ports of a firewall without a comment per rule, firewalld or one that qhost
// does not lead, so qhost keeps the reason itself. It belongs to root and the group qhost, mode 0640, so the host service
// and the admins can read it; qhost writes it as root only. A missing file means no reasons.
const ReasonsFile = "/etc/qhost/port-reasons.json"

// ReasonsFormat is the format number of the file.
const ReasonsFormat = 1

// PortReason is the reason for one port, keyed by port and protocol.
type PortReason struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Reason   string `json:"reason"`
}

type reasonsDoc struct {
	Format  int          `json:"format"`
	Reasons []PortReason `json:"reasons"`
}

// ReasonsFileContent is the content of the file for these reasons, sorted by port and protocol.
func ReasonsFileContent(reasons []PortReason) []byte {
	out := append([]PortReason{}, reasons...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Protocol < out[j].Protocol
	})
	b, _ := json.MarshalIndent(reasonsDoc{Format: ReasonsFormat, Reasons: out}, "", "  ")
	return append(b, '\n')
}

// ReadReasons reads the file from fsys; ok is false when it does not exist. A format number this version does not
// read is an error that matches formatnum.ErrFormat. A caller that may not read the file gets the error too.
func ReadReasons(fsys fs.FS) (reasons []PortReason, ok bool, err error) {
	data, err := fs.ReadFile(fsys, ReasonsFile[1:])
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	reasons, err = ParseReasons(data)
	return reasons, err == nil, err
}

// ParseReasons reads the content of the file, as ReadReasons does.
func ParseReasons(data []byte) ([]PortReason, error) {
	if err := formatnum.CheckJSON(ReasonsFile, "format", data, ReasonsFormat); err != nil {
		return nil, err
	}
	var d reasonsDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("%s is malformed: %w", ReasonsFile, err)
	}
	return d.Reasons, nil
}

// ReasonOf returns the reason of the port, or "" when the list has none.
func ReasonOf(reasons []PortReason, proto string, port int) string {
	for _, r := range reasons {
		if r.Port == port && r.Protocol == proto {
			return r.Reason
		}
	}
	return ""
}
