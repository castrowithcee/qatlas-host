package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

const moveStdinUsage = "read the password as one line from standard input instead of the terminal; for a program that hands it over. Refused when standard input is a terminal"

// movePasswordFailure turns a password that cannot be asked for into words about the package instead of the vault.
func movePasswordFailure(err error) error {
	var f *cli.Failure
	if errors.As(err, &f) && errors.Is(f.Cause, vault.ErrNoTerminal) {
		return usageFailure("the password of the moving package is asked at a terminal, and none is attached",
			"Run the command at a terminal, for example over SSH, or hand the password over with --stdin.")
	}
	return err
}

// readMovePassword asks for the password at the terminal without echo, twice when it is a new one, or reads one line with
// --stdin. It never takes the password as an argument.
func readMovePassword(c *cobra.Command, secrets *redact.Redactor, stdin, isNew bool) ([]byte, error) {
	text := "Password of the moving package"
	if isNew {
		text = "New password for the moving package (at least " + fmt.Sprint(vpnhub.MinMovePassword) + " characters)"
	}
	values, err := readVaultSecrets(c, stdin, secretPrompt{text: text, repeat: isNew})
	if err != nil {
		return nil, movePasswordFailure(err)
	}
	secrets.Add(values[0])
	if isNew && len(values[0]) < vpnhub.MinMovePassword {
		return nil, usageFailure(fmt.Sprintf("the password has fewer than %d characters", vpnhub.MinMovePassword),
			"Choose a longer one: whoever has the file and a short password can run your hub.")
	}
	return []byte(values[0]), nil
}

// refuseAgent keeps the moving package from an agent: it holds the private key of the hub.
func refuseAgent(program *cobracli.Program, what string) error {
	if program.Agent() {
		return &cli.Failure{Code: output.CodePermission, Message: what + " is done by a person, not by an agent",
			NextStep: "Ask the person who runs the host to run it with sudo."}
	}
	return nil
}

func newVPNHubExportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var stdin bool
	cmd := &cobra.Command{
		Use:   "export <file> [--stdin]",
		Short: "On the old hub: write an encrypted moving package of the hub to a new file (needs root)",
		Long: "Runs the action vpn.hub-export as root: reads the private key of the hub from " + vpnhub.ConfigPath + " and puts it with the DNS name,\n" +
			"network, port and every host and device (with its internet setting) into a package that only a password you choose opens\n" +
			"(PBKDF2 with SHA-256, then AES-256-GCM). The file is new, belongs to you and has mode 0600; qhost never writes over a file.\n" +
			"The password is asked at the terminal without echo, twice, and has at least " + fmt.Sprint(vpnhub.MinMovePassword) + " characters; it is never an argument.\n" +
			"Nothing changes on this host: the hub keeps running until you remove it. Take the file to the new host, run\n" +
			"'sudo qhost vpn hub import <file>' there, point the DNS name to it, then run 'sudo qhost vpn hub remove' here, which deletes\n" +
			"the key. Whoever has the file and the password can run the hub: keep them apart and delete the file after the move.\n" +
			"An agent cannot run it. Without --confirm it shows the sentence and the command and exits with code 2.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn hub export"); err != nil {
				return err
			}
			if err := refuseAgent(program, "making a moving package"); err != nil {
				return err
			}
			path := args[0]
			if err := vpnhub.CheckConfigPath(path); err != nil {
				return usageFailure(err.Error(), "Name a new file in a folder that exists.")
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			var out bytes.Buffer
			run := changeRun{live: &out}
			if unconfirmed == nil {
				pw, err := readMovePassword(c, secrets, stdin, true)
				if err != nil {
					return err
				}
				defer clear(pw)
				run.secret = pw
			}
			var writeErr error
			run.fields = func() []output.Field {
				uid, gid := deviceFileOwner()
				if writeErr = vpnhub.WriteConfigFile(path, out.Bytes(), uid, gid); writeErr != nil {
					return []output.Field{{Name: "file_error", Value: writeErr.Error()}}
				}
				return []output.Field{{Name: "file", Value: path}, {Name: "mode", Value: "0600"}}
			}
			err := applyChangeTo(c, program, secrets, []string{hostchange.ActionVPNHubExport}, 0, unconfirmed, run)
			if err == nil && writeErr != nil {
				return hostError("vpn hub export", writeErr)
			}
			if err == nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "The moving package is in %s. Take it to the new host with the password, which is not in the file: "+
					"'sudo qhost vpn hub import %s' there. Delete the file once the move is done.\n", path, path)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, moveStdinUsage)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newVPNHubImportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var stdin bool
	cmd := &cobra.Command{
		Use:   "import <file> [--stdin]",
		Short: "On the new host: make this host the hub from a moving package (needs root)",
		Long: "Runs the action vpn.hub-import as root. It opens the package with its password and sets this host up as the hub like\n" +
			"'qhost vpn hub setup' does (WireGuard recipe if missing, forwarding, one ufw rule inside the network, the port opened with\n" +
			"the reason WireGuard, " + vpnhub.Unit + ", " + vpnhub.StatePath + "), but with the private key and the peers of the old hub, so no member and no\n" +
			"device changes. For devices that send their internet traffic through the hub it also adds the ufw route rule and the NAT\n" +
			"lines of 'qhost vpn devices add --internet'. It refuses a host that is a hub or a member already or has " + vpnhub.ConfigPath + ".\n" +
			"The package is checked and its password asked before the plan is shown, since the plan names what the package holds. After\n" +
			"the import it checks whether the DNS name of the hub points to this host. The old hub keeps running with the same key\n" +
			"until you point the DNS name here and run 'sudo qhost vpn hub remove' there. An agent cannot run it. Without --confirm it\n" +
			"shows the sentence and the commands and exits with code 2. 'sudo qhost host undo' takes the import back.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn hub import"); err != nil {
				return err
			}
			if err := refuseAgent(program, "taking over a hub from a moving package"); err != nil {
				return err
			}
			m, secret, err := openMoveFile(c, secrets, args[0], stdin)
			if err != nil {
				return err
			}
			defer clear(secret)
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			if err := ensureWireGuard(c, program, secrets, unconfirmed); err != nil {
				return err
			}
			run := changeRun{live: c.ErrOrStderr(), secret: secret, fields: func() []output.Field { return moveDNSFields(c.Context(), m.DNSName) }}
			action := append([]string{hostchange.ActionVPNHubImport}, hostchange.MoveArgs(m)...)
			err = applyChangeTo(c, program, secrets, action, 0, unconfirmed, run)
			if err == nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "This host is the hub %s now, with the key and the members of the old hub. Point the DNS name to this "+
					"host, check it with 'qhost vpn hub dns', then run 'sudo qhost vpn hub remove' on the old hub, which deletes its key. "+
					"Delete the package file once the move is done.\n", m.DNSName)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, moveStdinUsage)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// openMoveFile reads the package, asks for its password and opens it. It returns the content and the secret input of the
