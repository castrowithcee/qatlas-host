package hostchange

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
)

// The network actions change the one state file of the network display, netshow.StatePath: the domains an admin enters
// by hand and the setting of the lookup of the public address. They write nothing else and touch no network
// configuration and no DNS record. The file is written like any file (file.write), so the journal takes it back.
const (
	// ActionNetworkDomainAdd is "network.domain-add <domain>".
	ActionNetworkDomainAdd = "network.domain-add"
	// ActionNetworkDomainRemove is "network.domain-remove <domain>".
	ActionNetworkDomainRemove = "network.domain-remove"
	// ActionNetworkPublic is "network.public <on|off> [<https address of the service>]": it turns the lookup of the
	// public address on or off and, with an address, chooses the service. Without one the service stays as it was.
	ActionNetworkPublic = "network.public"
)

// networkRoot is put in front of the path of the state file; tests point it at a temporary tree.
var networkRoot = ""

// RegisterNetworkActions adds the network actions.
func RegisterNetworkActions(r *Registry) error {
	for _, d := range []struct {
		id   string
		plan func([]string) (Plan, error)
	}{
		{ActionNetworkDomainAdd, planNetworkDomain(true)},
		{ActionNetworkDomainRemove, planNetworkDomain(false)},
		{ActionNetworkPublic, planNetworkPublic},
	} {
		if err := r.Register(Definition{ID: d.id,
			Plan:    func(args []string, _ []byte) (Plan, error) { return d.plan(args) },
			Inverse: inverseFileWrite, CutOff: cutOff(cutOffFile)}); err != nil {
			return err
		}
	}
	return nil
}

func networkStatePath() string { return networkRoot + netshow.StatePath }

// planNetworkState writes the next state. The capture refuses when the file is not the one the plan was made from.
func planNetworkState(cur, next netshow.State, sentence string) (Plan, error) {
	old, err := cur.Marshal()
	if err != nil {
		return Plan{}, err
	}
	content, err := next.Marshal()
	if err != nil {
		return Plan{}, err
	}
	p, err := planFileWriteWith(FileArgs(networkStatePath()), content, func(path string) (fileState, error) {
		st, err := captureFile(path)
		if err == nil && st.Existed {
			// Compare the meaning, so a file in an older layout is not refused.
			now, perr := netshow.ParseState(st.Content)
			again, merr := now.Marshal()
			if perr != nil || merr != nil || !bytes.Equal(again, old) {
				return fileState{}, Refusef("%s changed since the plan was made; start again", netshow.StatePath)
			}
		}
		return st, err
	})
	p.Sentence = sentence + " It writes " + netshow.StatePath + " and nothing else: no network setting and no DNS record changes."
	return p, err
}

func readNetworkState() (netshow.State, error) {
	st, err := netshow.Read(networkStatePath())
	if err != nil {
		return netshow.State{}, Refusef("%v", err)
	}
	return st, nil
}

func planNetworkDomain(add bool) func([]string) (Plan, error) {
	id, verb := ActionNetworkDomainAdd, "Add"
	if !add {
		id, verb = ActionNetworkDomainRemove, "Remove"
	}
	return func(args []string) (Plan, error) {
		if len(args) != 1 {
			return Plan{}, Argf("%s takes the domain", id)
		}
		cur, err := readNetworkState()
		if err != nil {
			return Plan{}, err
		}
		next, err := cur.WithDomain(args[0])
		if !add {
			next, err = cur.WithoutDomain(args[0])
		}
		if err != nil {
			return Plan{}, Argf("%v", err)
		}
		domain := strings.ToLower(args[0])
		to := "to"
		if !add {
			to = "from"
		}
		return planNetworkState(cur, next, fmt.Sprintf("%s the domain %s %s the domains that qhost checks by hand (its DNS record and certificate are only read).", verb, domain, to))
	}
}

func planNetworkPublic(args []string) (Plan, error) {
	if len(args) < 1 || len(args) > 2 || (args[0] != "on" && args[0] != "off") {
		return Plan{}, Argf("%s takes on or off and optionally the https address of the service", ActionNetworkPublic)
	}
	cur, err := readNetworkState()
	if err != nil {
		return Plan{}, err
	}
	url := ""
	if len(args) == 2 {
		url = args[1]
	}
	next, err := cur.WithPublic(args[0] == "on", url)
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	if args[0] == "off" {
		return planNetworkState(cur, next, "Turn the lookup of the public address off: qhost stops asking an outside service for it.")
	}
	return planNetworkState(cur, next, fmt.Sprintf("Turn the lookup of the public address on: from now on qhost asks %s for it each time the network is read, "+
		"which tells that service the address of this host and that a program of this host asked.", next.LookupURL()))
}
