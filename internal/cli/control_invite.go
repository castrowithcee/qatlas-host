package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/sshdinfo"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

const defaultInviteLifetime = time.Hour

// inviteHost is what the invitation reads of the host; tests replace it.
var inviteHost = struct {
	sshd    func(c *cobra.Command) (sshdinfo.Info, error)
	address func() (string, error)
}{sshd: readSSHD, address: defaultAddress}

// controlAccountRoot is prepended to the paths the check of the account reads; empty in production.
var controlAccountRoot string

func readSSHD(c *cobra.Command) (sshdinfo.Info, error) {
	out, err := sshdinfo.Config(c.Context())
	if err != nil {
		return sshdinfo.Info{}, err
	}
	return sshdinfo.Read(out, os.ReadFile)
}

var hostNamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func validAddress(a string) bool { return net.ParseIP(a) != nil || hostNamePattern.MatchString(a) }

// defaultAddress is the first global address of an interface of this host, IPv4 before IPv6. A host behind NAT
// or with a name for its address is reached by another one, which --address sets.
func defaultAddress() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	var v6 string
	for _, a := range addrs {
		ip, _, err := net.ParseCIDR(a.String())
		switch {
		case err != nil || !ip.IsGlobalUnicast():
		case ip.To4() != nil:
			return ip.String(), nil
		case v6 == "":
			v6 = ip.String()
		}
	}
	if v6 == "" {
		return "", fmt.Errorf("this host has no global address")
	}
	return v6, nil
}

// newInviteKey makes the key pair of the single-use login: the base64 blob of the public key for the key file
// and the private key in OpenSSH PEM form for the token. Nothing is written anywhere.
func newInviteKey() (blob, private string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(sshPub.Marshal()), string(pem.EncodeToMemory(block)), nil
}

func newControlInviteCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var id, role, address string
	lifetime := defaultInviteLifetime
	cmd := &cobra.Command{
		Use:   "invite [--id <station-id>] [--role read|propose] [--expires <duration>] [--address <host>]",
		Short: "Invite a control station: print a token that lets it couple once (needs root)",
		Long: "Runs the action control.invite of 'qhost host apply' as root and prints a token, once. The token is one line to\n" +
			"paste into the control station. It holds the address and SSH port of this host, the type and SHA256 fingerprint\n" +
			"of its host key, the id and role the station gets, the end of the invitation and the private key of a single-use\n" +
			"login. The action adds the public part of that key to the key file of the account of the role, " + control.StationUser + " or\n" +
			control.StationProposeUser + ". The key allows one forced command that registers the permanent key of the station and\n" +
			"nothing else, and sshd refuses it after the end time; it is not a control station and answers no question. The\n" +
			"token is not stored and not logged, and cannot be shown again: invite again if it is lost. --role is read, the\n" +
			"default, for a station that only asks for the status, load, alerts, last backup and open updates\n" +
			"of this host, or propose for one that may also\n" +
			"send proposals, which change nothing until an administrator of this host applies them. --expires is a duration,\n" +
			"default 1h, at most 24h. --address is what the station connects to, by default the first global address of this\n" +
			"host. It first shows the sentence and the exact commands on standard error; without --confirm it stops there\n" +
			"with exit code 2. The journal keeps the previous key file, so that 'qhost host undo' takes the invitation back.\n" +
			"It needs the account set up by 'sudo qhost update migrate'. An agent cannot run it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("control invite"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "inviting a control station is for a person, not for an agent",
					NextStep: "Ask the person who runs the host to run 'sudo qhost control invite'."}
			}
			if err := checkInviteOptions(&id, role, address, lifetime); err != nil {
				return err
			}
			if err := requireControlAccount(role); err != nil {
				return err
			}
			return invite(c, program, secrets, gate, id, role, address, lifetime)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "id the station gets on this host (default: generated)")
	cmd.Flags().StringVar(&role, "role", pairtoken.RoleRead, "role of the station: read or propose")
	cmd.Flags().DurationVar(&lifetime, "expires", defaultInviteLifetime, "how long the token stays valid, at most 24h")
	cmd.Flags().StringVar(&address, "address", "", "address the station connects to (default: first global address of this host)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func checkInviteOptions(id *string, role, address string, lifetime time.Duration) error {
	if *id == "" {
		var b [3]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		*id = "station-" + hex.EncodeToString(b[:])
	}
	switch {
	case !control.ValidStationID(*id):
		return usageFailure("the id of a control station has 1 to 32 lowercase letters, digits and dashes", "Choose another --id.")
	case role != pairtoken.RoleRead && role != pairtoken.RolePropose:
		return usageFailure("the role of a control station is read or propose", "Leave out --role for read, or use --role propose.")
	case lifetime <= 0 || lifetime > hostchange.MaxInviteLifetime:
		return usageFailure("--expires must be more than 0 and at most 24h", "Use a duration such as 30m, 1h or 24h.")
	case address != "" && !validAddress(address):
		return usageFailure("--address is an IP address or a host name without a port", "Give the address as 203.0.113.7 or host.example.org.")
	}
	return nil
}

// requireControlAccount stops with the reason when the account of role is not as the update makes it; it never sets
// the account up itself, since the update does that for every host.
func requireControlAccount(role string) error {
	account, ok := control.StationAccountOf(role)
	if !ok {
		return fmt.Errorf("no account for the role %s", role)
	}
	missing, err := controlHost(controlAccountRoot, account, nil).Missing()
	if err == nil && len(missing) == 0 {
		return nil
	}
	msg := "the account of the control stations is not set up (" + strings.Join(missing, ", ") + ")"
	if err != nil {
		msg = "the account of the control stations cannot be used: " + err.Error()
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: msg, NextStep: "Run 'sudo qhost update migrate', then restart the host service and invite again."}
}

func invite(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, gate *cobracli.Gate, id, role, address string,
	lifetime time.Duration) error {
	info, err := inviteHost.sshd(c)
	if err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err,
			NextStep: "Check that the SSH server is installed and configured, and run the command as root."}
	}
	if address == "" {
		if address, err = inviteHost.address(); err != nil {
			return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err, NextStep: "Name the address with --address."}
		}
	}
	blob, private, err := newInviteKey()
	if err != nil {
		return changeFailed(err)
	}
	expires := changeEnv.now().UTC().Truncate(time.Second).Add(lifetime)
	token, err := pairtoken.Encode(pairtoken.Token{Address: address, Port: info.Port, HostKeyType: info.KeyType,
		HostKeyFingerprint: info.Fingerprint, ID: id, Role: role, Expires: expires, Key: private})
	if err != nil {
		return changeFailed(err)
	}
	secrets.Add(private)
	secrets.Add(token)
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "The token names the address %s, SSH port %d, the host key %s %s, the id %s, the role %s and the end %s UTC.\n",
		address, info.Port, info.KeyType, info.Fingerprint, id, role, expires.Format("2006-01-02 15:04:05"))
	unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
	args := []string{hostchange.ActionControlInvite, id, expires.Format(stationkeys.ExpiryLayout), blob}
	if role != pairtoken.RoleRead {
		args = append(args, role)
	}
	if unconfirmed == nil {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "The token is shown only once and cannot be read again.")
	}
	return applyChangeWith(c, program, secrets, args, 0, unconfirmed, []output.Field{{Name: "token", Value: token}})
}