// action, which holds the package and the password; every value of them is known to the redactor.
func openMoveFile(c *cobra.Command, secrets *redact.Redactor, path string, stdin bool) (vpnhub.Move, []byte, error) {
	data, err := readMovePackage(path)
	if err != nil {
		return vpnhub.Move{}, nil, usageFailure(err.Error(), "Name the file that 'qhost vpn hub export' wrote on the old hub.")
	}
	pw, err := readMovePassword(c, secrets, stdin, false)
	if err != nil {
		return vpnhub.Move{}, nil, err
	}
	defer clear(pw)
	m, err := vpnhub.OpenMove(data, pw)
	if err != nil {
		return vpnhub.Move{}, nil, moveOpenFailure(err)
	}
	secrets.Add(m.PrivateKey)
	secret, err := hostchange.MoveSecret(data, pw)
	if err != nil {
		return vpnhub.Move{}, nil, err
	}
	secrets.Add(string(secret))
	return m, secret, nil
}

// moveOpenFailure says why a package did not open, without the content of it.
func moveOpenFailure(err error) error {
	if errors.Is(err, vpnhub.ErrWrongPassword) {
		return usageFailure(err.Error(), "Run the command again with the password you chose when you made the package.")
	}
	return usageFailure(err.Error(), "Use the file that 'qhost vpn hub export' wrote, unchanged.")
}

// readMovePackage reads the package file: a regular file, no link, of a size that a package has.
func readMovePackage(path string) ([]byte, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be opened (a link is refused): %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, vpnhub.MaxMovePackage+1))
	if err != nil || len(data) > vpnhub.MaxMovePackage {
		return nil, fmt.Errorf("%s cannot be read as a moving package", path)
	}
	return data, nil
}

// ensureWireGuard installs the recipe wireguard first when it is missing. An unconfirmed run shows the plan and ends with
// the missing confirmation; the caller goes on to show the next plan then.
func ensureWireGuard(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, unconfirmed error) error {
	if vpnEnv.wireGuardInstalled() {
		return nil
	}
	if err := applyChange(c, program, secrets, wireGuardRecipe(), 0, unconfirmed); err != nil && (unconfirmed == nil || !errors.Is(err, unconfirmed)) {
		return err
	}
	return nil
}

func newVPNHubDNSCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "dns",
		Short: "Show whether the DNS name of the hub points to this host",
		Long: "Looks up the DNS name of the hub of " + vpnhub.StatePath + " and compares its addresses with those of this host: the addresses of its\n" +
			"interfaces and, only if you turned it on with '" + netshow.PublicOnCommand + "', its public address. It says that the name points here,\n" +
			"that it still points elsewhere (with the addresses), or that it is not known (no record, or the lookup failed). It turns nothing on and\n" +
			"sets no DNS record; it needs no root. Use it after 'qhost vpn hub import', before you remove the old hub.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			st, err := vpnhub.Read(vpnEnv.statePath)
			if err != nil {
				return hostError("vpn hub dns", err)
			}
			if st.Hub == nil {
				return usageFailure("this host is not the hub of a WireGuard network", "Run this on the host that is the hub, or import the moving package first.")
			}
			fields := moveDNSFields(c.Context(), st.Hub.DNSName)
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
		},
	}
}

// moveDNSFields are the fields of the check of the DNS name of the hub.
func moveDNSFields(ctx context.Context, name string) []output.Field {
	n, err := netSources().CheckName(ctx, name)
	if err != nil {
		return []output.Field{{Name: "dns_name", Value: name}, {Name: "dns", Value: string(netshow.VerdictUnknown)},
			{Name: "dns_text", Value: "The DNS name could not be checked: " + err.Error()}}
	}
	addrs := make([]string, len(n.Addrs))
	for i, a := range n.Addrs {
		addrs[i] = a.String()
	}
	fields := []output.Field{{Name: "dns_name", Value: name}, {Name: "dns", Value: string(n.Verdict())}, {Name: "dns_text", Value: n.Text()},
		{Name: "dns_addresses", Value: strings.Join(addrs, ", ")}, {Name: "public_address_checked", Value: n.Public.Enabled && n.Public.Err == ""}}
	if h := n.Hint(); h != "" {
		fields = append(fields, output.Field{Name: "dns_hint", Value: h})
	}
	return fields
}
