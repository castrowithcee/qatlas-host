// Package netshow shows the network of the host and checks it, and changes nothing: the interfaces with their
// addresses, the routes, the public address (only when an admin turned the lookup on), and for each domain whether its
// DNS record points to this host and when its certificate expires. The only state is /etc/qhost/network.json: the
// setting of the public address and the domains an admin entered by hand. The host change actions of hostchange write
// that file; everything else here reads.
package netshow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

const (
	// StatePath is the state file: root:qhost, 0640, readable by the administrators of the group qhost.
	StatePath = "/etc/qhost/network.json"
	// Format is the format number of the state file.
	Format = 1
	// DefaultPublicURL is the service the public address is asked from when the lookup is on and no other is chosen.
	// It answers the address the request came from as plain text and keeps no account.
	DefaultPublicURL = "https://api.ipify.org"
	// MaxDomains bounds the list of domains entered by hand, so that the state file stays below the size root writes.
	MaxDomains = 4000
)

// State is the content of the state file. The lookup of the public address is off until an admin turns it on, because
// it is a request to a service outside the host.
type State struct {
	Format       int      `json:"format"`
	PublicLookup bool     `json:"public_lookup"`
	PublicURL    string   `json:"public_url,omitempty"`
	Domains      []string `json:"domains,omitempty"`
}

// LookupURL is the service that is asked for the public address.
func (s State) LookupURL() string {
	if s.PublicURL == "" {
		return DefaultPublicURL
	}
	return s.PublicURL
}

// CheckURL accepts an https address without user name, query or fragment, and returns it as it is written.
func CheckURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(raw) > 200 {
		return "", errors.New("the service is an https address without user name, query or fragment, for example " + DefaultPublicURL)
	}
	return raw, nil
}

// WithPublic returns the state with the lookup turned on or off; an empty url keeps the service chosen before.
func (s State) WithPublic(on bool, raw string) (State, error) {
	if raw != "" {
		u, err := CheckURL(raw)
		if err != nil {
			return State{}, err
		}
		s.PublicURL = u
	}
	s.PublicLookup = on
	return s, nil
}

// WithDomain adds a domain to the list; one that is in it already is refused.
func (s State) WithDomain(domain string) (State, error) {
	d, err := routes.ValidDomain(domain)
	if err != nil {
		return State{}, err
	}
	if slices.Contains(s.Domains, d) {
		return State{}, fmt.Errorf("%s is in the list already", d)
	}
	if len(s.Domains) >= MaxDomains {
		return State{}, fmt.Errorf("the list holds %d domains at most", MaxDomains)
	}
	s.Domains = append(slices.Clone(s.Domains), d)
	slices.Sort(s.Domains)
	return s, nil
}

// WithoutDomain removes a domain from the list; one that is not in it is refused.
func (s State) WithoutDomain(domain string) (State, error) {
	d := strings.ToLower(domain)
	i := slices.Index(s.Domains, d)
	if i < 0 {
		return State{}, fmt.Errorf("%s is not in the list of domains entered by hand", d)
	}
	s.Domains = slices.Delete(slices.Clone(s.Domains), i, i+1)
	return s, nil
}

// Marshal writes the state in its stable form.
func (s State) Marshal() ([]byte, error) {
	s.Format = Format
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// ParseState reads the state. Another format number, an unknown field or a value that is not valid is refused and the
// file is never read in part. An empty file is the default state.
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
	if s.PublicURL != "" {
		if _, err := CheckURL(s.PublicURL); err != nil {
			return State{}, fmt.Errorf("%s holds a service that is not valid", StatePath)
		}
	}
	for _, d := range s.Domains {
		if v, err := routes.ValidDomain(d); err != nil || v != d {
			return State{}, fmt.Errorf("%s holds a domain that is not valid", StatePath)
		}
	}
	return s, nil
}

// Read reads the state at path; a missing file is the default state.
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
