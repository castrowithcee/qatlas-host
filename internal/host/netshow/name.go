package netshow

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// Verdict is the answer to whether a DNS name points to this host.
type Verdict string

// The verdicts of a name.
const (
	VerdictHere      Verdict = "here"      // an address of the name is an address of this host
	VerdictElsewhere Verdict = "elsewhere" // the name has addresses, none of them is of this host
	VerdictUnknown   Verdict = "unknown"   // no record, or the lookup failed
)

// PublicOnCommand is how an admin turns the lookup of the public address on.
const PublicOnCommand = "sudo qhost network public on"

// NameCheck is where a DNS name points, compared with this host.
type NameCheck struct {
	Name  string
	State DNSState
	Addrs []netip.Addr
	// Public says whether the public address of this host was part of the comparison, and why not.
	Public Public
}

// CheckName looks the name up and compares its addresses with those of this host: those of its interfaces and, only when
// an admin turned it on, its public address. It turns nothing on and makes no request to the service of the public
// address while the lookup is off.
func (s Sources) CheckName(ctx context.Context, name string) (NameCheck, error) {
	st, err := Read(s.StatePath)
	if err != nil {
		return NameCheck{}, err
	}
	if s.Interfaces == nil || s.Resolver == nil {
		return NameCheck{}, errors.New("the network of this host cannot be read")
	}
	r := Report{State: st, Public: s.public(ctx, st)}
	if r.Interfaces, err = s.Interfaces(); err != nil {
		return NameCheck{}, fmt.Errorf("interfaces: %w", err)
	}
	c := Checker{Resolver: s.Resolver, Here: r.hereAddrs()}
	addrs, state := c.dns(ctx, name)
	return NameCheck{Name: name, State: state, Addrs: addrs, Public: r.Public}, nil
}

// Verdict says whether the name points here, elsewhere or cannot be told.
func (n NameCheck) Verdict() Verdict {
	switch n.State {
	case DNSHere:
		return VerdictHere
	case DNSElsewhere:
		return VerdictElsewhere
	}
	return VerdictUnknown
}

// Text says the verdict in plain words, with the addresses where the name points elsewhere.
func (n NameCheck) Text() string {
	switch n.Verdict() {
	case VerdictHere:
		return n.Name + " points to this host."
	case VerdictElsewhere:
		list := make([]string, len(n.Addrs))
		for i, a := range n.Addrs {
			list[i] = a.String()
		}
		return fmt.Sprintf("%s still points elsewhere: %s is no address of this host.", n.Name, strings.Join(list, ", "))
	}
	if n.State == DNSFailed {
		return "The DNS lookup of " + n.Name + " failed, so it is not known where the name points."
	}
	return n.Name + " has no A or AAAA record yet, so it points nowhere."
}

// Hint says what an admin can do to make the comparison better, or "" when there is nothing to add. Without the public
// address a host behind address translation (NAT) cannot be recognized by the addresses of its interfaces.
func (n NameCheck) Hint() string {
	switch {
	case n.Public.Enabled && n.Public.Err != "":
		return "The public address of this host could not be asked (" + n.Public.Err + "), so only the addresses of its interfaces were compared."
	case !n.Public.Enabled && n.Verdict() != VerdictHere:
		return "The public address of this host is not asked for, so only the addresses of its interfaces were compared. If this host is behind " +
			"address translation (NAT), its public address is not one of them: turn the lookup on with '" + PublicOnCommand +
			"' (it tells an outside service the address of this host) and check again."
	}
	return ""
}
