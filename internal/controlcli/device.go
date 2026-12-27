package controlcli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
)

// deviceTextNote says how the texts pass from one device to the other.
const deviceTextNote = "The text holds no secret and starts with qhost-, ends with a point and may be broken into lines. It is written to standard\n" +
	"output and everything else to standard error, so '> file' keeps the text alone; with --output json or toon it is the field text.\n" +
	"It is pasted at the terminal, or read from a program or a file with --stdin. Treat a text from someone else with care: compare the\n" +
	"names and fingerprints that are shown before you confirm."

func newDeviceCommand(program *cobracli.Program, env Env) *cobra.Command {
	group := &cobra.Command{
		Use:   "device",
		Short: "Bring a new device to the hosts a control station is coupled to (needs root, but not for your own control station)",
		Long: "A new device, on a server or on your own computer, gets the hosts and groups of a control station that is coupled already,\n" +
			"without a token for each host. Every device keeps a key of its own, no private key leaves it, and each host decides itself:\n" +
			"1. request on the new device prints a text with its name and its public keys.\n" +
			"2. propose on the coupled control station takes that text, asks each host to admit the device and prints the list of the hosts.\n" +
			"3. import on the new device takes the list. The hosts wait there until an administrator of each one applies the proposal.\n" +
			"The kept backup keys and the permissions of the coupled control station do not come along. An agent cannot run any of it." + ownHelp,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newDeviceRequestCommand(program, env), newDeviceProposeCommand(program, env), newDeviceImportCommand(program, env))
	return group
}

func newDeviceRequestCommand(program *cobracli.Program, env Env) *cobra.Command {
	return &cobra.Command{
		Use:   "request <name>",
		Short: "On the new device: print its name and public keys as a text (needs root, but not for your own control station)",
		Long: "Prints the text that 'qhost control device propose' takes on a control station that is coupled already: a format number, the\n" +
			"name, the public SSH key of this control station and the public key for the backup keys of the hosts. The name has 1 to 32\n" +
			"lowercase letters, digits and dashes, starts with a letter or digit and becomes the id of this device on each host. The keys\n" +
			"are made on first use; your own control station is made as with 'qhost control redeem' when there is none yet. No host is\n" +
			"contacted. The text can be printed again. After 'qhost control rekey' the hosts would admit a key this device no longer has,\n" +
			"so make a new text then.\n" + deviceTextNote + ownHelp,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			b, err := env.openDevice(c, program, "request")
			if err != nil {
				return err
			}
			defer b.Close()
			if !control.ValidStationID(args[0]) {
				return clitext.UsageFailure("the name of a device has 1 to 32 lowercase letters, digits and dashes and starts with a letter or digit", "Choose a name such as laptop.")
			}
			if err := b.Open(c, true); err != nil {
				return err
			}
			var res control.DeviceRequestResult
			if err := b.Run(c.Context(), control.ControlDeviceTimeout, control.ControlDeviceRequestCommand, control.DeviceRequestArgs{Name: args[0]}, &res); err != nil {
				return deviceFailure(b, err)
			}
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "This device is %s with the key %s.\nTake the text to a control station that is coupled already and run "+
				"'qhost control device propose' there, with sudo where its host service is the control station. Compare the name and the key there.\n", res.Name, res.Fingerprint)
			return writeDeviceText(c, program, res.Text, []output.Field{{Name: "name", Value: res.Name}, {Name: "fingerprint", Value: res.Fingerprint}})
		},
	}
}

