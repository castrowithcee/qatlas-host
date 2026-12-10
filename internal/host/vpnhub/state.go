package vpnhub

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// Format is the format number of the state file.
const Format = 1

// State is /etc/qhost/vpn.json: root:qhost, 0640, readable by the administrators of the group qhost. It holds no key.
// It does not exist before the hub is set up.
type State struct {
	Format int  `json:"format"`
	Hub    *Hub `json:"hub,omitempty"`
}

// Hub is the hub that this host is.
type Hub struct {
	Interface string `json:"interface"`
	DNSName   string `json:"dns_name"`
	Network   string `json:"network"`
	Address   string `json:"address"`
	Port      int    `json:"port"`
}

// NewHub is the hub of the settings.
func NewHub(s Settings) Hub {
	return Hub{Interface: Interface, DNSName: s.DNSName, Network: s.Network.String(), Address: s.HubAddress().Addr().String(), Port: s.Port}
}

// Settings are the settings the hub was set up with.
func (h Hub) Settings() (Settings, error) {
	p, err := netip.ParsePrefix(h.Network)
	if err != nil {
		return Settings{}, fmt.Errorf("%s holds a network that is not valid", StatePath)
	}
	return ParseSettings(h.DNSName, p.String(), fmt.Sprint(h.Port))
}

// Marshal writes the state in its stable form.
func (s State) Marshal() ([]byte, error) {
	s.Format = Format
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// ParseState reads the state. Another format number, an unknown field or a hub that is not valid is refused and the
// file is never read in part. An empty file counts as no hub.
func ParseState(data []byte) (State, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return State{Format: Format}, nil
	}
	if err := formatnum.CheckJSON(StatePath, "format", data, Format); err != nil {
		return State{}, err
	}
	var s State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", StatePath, err)
	}
	if s.Hub != nil {
		if _, err := s.Hub.Settings(); err != nil || s.Hub.Interface != Interface {
			return State{}, fmt.Errorf("%s holds a hub that is not valid", StatePath)
		}
	}
	return s, nil
}

// Read reads the state at path; a missing file is no hub.
func Read(path string) (State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{Format: Format}, nil
	}
	if err != nil {
		return State{}, err
	}
	return ParseState(data)
}
