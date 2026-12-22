package hostchange

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// stepVPNMove is the built-in step of the moving of the hub, run as root by qhost itself. Its secret input is the password
// (export) or MoveInput (config, state); never an argument. It returns output only for export.
//
//	export                                              reads the key and state of the hub and returns the package
//	config|config-no-nat|state <dns-name> <network> <port> <hosts> <devices> <internet>
//	                                                    opens the package and creates the configuration of the new hub
//	                                                    with the key and the peers of the package (config, or
//	                                                    config-no-nat where the firewall does the NAT) or the state
//	                                                    file with the members (state), after checking that the package
//	                                                    holds what the arguments say
const stepVPNMove = "vpn-hub-move"

func runVPNMoveStep(c Command) ([]byte, error) {
	a := c.Argv[1:]
	switch {
	case len(a) == 1 && a[0] == "export":
		return exportMove(c.Secret)
	case len(a) == 7 && (a[0] == "config" || a[0] == "config-no-nat" || a[0] == "state"):
		m, err := openMoveInput(c.Secret, a[1:])
		if err != nil {
			return nil, err
		}
		if a[0] == "state" {
			return nil, writeMoveState(m)
		}
		return nil, writeMoveConfig(m, a[0] == "config")
	}
	return nil, fmt.Errorf("built-in step %s has the wrong arguments", stepVPNMove)
}

// exportMove returns the package of the hub of this host, sealed with the password.
func exportMove(password []byte) ([]byte, error) {
	st, err := vpnhub.Read(vpnPath(vpnhub.StatePath))
	if err != nil {
		return nil, err
	}
	cur, err := captureFile(vpnPath(vpnhub.ConfigPath))
	if err != nil || !cur.Existed {
		return nil, fmt.Errorf("%s cannot be read", vpnhub.ConfigPath)
	}
	defer clear(cur.Content)
	private, err := vpnhub.PrivateKeyOf(cur.Content)
	if err != nil {
		return nil, err
	}
	m, err := vpnhub.NewMove(st, private)
	if err != nil {
		return nil, err
	}
	return vpnhub.SealMove(m, password)
}

// openMoveInput opens the package of the secret input and checks that it is the one the arguments name.
func openMoveInput(secret []byte, args []string) (vpnhub.Move, error) {
	var in MoveInput
	if err := json.Unmarshal(secret, &in); err != nil {
		return vpnhub.Move{}, errors.New("the secret input is not a package with its password")
	}
	m, err := vpnhub.OpenMove([]byte(in.Package), []byte(in.Password))
	if err != nil {
		return vpnhub.Move{}, err
	}
	if got := MoveArgs(m); !slices.Equal(got, args) {
		return vpnhub.Move{}, Refusef("the package does not hold what the plan was made for; start again")
	}
	return m, nil
}

func writeMoveConfig(m vpnhub.Move, nat bool) error {
	conf, err := m.Config(nat)
	if err != nil {
		return err
	}
	defer clear(conf)
	return writeNewVPNConfig(conf)
}

func writeMoveState(m vpnhub.Move) error {
	return changeVPNState(func(st *vpnhub.State) error {
		if st.Hub != nil || st.Membership != nil {
			return errors.New("this host is a hub or a member already")
		}
		moved, err := m.State()
		if err != nil {
			return err
		}
		*st = moved
		return nil
	})
}