func newDeviceProposeCommand(program *cobracli.Program, env Env) *cobra.Command {
	var gate *cobracli.Gate
	var stdin, planOnly bool
	var group string
	var a control.DeviceProposeArgs
	cmd := &cobra.Command{
		Use:   "propose --role read|propose [--group <name>] [--reason <text>] [--stdin]",
		Short: "On a coupled control station: propose a new device to its hosts and print the list for it (needs root, but not for your own control station)",
		Long: "Takes the text of 'qhost control device request' and shows the name and the key fingerprint of the new device. Then it asks each\n" +
			"coupled host how the device stands there. Without --confirm it stops there with exit code 2. With --confirm it proposes the\n" +
			"device once to every host that gave this control station the role propose and has no proposal for it, and prints the list for\n" +
			"the device: address, port, host key, way over qrelay, group, and the id, role and state of the device on each host.\n" +
			"Nothing changes on a host until an administrator there applies the proposal, which grants access to that device.\n" +
			"--role is the role the device gets, read or propose. A host that gave this control station the role read, or has an earlier\n" +
			"release, takes the device with a token of its own only; an unreachable one gets the proposal when you run the command again.\n" +
			"next_step says so for each. Run it again at any time: it sends nothing twice, reads the states anew and prints the list\n" +
			"again. A rejected proposal is not sent again. One that expired, failed or was withdrawn is.\n" +
			"--group limits it to the hosts of one group, also to split a list that is too long.\n" + deviceTextNote + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if c.Flags().Changed("group") {
				a.Group = &group
			}
			return proposeDevice(c, program, env, clitext.ConsentOf(program, gate).ShowOnly(planOnly), stdin, a)
		},
	}
	cmd.Flags().StringVar(&a.Role, "role", "", "role the device gets on the hosts: read or propose (required)")
	cmd.Flags().StringVar(&group, "group", "", "only the hosts of this group; an empty name means those without a group")
	cmd.Flags().StringVar(&a.Reason, "reason", "", "why, in at most 500 characters; the administrator of the host reads it")
	addDeviceStdin(cmd, &stdin)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	clitext.AddPlanFlag(cmd, &planOnly)
	return cmd
}

func newDeviceImportCommand(program *cobracli.Program, env Env) *cobra.Command {
	var gate *cobracli.Gate
	var stdin, planOnly bool
	cmd := &cobra.Command{
		Use:   "import [--stdin]",
		Short: "On the new device: take the list of hosts and show which of them admitted it (needs root, but not for your own control station)",
		Long: "Takes the list of 'qhost control device propose' and shows what it adds. Without --confirm it stops there with exit code 2. With\n" +
			"--confirm it keeps the new hosts with their group and asks every host at once: the host key must be the one in the list, or\n" +
			"nothing is sent.\n" +
			"outcome is new, updated (a waiting host whose state, id or role changed), kept (already here, nothing changes), conflict\n" +
			"(another host is coupled at this address; nothing changes) or skipped (rejected, or to be coupled with a token). A host that is\n" +
			"coupled already is never changed.\n" +
			"state is admitted once the host accepted a login of this device. Before that it is what the coupled control station last read\n" +
			"there, such as open or rejected: this device cannot tell them apart by itself. For the present state run propose there again\n" +
			"and import the new list. A waiting host is asked with the others and is a coupled host like any other from its first login on;\n" +
			"'qhost control hosts' shows it.\n" +
			"The list is taken only by the device whose key it names.\n" + deviceTextNote + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return importDevice(c, program, env, clitext.ConsentOf(program, gate).ShowOnly(planOnly), stdin)
		},
	}
	addDeviceStdin(cmd, &stdin)
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	clitext.AddPlanFlag(cmd, &planOnly)
	return cmd
}

func addDeviceStdin(cmd *cobra.Command, stdin *bool) {
	cmd.Flags().BoolVar(stdin, "stdin", false, "read the text from standard input instead of the terminal; refused when standard input is a terminal")
}

// openDevice opens the backend for the command 'control device <name>', which no agent runs.
func (e Env) openDevice(c *cobra.Command, program *cobracli.Program, name string) (Backend, error) {
	b, err := e.open(c, "device "+name, "control device "+name, true)
	if err != nil {
		return nil, err
	}
	if program.Agent() {
		b.Close()
		return nil, &cli.Failure{Code: output.CodePermission, Message: "bringing a device to the hosts is for a person, not for an agent",
			NextStep: onThisHost(b, "Ask the person who runs this host to run 'sudo qhost control device "+name+"'.")}
	}
	return b, nil
}

// readDeviceText reads a text, which is no secret and may have several lines.
func (e Env) readDeviceText(c *cobra.Command, stdin bool, what string) (string, error) {
	in := e.Terminal.Stdin()
	f, ok := in.(*os.File)
	terminal := ok && e.Terminal.IsTerminal(f)
	switch {
	case stdin && terminal:
		return "", clitext.UsageFailure("--stdin reads what a program hands over, not what a person types", "Run the command without --stdin to paste the text.")
	case !stdin && !terminal:
		return "", clitext.UsageFailure("the text is pasted by a person at a terminal, and none is attached", "Run the command at a terminal, or pipe the text in with --stdin.")
	case terminal:
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Paste %s, all lines of it, and press enter:\n", what)
	}
	text, err := devicetext.Read(bufio.NewReader(in))
	if err != nil {
		return "", &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the text", NextStep: "Run the command again.", Cause: err}
	}
	if text == "" {
		return "", clitext.UsageFailure("no text was entered", "Run the command again and hand over the text.")
	}
	return text, nil
}

