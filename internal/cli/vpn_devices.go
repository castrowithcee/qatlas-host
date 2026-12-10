package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
	"github.com/castrowithcee/qatlas-host/internal/qrcode"
)

// deviceFileOwner is the admin behind sudo, who gets the file of a device; 0 keeps it with root. Tests replace it.
var deviceFileOwner = func() (uid, gid int) {
	uid, _ = strconv.Atoi(os.Getenv("SUDO_UID"))
	gid, _ = strconv.Atoi(os.Getenv("SUDO_GID"))
	return uid, gid
}

func newVPNDevicesCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "On the hub: add your own devices, such as a phone or a laptop, and remove them",
		Long: "A device joins the network of the hub with a configuration for its WireGuard app. 'devices add' makes its key and\n" +
			"shows the configuration once as a QR code, or takes the public key that the app made. Devices are members of the hub:\n" +
			"'qhost vpn members list' shows them. See 'qhost help vpn-hub'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(newVPNDevicesAddCommand(program, secrets), newVPNMemberChangeCommand(program, secrets, "remove <name>",
		"Remove a device from the network (needs root)", hostchange.ActionVPNMemberRemove,
		"Runs the action vpn.member-remove as root. The device is taken off the running interface and out of "+vpnhub.ConfigPath+" and\n"+
			vpnhub.StatePath+"; it can no longer reach the hub or the other members. Its configuration on the device stays.\n"+
			"'sudo qhost host undo' adds it again with the same key."))
	return cmd
}

const vpnDevicesAddLong = "Runs the action vpn.device-add as root. The device gets the next free address of the network and the hub as its only\n" +
	"peer; the hub adds it as a peer to " + vpnhub.ConfigPath + ", reloads " + vpnhub.Unit + " so that the running interface takes it,\n" +
	"and records it as a device in " + vpnhub.StatePath + ".\n\n" +
	"Without --key qhost makes the key pair of the device here with wg genkey and shows its configuration once: as a QR code for\n" +
	"the WireGuard app and as text, and with --file also in a new file that belongs to you (mode 0600, never over an existing\n" +
	"file). qhost keeps no copy of the private key; no journal, log, state file or argument holds it, and an agent cannot run it.\n" +
	"Delete the file once the device has the configuration. A lost configuration means removing the device and adding it again.\n" +
	"With --key <public-key> the app of the device made the key pair; qhost adds only the public key and shows the configuration\n" +
	"without a private key, for you to fill into the app.\n\n" +
	"By default only the traffic for the network goes through the hub. With --internet --dns <ip> the device sends all its\n" +
	"traffic through the hub (AllowedIPs 0.0.0.0/0) and asks the DNS server you name. The hub then forwards the internet\n" +
	"traffic of such devices and translates their addresses (NAT, they appear on the internet with the address of the hub):\n" +
	"the first such device adds a ufw route rule from " + vpnhub.Interface + " to the outside for the network, a MASQUERADE rule of\n" +
	"iptables at once and PostUp and PreDown lines in " + vpnhub.ConfigPath + "; the last one removed takes them away again.\n" +
	"With --output json the field config holds the configuration. The hub must run. Without --confirm it shows the\n" +
	"sentence and the commands and exits with code 2. 'sudo qhost host undo' takes the device out again."

func newVPNDevicesAddCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var flags deviceFlags
	cmd := &cobra.Command{
		Use:   "add <name> [--key <public-key>] [--internet --dns <ip>] [--file <path>]",
		Short: "Add a device and show its configuration once as a QR code (needs root)",
		Long:  vpnDevicesAddLong,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("vpn devices add"); err != nil {
				return err
			}
			action, err := deviceAction(program, args[0], flags)
			if err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			var out bytes.Buffer
			conf, written := "", ""
			fields := func() []output.Field {
				conf = out.String()
				if private, err := vpnhub.PrivateKeyOf([]byte(conf)); err == nil {
					secrets.Add(private)
				}
				f := deviceFields(program, args[0], conf)
				if flags.file == "" {
					return f
				}
				if err := writeDeviceFile(flags.file, conf); err != nil {
					return append(f, output.Field{Name: "file_error", Value: err.Error()})
				}
				written = flags.file
				return append(f, output.Field{Name: "file", Value: flags.file})
			}
			err = applyChangeTo(c, program, secrets, action, 0, unconfirmed, changeRun{live: &out, fields: fields})
			if err == nil && conf != "" && program.Format() == output.FormatTable {
				showDeviceConfig(c.OutOrStdout(), c.ErrOrStderr(), conf, flags.key == "", written)
			}
			return err
		},
	}
	cmd.Flags().StringVar(&flags.key, "key", "", "public key that the WireGuard app of the device made")
	cmd.Flags().BoolVar(&flags.internet, "internet", false, "send all traffic of the device through the hub, not only the network (needs --dns)")
	cmd.Flags().StringVar(&flags.dns, "dns", "", "IP address of the DNS server of a device with --internet")
	cmd.Flags().StringVar(&flags.file, "file", "", "also write the configuration to this new file, which belongs to you")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// deviceFlags are the options of 'vpn devices add'.
