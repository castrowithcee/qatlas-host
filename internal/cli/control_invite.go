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
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/sshdinfo"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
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
	var o inviteOptions
	cmd := &cobra.Command{
		Use:   "invite [--id <station-id>] [--role read|propose] [--own-server[=<group>,...]] [--expires <duration>] [--address <host>] [--keep-backup-keys=false]",
		Short: "Invite a control station: print a token that lets it couple once (needs root)",
		Long:  controlInviteLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("control invite"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "inviting a control station is for a person, not for an agent",
					NextStep: "Ask the person who runs the host to run 'sudo qhost control invite'."}
			}
			if err := checkInviteOptions(&o); err != nil {
				return err
			}
			if err := requireControlAccount(o.role); err != nil {
				return err
			}
			return invite(c, program, secrets, gate, o)
		},
	}
	cmd.Flags().StringVar(&o.id, "id", "", "id the station gets on this host (default: generated)")
	cmd.Flags().StringVar(&o.role, "role", pairtoken.RoleRead, "role of the station: read or propose")
	cmd.Flags().DurationVar(&o.lifetime, "expires", defaultInviteLifetime, "how long the token stays valid, at most 24h")
	cmd.Flags().StringVar(&o.address, "address", "", "address the station connects to (default: first global address of this host)")
	cmd.Flags().BoolVar(&o.keepKeys, "keep-backup-keys", true, "let the station keep the keys of the backup targets of this host; =false for none")
	cmd.Flags().StringVar(&o.ownServer, "own-server", "", "with --role propose: let the station run these groups of actions on this host without an approval, all when no group is named")
	cmd.Flags().Lookup("own-server").NoOptDefVal = allGroups
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

const controlInviteLong = "Runs the action control.invite of 'qhost host apply' as root and prints a token, once. The token is one line to\n" +
	"paste into the control station. It holds the address and SSH port of this host, the type and SHA256 fingerprint\n" +
	"of its host key, the id and role the station gets, the end of the invitation and the private key of a single-use\n" +
	"login. The action adds the public part of that key to the key file of the account of the role, " + control.StationUser + " or\n" +
	control.StationProposeUser + ". The key allows one forced command that registers the permanent key of the station and\n" +
	"nothing else, and sshd refuses it after the end time; it is not a control station and answers no question. The\n" +
	"token is not stored and not logged, and cannot be shown again: invite again if it is lost. --role is read, the\n" +
	"default, for a station that only asks for the status, load, alerts, last backup, open updates and stacks of this\n" +
	"host, or propose for one that may also send proposals, which change nothing until an administrator of this host\n" +
	"applies them.\n" +
	"A station needs an approval for every change unless --own-server is given, for a station that is yours as this host\n" +
	"is: with --role propose it then runs the groups of actions of 'qhost control permission' on this host without an\n" +
	"approval from the start, all of them or those named as --own-server=<group>,<group>. Whoever takes over that\n" +
	"control station can do all of this on this host. Stacks of rootless instances are no part of the group stacks: an\n" +
	"admin with sudo allows them on that instance. The invitation gives the groups it shows, a later version of qhost\n" +
	"adds none, and only the key that the holder of the token couples gets them. An invitation that ends unused or is\n" +
	"taken back gives nothing. 'qhost control permission' lists and changes the permissions. The station needs a release\n" +
	"of qhost that knows such a token; an earlier one refuses it before it connects.\n" +
	"--expires is a duration, default 1h, at most 24h. --address is what the station connects to, by default the first\n" +
	"global address of this host. By default the station also keeps the keys of the backup targets of this host, so that the backups can still\n" +
	"be read when this host is lost: each key is encrypted so that only the station reads it, and the station gets\n" +
	"neither the address of a target nor the access to it. --keep-backup-keys=false leaves that out. It holds for the\n" +
	"pairing, so a station that is coupled already changes it only by coupling again: remove it here and invite it\n" +
	"anew. For targets that are set up already, run 'sudo qhost backup target keep-keys' once the station is coupled.\n" +
	"It first shows the sentence and the exact commands on standard error, then asks; --confirm skips the\n" +
	"question, for scripts and agents. Where nobody can answer, it changes nothing (exit code 2). The journal keeps the previous key file, so that 'qhost host undo' takes the invitation back.\n" +
	"It needs the account set up by 'sudo qhost update migrate'. An agent cannot run it."

