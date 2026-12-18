package pairings

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// MaxRelayName is the longest name of a service, a person or a machine of qrelay, in characters.
const MaxRelayName = 200

var (
	// ErrRoute is the base of every way that is not valid.
	ErrRoute = errors.New("the way to the host is not valid")
	// ErrLastRoute is a change that leaves a host without a way.
	ErrLastRoute = errors.New("the host would have no way left")
	// ErrRouteTaken is a change that gives a host the name of another one.
	ErrRouteTaken = errors.New("another coupled host has this name already")
)

// Relay is the way to a host over qrelay: a service of a machine of a person, as qrelay names them.
type Relay struct {
	Service string `json:"service"`
	Person  string `json:"person"`
	Machine string `json:"machine"`
}

// Check returns an error wrapping ErrRoute unless each name can be one argument of the program qrelay.
func (r Relay) Check() error {
	for _, n := range []struct{ what, name string }{{"service", r.Service}, {"person", r.Person}, {"machine", r.Machine}} {
		fault := ""
		switch {
		case strings.TrimSpace(n.name) == "":
			fault = "is empty"
		case strings.HasPrefix(n.name, "-"):
			fault = "begins with a hyphen"
		case utf8.RuneCountInString(n.name) > MaxRelayName:
			fault = fmt.Sprintf("is longer than %d characters", MaxRelayName)
		case !utf8.ValidString(n.name) || strings.ContainsFunc(n.name, func(r rune) bool { return !unicode.IsPrint(r) }):
			fault = "holds a character that does not print"
		}
		if fault != "" {
			return fmt.Errorf("%w: the name of the %s in qrelay %s", ErrRoute, n.what, fault)
		}
	}
	return nil
}

// checkRoute checks the ways of p: a direct one, one over qrelay or both.
func (p Pairing) checkRoute() error {
	switch {
	case p.Address == "" && p.Port == 0 && p.Relay == nil:
		return ErrLastRoute
	case (p.Address == "") != (p.Port == 0) || p.Port < 0 || p.Port > 65535:
		return fmt.Errorf("%w: the address or the port is missing or out of range", ErrRoute)
	case p.Relay != nil:
		return p.Relay.Check()
	}
	return nil
}

// sameRoute reports whether a and b are reached the same way: at the same address or, without one, through the same
// service in qrelay.
func sameRoute(a, b Pairing) bool {
	if a.Address != "" || b.Address != "" {
		return a.Address == b.Address && a.Port == b.Port
	}
	return a.Relay != nil && b.Relay != nil && *a.Relay == *b.Relay
}

// RouteChange is a change of the ways to a host. A nil Relay and an empty Address leave what stands; RelayOnly takes the
// direct way away.
type RouteChange struct {
	Relay     *Relay
	RelayOnly bool
	Address   string
	Port      int
}

// SetRoute changes the ways to the host called host, by name of the pairing, and returns the pairing with them.
func (s *Store) SetRoute(host string, c RouteChange, name func(Pairing) string) (Pairing, error) {
	return s.changeRoute(host, name, func(p *Pairing) error {
		if c.Relay != nil {
			p.Relay = c.Relay
		}
		switch {
		case c.Address != "" && c.RelayOnly:
			return fmt.Errorf("%w: it cannot be over qrelay only and have an address", ErrRoute)
		case c.Address != "" && !control.ValidHostAddress(c.Address):
			return fmt.Errorf("%w: this is no IP address and no host name", ErrRoute)
		case c.Address != "" || c.Port != 0:
			p.Address, p.Port = c.Address, c.Port
		case c.RelayOnly:
			p.Address, p.Port = "", 0
		}
		return nil
	})
}

// ClearRelay takes the way over qrelay away from the host called host and returns its pairing.
func (s *Store) ClearRelay(host string, name func(Pairing) string) (Pairing, error) {
	return s.changeRoute(host, name, func(p *Pairing) error { p.Relay = nil; return nil })
}

func (s *Store) changeRoute(host string, name func(Pairing) string, edit func(*Pairing) error) (Pairing, error) {
	var changed Pairing
	err := s.change(func(d doc, _ currentKey) (doc, error) {
		i := indexOfHost(d.Pairings, host, name)
		if i < 0 {
			return d, fmt.Errorf("%w: %s", ErrUnknownHost, host)
		}
		p := d.Pairings[i]
		if err := edit(&p); err != nil {
			return d, err
		}
		if err := p.checkRoute(); err != nil {
			return d, err
		}
		// A host is named after its way, so two hosts with one name could not be told apart.
		if j := indexOfHost(d.Pairings, name(p), name); j >= 0 && j != i {
			return d, fmt.Errorf("%w: %s", ErrRouteTaken, name(p))
		}
		d.Pairings[i], changed = p, p
		return d, nil
	})
	return changed, err
}