func proposeDevice(c *cobra.Command, program *cobracli.Program, env Env, yes clitext.Consent, stdin bool, a control.DeviceProposeArgs) error {
	b, err := env.openDevice(c, program, "propose")
	if err != nil {
		return err
	}
	defer b.Close()
	if _, ok := control.StationAccountOf(a.Role); !ok {
		return clitext.UsageFailure("--role is required: read or propose", "Give --role read for a device that only looks, --role propose for one that may also send proposals.")
	}
	if a.Text, err = env.readDeviceText(c, stdin, "the text of the new device"); err != nil {
		return err
	}
	req, err := devicetext.DecodeRequest(a.Text)
	if err != nil {
		return deviceFailure(b, control.NewError(control.CodeDeviceText, err.Error()))
	}
	w := c.ErrOrStderr()
	_, _ = fmt.Fprintf(w, "The new device is %s with the key %s. Compare both with what it shows itself.\n", req.Name, req.Fingerprint())
	if err := b.Open(c, false); err != nil {
		return err
	}
	p := &deviceProposal{c: c, program: program, b: b, args: a}
	if !yes.Given() && !yes.Asks() {
		if err := p.run(false); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(w, "With --confirm the hosts in the state %s without a next step get a proposal to admit it with the role %s.\n", control.DeviceNotProposed, a.Role)
		if err := writeDeviceHosts(c, program, p.fields(), deviceHosts(b, program.Format(), p.res.Hosts)); err != nil {
			return err
		}
		return yes.Ask("")
	}
	return yes.ChangeText(w, p.question, p.look, func() error {
		if err := p.run(true); err != nil {
			return err
		}
		return p.write()
	})
}

// deviceProposal is one run of 'control device propose' with the last answer about the hosts.
type deviceProposal struct {
	c       *cobra.Command
	program *cobracli.Program
	b       Backend
	args    control.DeviceProposeArgs
	res     control.DeviceProposeResult
}

func (p *deviceProposal) run(confirm bool) error {
	p.args.Confirm, p.res = confirm, control.DeviceProposeResult{}
	if err := p.b.Run(p.c.Context(), control.ControlDeviceTimeout, control.ControlDeviceProposeCommand, p.args, &p.res); err != nil {
		return deviceFailure(p.b, err)
	}
	return nil
}

func (p *deviceProposal) look() (string, error) {
	if err := p.run(false); err != nil {
		return "", err
	}
	text, err := tableText(deviceHosts(p.b, output.FormatTable, p.res.Hosts))
	return text + fmt.Sprintf("The hosts in the state %s without a next step get a proposal to admit it with the role %s. Then the list for the device is printed.\n",
		control.DeviceNotProposed, p.args.Role), err
}

func (p *deviceProposal) question() string {
	n := 0
	for _, h := range p.res.Hosts {
		if h.State == control.DeviceNotProposed && deviceHostStep(p.b, h) == "" {
			n++
		}
	}
	return fmt.Sprintf("Propose the device %s with the role %s to %d hosts and print the list for it?", clitext.Plain(p.res.Name), p.args.Role, n)
}

func (p *deviceProposal) fields() []output.Field {
	return []output.Field{{Name: "name", Value: p.res.Name}, {Name: "fingerprint", Value: p.res.Fingerprint},
		{Name: "hosts", Value: nestedRows(deviceHosts(p.b, p.program.Format(), p.res.Hosts))}}
}