// inviteOptions are the options of control invite.
type inviteOptions struct {
	id, role, address string
	lifetime          time.Duration
	keepKeys          bool
	// ownServer is allGroups, a list of groups with commas, or empty for an approval of every change.
	ownServer string
}

// allGroups stands for every group of this version in --own-server.
const allGroups = "all"

// groups are the groups --own-server gives.
func (o inviteOptions) groups() []string {
	switch o.ownServer {
	case "":
		return nil
	case allGroups:
		return stationperms.Groups()
	}
	return strings.Split(o.ownServer, ",")
}

func checkInviteOptions(o *inviteOptions) error {
	if o.id == "" {
		var b [3]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		o.id = "station-" + hex.EncodeToString(b[:])
	}
	switch {
	case !control.ValidStationID(o.id):
		return usageFailure("the id of a control station has 1 to 32 lowercase letters, digits and dashes", "Choose another --id.")
	case o.role != pairtoken.RoleRead && o.role != pairtoken.RolePropose:
		return usageFailure("the role of a control station is read or propose", "Leave out --role for read, or use --role propose.")
	case o.ownServer != "" && o.role != pairtoken.RolePropose:
		return usageFailure("--own-server needs --role propose: a station of the role read runs nothing on this host", "Add --role propose, or leave out --own-server.")
	case o.lifetime <= 0 || o.lifetime > hostchange.MaxInviteLifetime:
		return usageFailure("--expires must be more than 0 and at most 24h", "Use a duration such as 30m, 1h or 24h.")
	case o.address != "" && !control.ValidHostAddress(o.address):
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

func invite(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, gate *cobracli.Gate, o inviteOptions) error {
	info, err := inviteHost.sshd(c)
	if err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err,
			NextStep: "Check that the SSH server is installed and configured, and run the command as root."}
	}
	if o.address == "" {
		if o.address, err = inviteHost.address(); err != nil {
			return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err, NextStep: "Name the address with --address."}
		}
	}
	blob, private, err := newInviteKey()
	if err != nil {
		return changeFailed(err)
	}
	expires := changeEnv.now().UTC().Truncate(time.Second).Add(o.lifetime)
	token, err := pairtoken.Encode(pairtoken.Token{Address: o.address, Port: info.Port, HostKeyType: info.KeyType,
		HostKeyFingerprint: info.Fingerprint, ID: o.id, Role: o.role, Expires: expires, Key: private, OwnServer: o.ownServer != ""})
	if err != nil {
		return changeFailed(err)
	}
	secrets.Add(private)
	secrets.Add(token)
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "The token names the address %s, SSH port %d, the host key %s %s, the id %s, the role %s and the end %s UTC.\n",
		o.address, info.Port, info.KeyType, info.Fingerprint, o.id, o.role, expires.Format("2006-01-02 15:04:05"))
	args := []string{hostchange.ActionControlInvite, o.id, expires.Format(stationkeys.ExpiryLayout), blob}
	if o.keepKeys || o.role != pairtoken.RoleRead {
		args = append(args, o.role)
	}
	if o.keepKeys {
		args = append(args, hostchange.InviteKeepKeys)
	}
	if o.ownServer != "" {
		args = append(append(args, hostchange.InviteOwnServer, info.Fingerprint), o.groups()...)
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "The control station needs a release of qhost that knows a token for an own server; an earlier one refuses it before it connects.")
	}
	return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: args,
		question: "Invite the control station " + o.id + " with the role " + o.role + " and show its token?",
		before: func() error {
			_, err := fmt.Fprintln(c.ErrOrStderr(), "The token is shown only once and cannot be read again.")
			return err
		},
		fields: func() []output.Field { return []output.Field{{Name: "token", Value: token}} }})
}