type deviceFlags struct {
	key, dns, file string
	internet       bool
}

// deviceAction checks the input before anything runs and returns the action with its arguments.
func deviceAction(program *cobracli.Program, name string, flags deviceFlags) ([]string, error) {
	key, file := flags.key, flags.file
	if err := vpnhub.CheckMemberName(name); err != nil {
		return nil, usageFailure(err.Error(), "Give the device a short name such as phone-anna.")
	}
	if key != "" && vpnhub.CheckKey(key) != nil {
		return nil, usageFailure("--key is not a public WireGuard key", "Copy the public key from the WireGuard app of the device: 44 characters that end in =.")
	}
	if key == "" && program.Agent() {
		return nil, &cli.Failure{Code: output.CodePermission, Message: "the private key of a device is shown to a person, not to an agent",
			NextStep: "Ask the person who runs the host to run 'sudo qhost vpn devices add " + name + "'."}
	}
	if file != "" {
		if _, err := os.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
			return nil, usageFailure(file+" exists already; qhost never writes the configuration over a file", "Name a new file, or leave --file out.")
		}
		if fi, err := os.Stat(filepath.Dir(file)); err != nil || !fi.IsDir() {
			return nil, usageFailure("the folder of "+file+" does not exist", "Name a file in a folder that exists.")
		}
	}
	reach, err := deviceReach(flags)
	if err != nil {
		return nil, err
	}
	action := append([]string{hostchange.ActionVPNDeviceAdd, name}, reach...)
	if key != "" {
		action = append(action, key)
	}
	return action, nil
}

// deviceReach are the arguments of the action for --internet and --dns: a DNS server goes with the internet only.
func deviceReach(flags deviceFlags) ([]string, error) {
	switch {
	case !flags.internet && flags.dns != "":
		return nil, usageFailure("--dns belongs to --internet", "Add --internet, or leave --dns out: a device of the network only keeps its own DNS.")
	case !flags.internet:
		return []string{hostchange.DeviceReachVPN}, nil
	case flags.dns == "":
		return nil, usageFailure("--internet needs --dns with the IP address of a DNS server for the device",
			"Name a DNS server that the device reaches through the hub, such as the one of your network or of your provider.")
	}
	if _, err := vpnhub.CheckDNSServer(flags.dns); err != nil {
		return nil, usageFailure(err.Error(), "Give --dns as an IP address.")
	}
	return []string{hostchange.DeviceReachInternet, flags.dns}, nil
}

// deviceFields are the fields of the report of an added device. A table shows the configuration after the report
// instead, with its QR code.
func deviceFields(program *cobracli.Program, name, conf string) []output.Field {
	fields := []output.Field{{Name: "device", Value: name}}
	if st, err := vpnhub.Read(vpnEnv.statePath); err == nil {
		if i := slices.IndexFunc(st.Members, func(m vpnhub.Member) bool { return m.Name == name }); i >= 0 {
			fields = append(fields, output.Field{Name: "address", Value: st.Members[i].Address}, output.Field{Name: "public_key", Value: st.Members[i].PublicKey})
		}
	}
	if program.Format() != output.FormatTable {
		fields = append(fields, output.Field{Name: "config", Value: conf})
	}
	return fields
}

// writeDeviceFile creates the file of the configuration: never over an existing file or a link, mode 0600, owned by the
// admin behind sudo. A file it could not finish is removed again.
func writeDeviceFile(path, conf string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("the file was not written: %w", err)
	}
	err = f.Chmod(0o600)
	if uid, gid := deviceFileOwner(); err == nil && uid > 0 {
		err = f.Chown(uid, gid)
	}
	if err == nil {
		_, err = f.WriteString(conf)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("the file was not written: %w", err)
	}
	return nil
}

// showDeviceConfig writes the configuration of the device, with a key of qhost also as a QR code, and what to do with it.
func showDeviceConfig(out, errOut io.Writer, conf string, withQR bool, file string) {
	if withQR {
		if code, err := qrcode.Encode([]byte(conf)); err == nil {
			_, _ = fmt.Fprint(out, "\n"+code.Terminal())
		}
	}
	_, _ = fmt.Fprint(out, "\n"+conf)
	note := "Fill these values into the tunnel that the WireGuard app of the device made; its private key stays there."
	if withQR {
		note = "This is the only time qhost shows the private key of the device: scan the QR code with the WireGuard app of the device, " +
			"or import the text. qhost keeps no copy; if it is lost, remove the device and add it again."
	}
	if file != "" {
		note += " Delete " + file + " once the device has the configuration."
	}
	_, _ = fmt.Fprintln(errOut, "\n"+strings.TrimSpace(note))
}