// write prints the list for the device after the proposals were sent.
func (p *deviceProposal) write() error {
	w := p.c.ErrOrStderr()
	if !clitext.Structured(p.program.Format()) {
		if err := output.Encode(w, p.program.Format(), deviceHosts(p.b, p.program.Format(), p.res.Hosts)); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(w, "Take the text to %s and run 'qhost control device import' there. It lets the device in nowhere: an administrator of each host does.\n", p.res.Name)
	return writeDeviceText(p.c, p.program, p.res.Text, p.fields())
}

func importDevice(c *cobra.Command, program *cobracli.Program, env Env, yes clitext.Consent, stdin bool) error {
	b, err := env.openDevice(c, program, "import")
	if err != nil {
		return err
	}
	defer b.Close()
	var a control.DeviceImportArgs
	if a.Text, err = env.readDeviceText(c, stdin, "the list of the hosts"); err != nil {
		return err
	}
	if _, err := devicetext.DecodeList(a.Text); err != nil {
		return deviceFailure(b, control.NewError(control.CodeDeviceText, err.Error()))
	}
	if err := b.Open(c, false); err != nil {
		return err
	}
	var res control.DeviceImportResult
	run := func(confirm bool) error {
		a.Confirm, res = confirm, control.DeviceImportResult{}
		if err := b.Run(c.Context(), control.ControlDeviceTimeout, control.ControlDeviceImportCommand, a, &res); err != nil {
			return deviceFailure(b, err)
		}
		return nil
	}
	w := c.ErrOrStderr()
	write := func() error {
		hosts := importedHosts(b, program.Format(), res.Hosts)
		return writeDeviceHosts(c, program, []output.Field{{Name: "fingerprint", Value: res.Fingerprint}, {Name: "area_on", Value: res.AreaOn}, {Name: "hosts", Value: nestedRows(hosts)}}, hosts)
	}
	if !yes.Given() && !yes.Asks() {
		if err := run(false); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(w, "With --confirm the new hosts are added and the waiting ones updated. The others stay as they are.")
		if err := write(); err != nil {
			return err
		}
		return yes.Ask("")
	}
	look := func() (string, error) {
		if err := run(false); err != nil {
			return "", err
		}
		text, err := tableText(importedHosts(b, output.FormatTable, res.Hosts))
		return text + "The new hosts are added and the waiting ones updated. The others stay as they are.\n", err
	}
	question := func() string {
		n := len(slices.DeleteFunc(slices.Clone(res.Hosts), func(h control.DeviceImportHost) bool { return h.Outcome != control.DeviceHostNew }))
		return fmt.Sprintf("Add %d new hosts to this control station and update the waiting ones?", n)
	}
	return yes.ChangeText(w, question, look, func() error {
		if err := run(true); err != nil {
			return err
		}
		if !res.AreaOn {
			_, _ = fmt.Fprintln(w, "The hosts are kept, but none was asked: the purpose area control is off. Run 'sudo qhost area on control'.")
		}
		return write()
	})
}

// writeDeviceText writes text as the whole output in the formats for people, or with fields in the structured ones.
func writeDeviceText(c *cobra.Command, program *cobracli.Program, text string, fields []output.Field) error {
	if clitext.Structured(program.Format()) {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: append(fields, output.Field{Name: "text", Value: text})})
	}
	_, err := fmt.Fprintln(c.OutOrStdout(), devicetext.Wrap(text))
	return err
}

// writeDeviceHosts writes the hosts as a list for people, or as fields in the structured formats.
func writeDeviceHosts(c *cobra.Command, program *cobracli.Program, fields []output.Field, hosts output.Collection) error {
	if clitext.Structured(program.Format()) {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
	}
	return output.Encode(c.OutOrStdout(), program.Format(), hosts)
}

func nestedRows(c output.Collection) []any {
	out := make([]any, len(c.Rows))
	for i, r := range c.Rows {
		out[i] = map[string]any(r)
	}
	return out
}

// deviceFailure names the next step of a refused command about a new device.
func deviceFailure(b Backend, err error) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return b.Failure(err)
	}
	f := &cli.Failure{Code: output.CodeUsage, Usage: true, Message: remote.Message, Cause: err}
	switch remote.Code {
	case control.CodeDeviceText:
		f.NextStep = "Copy the whole text again, from qhost- to the point at its end. 'qhost control device --help' names the steps in their order."
	case control.CodeDeviceOwn:
		f.NextStep = "Run 'qhost control device propose' on the control station that is coupled to the hosts already."
	case control.CodeDeviceOther:
		f.NextStep = onThisHost(b, "Make a new text here with 'sudo qhost control device request', propose it on the coupled control station and import the list from there. Nothing was changed.")
	case control.CodeNoSuchGroup:
		f.NextStep = "'qhost control hosts' shows the groups that exist."
	case control.CodeTooLarge:
		f.NextStep = "Limit the hosts with --group and import each list on the device. Nothing was sent."
	default:
		r, ok := coupledRefusals[remote.Code]
		if !ok {
			return b.Failure(err)
		}
		f.Code, f.Usage, f.NextStep = r.code, r.usage, onThisHost(b, r.next)
	}
	return f
}
