package recipe

import (
	"errors"
	"net"
	"net/netip"
	"os"
)

// NetbirdInterface is the network interface the NetBird client creates when it is connected. The client names it
// wt0 on Linux unless told otherwise, and qhost does not tell it otherwise.
const NetbirdInterface = "wt0"

// NetbirdRecipeName is the name of the NetBird recipe.
const NetbirdRecipeName = "netbird"

// NetbirdState is how far NetBird is on this host.
type NetbirdState string

const (
	// NetbirdAbsent: neither qhost leads NetBird nor does its interface exist.
	NetbirdAbsent NetbirdState = "absent"
	// NetbirdWaiting: qhost leads the client but it has no address: no setup key yet, the management server cannot be
	// reached or the key was refused, or the container does not run. From outside the host these cannot be told apart.
	NetbirdWaiting NetbirdState = "waiting"
	// NetbirdConnected: the interface has an address.
	NetbirdConnected NetbirdState = "connected"
)

// NetbirdStatus is what qhost sees of NetBird without root and without Docker.
type NetbirdStatus struct {
	State NetbirdState
	// Led says qhost set the client up as a stack; false is a NetBird that was there before, which only shows.
	Led bool
	// Server is the management server qhost set up, empty when it does not lead the client.
	Server    string
	Addresses []netip.Addr
}

// NetbirdSource reads the host. Tests replace its parts.
type NetbirdSource struct {
	// Addresses are the addresses of the interface; none when it is missing.
	Addresses func() ([]netip.Addr, error)
	// State is the content of the state file of the recipes, nil when there is none.
	State func() ([]byte, error)
}

// SystemNetbird reads the interface and the state file of this host.
func SystemNetbird() NetbirdSource {
	return NetbirdSource{Addresses: interfaceAddresses, State: func() ([]byte, error) {
		b, err := os.ReadFile(StatePath)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return nil, nil // a user outside the group qhost cannot read it and sees the interface only
		}
		return b, err
	}}
}

// interfaceAddresses is a variable so that tests can stand in for the host.
var interfaceAddresses = func() ([]netip.Addr, error) {
	ifc, err := net.InterfaceByName(NetbirdInterface)
	if err != nil {
		return nil, nil // no such interface is no error
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && !p.Addr().IsLinkLocalUnicast() {
			out = append(out, p.Addr())
		}
	}
	return out, nil
}

// ReadNetbird reads what there is of NetBird. A state file that cannot be read counts as no lead.
func ReadNetbird(src NetbirdSource) (NetbirdStatus, error) {
	var st NetbirdStatus
	data, err := src.State()
	if err != nil {
		return st, err
	}
	if state, err := ParseState(data); err == nil {
		if e, ok := state.Recipes[NetbirdRecipeName]; ok {
			st.Led, st.Server = true, e.Settings["management-url"]
		}
	}
	if st.Addresses, err = src.Addresses(); err != nil {
		return st, err
	}
	switch {
	case len(st.Addresses) > 0:
		st.State = NetbirdConnected
	case st.Led:
		st.State = NetbirdWaiting
	default:
		st.State = NetbirdAbsent
	}
	return st, nil
}

// NetbirdRunning is the conflict check of the recipe: a client that is connected on this host is not touched.
func NetbirdRunning() error {
	addrs, err := interfaceAddresses()
	if err != nil {
		return err
	}
	if len(addrs) > 0 {
		return errors.New("NetBird is running on this host already (the interface " + NetbirdInterface +
			" has an address). qhost leaves it as it is and sets up no second client")
	}
	return nil
}
