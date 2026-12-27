package controlcli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const profileLong = "profile sends a profile for one layer (base, role or deviation) to one or more coupled hosts. A profile is a file that says\n" +
	"what a host should look like ('qhost help profiles'). It comes from exactly one place: --shipped names one that qhost brings\n" +
	"(%s), --source-file a file of the profile source of this host at its last\n" +
	"state ('qhost profile source status' lists them), and --file a file on this computer or, with -, standard input. Your own\n" +
	"control station has no profile source.\n" +
	"The hosts are named with --host, repeated for more, or with --group.\n\n" +
	"The profile is checked as 'qhost profile check' checks its format, and one that does not fit, holds a password or a control\n" +
	"character is not sent anywhere. Whether a host has a recipe that the profile names is decided by that host. The command\n" +
	"shows the profile, asks each host whether it takes one and which way it goes there, and then asks you; --confirm skips the\n" +
	"question. Where nobody can answer, it sends nothing (exit code 2). After the yes each host that does gets the profile once, the way that was named: as a proposal of its own, or, where the host\n" +
	"permits this station the group profiles ('qhost control allowed'), assigned directly.\n" +
	directMeans + "\n" +
	"A direct run needs root on a shared host (with sudo, except for your own control station) and an agent never runs it.\n" +
	"--as-proposal sends a proposal everywhere. A host that does not permit it any more when the order arrives gets the proposal;\n" +
	"one that permits more by then still gets the proposal that was named. A direct order has no reason and is followed for up to\n" +
	"15 minutes. An order whose answer is lost is never sent again by itself; 'qhost control order' shows how it stands.\n\n" +
	"state says what became of it. For an order it is done, failed, running or unclear, with aligned, waiting and open as the number\n" +
	"of differences that were matched, that wait for an approval and that stay; id is then the proposal of the waiting ones. Else\n" +
	"it is submitted with the id of the proposal, refused with the reason of the host, read-only (this\n" +
	"station has the role read there), too-old (that host needs qhost " + control.StationProfileSince + " or newer), format-too-new (the profile has a\n" +
	"format that host does not read), not-reached, or unclear when the profile was sent and no clear answer came back. A host that\n" +
	"does not get it holds up no other, and the command then ends with exit code 1, as when an order failed. ready is the state before anything was sent.\n" +
	"Nothing is sent again by itself: running the command again sends a new proposal to every host it names, so name only the ones\n" +
	"that are missing. A host learns the layer, the text with its comments and the reason, never where the profile comes from or\n" +
	"which other hosts get it. The comment at the top of a shipped profile, which names it, is left out.\n\n" +
	"'qhost control proposals' shows how the proposal stands. An agent cannot run this command."

// profileFrom names the one place a profile comes from.
type profileFrom struct{ shipped, sourceFile, file string }

func proposeProfileCommand(program *cobracli.Program, env Env) *cobra.Command {
	var gate *cobracli.Gate
	var from profileFrom
	var group string
	var asProposal bool
	var onlyDirect []string
	var a control.ProfileProposeArgs
	c := &cobra.Command{
		Use:   "profile <base|role|deviation> (--shipped <name> | --source-file <path> | --file <path or ->) (--host <name>... | --group <name>)",
		Short: "Send a profile for a layer to coupled hosts, assigned directly where they permit that, else as a proposal",
		Long:  fmt.Sprintf(profileLong, strings.Join(shippedNames(), ", ")) + proposeHelp,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			a.Layer = args[0]
			if c.Flags().Changed("group") {
				a.Group = &group
			}
			var shown []string
			if c.Flags().Changed("direct") {
				shown = append([]string{}, onlyDirect...)
			}
			return proposeProfile(c, program, env, gate, from, a, asProposal, shown)
		},
	}
	f := c.Flags()
	f.StringVar(&from.shipped, "shipped", "", "a profile that qhost brings: "+strings.Join(shippedNames(), ", "))
	f.StringVar(&from.sourceFile, "source-file", "", "a file of the profile source of this host, as 'qhost profile source status' names it")
	f.StringVar(&from.file, "file", "", "a file on this computer, or - for standard input")
	f.StringArrayVar(&a.Hosts, "host", nil, "name of a coupled host as 'qhost control hosts' shows it, repeated for more hosts")
	f.StringVar(&group, "group", "", "the hosts of this group, or with an empty name those without a group")
	f.StringVar(&a.Reason, "reason", "", "why, in at most 500 characters, for the administrator of the host")
	f.BoolVar(&asProposal, "as-proposal", false, "send a proposal even to a host that would assign the profile directly")
	// The interface names the hosts it showed as direct, so that one that permits more by now gets the proposal.
	f.StringArrayVar(&onlyDirect, "direct", nil, "assign directly on these of the named hosts only")
	_ = f.MarkHidden("direct")
	c.MarkFlagsMutuallyExclusive("shipped", "source-file", "file")
	c.MarkFlagsOneRequired("shipped", "source-file", "file")
	c.MarkFlagsMutuallyExclusive("host", "group")
	c.MarkFlagsOneRequired("host", "group")
	gate = program.AddGate(c, cobracli.Gates{Change: true})
	return c
}

func shippedNames() []string {
	var names []string
	for _, s := range profile.ShippedProfiles() {
		names = append(names, s.Name)
	}
	return names
}

func proposeProfile(c *cobra.Command, program *cobracli.Program, env Env, gate *cobracli.Gate, from profileFrom, a control.ProfileProposeArgs, asProposal bool, shown []string) error {
	b, err := env.open(c, "propose", "control propose profile", false)
	if err != nil {
		return err
	}
	defer b.Close()
	if program.Agent() {
		return &cli.Failure{Code: output.CodePermission, Message: "sending a profile to other hosts is for a person, not for an agent",
			NextStep: "Ask the person who runs this control station to run 'qhost control propose profile'."}
	}
	if a.Profile, err = from.read(c, env, b); err != nil {
		return err
	}
	if err := checkProfile(a); err != nil {
		return err
	}
	w := c.ErrOrStderr()
	_, _ = fmt.Fprintf(w, "The profile for the layer %s, word for word:\n", a.Layer)
	clitext.QuoteLines(w, strings.Split(strings.TrimSuffix(a.Profile, "\n"), "\n"))
	if err := b.Open(c, false); err != nil {
		return err
	}
	p := &profileProposal{c: c, program: program, b: b, args: a, asProposal: asProposal, shown: shown}
	yes := clitext.ConsentOf(program, gate)
	if yes.Asks() {
		return yes.ChangeText(w, p.question, p.look, p.send)
	}
	// The look comes first also with --confirm: it says which way each host goes before anything is sent.
	if err := p.ask(w); err != nil {
		return err
	}
	if yes.Given() {
		return p.send()
	}
	_, _ = fmt.Fprintf(w, "The profile was not sent. With --confirm it goes to the hosts in the state %s, each the way named above.\n", control.ProfileHostReady)
	if err := p.write(); err != nil {
		return err
	}
	return yes.Ask("")
}

// profileProposal is one run of 'control propose profile' with the last answer about the hosts.
type profileProposal struct {
	c          *cobra.Command
	program    *cobracli.Program
	b          Backend
	args       control.ProfileProposeArgs
	asProposal bool
	// shown, where not nil, are the only hosts that may run it directly.
	shown []string
	res   control.ProfileProposeResult
	// direct are the hosts that assign the profile directly.
	direct []string
}

// ask asks each host whether it takes the profile and says on w which way it goes there.
func (p *profileProposal) ask(w io.Writer) error {
	p.res = control.ProfileProposeResult{}
	if err := p.b.Run(p.c.Context(), control.ControlProfileTimeout, control.ControlProfileProposeCommand, p.args, &p.res); err != nil {
		return profileFailure(p.b, err, false)
	}
	p.direct = announceProfile(w, p.res.Hosts, p.asProposal, p.shown)
	return nil
}

// look is ask for the person who answers right below.
func (p *profileProposal) look() (string, error) {
	var b strings.Builder
	if err := p.ask(&b); err != nil {
		return "", err
	}
	hosts, err := tableText(profileHosts(p.b, output.FormatTable, p.res.Hosts))
	switch {
	case err != nil:
	case p.ready() == 0:
		err = &cli.Failure{Code: output.CodeRuntime, Message: "none of the hosts takes the profile; nothing was sent", NextStep: "Follow next_step of each of them."}
	case len(p.direct) > 0:
		err = p.b.Allow("control propose profile", true)
	}
	return b.String() + hosts, err
}

func (p *profileProposal) ready() (n int) {
	for _, h := range p.res.Hosts {
		if h.State == control.ProfileHostReady {
			n++
		}
	}
	return n
}

func (p *profileProposal) question() string {
	return fmt.Sprintf("Send this profile for the layer %s: %d hosts assign it directly, and %d get a proposal?", p.args.Layer, len(p.direct), p.ready()-len(p.direct))
}

func (p *profileProposal) send() (err error) {
	if p.res, err = sendProfile(p.c, p.b, p.args, p.direct); err != nil {
		return err
	}
	if err := p.write(); err != nil {
		return err
	}
	return profileSent(p.c.ErrOrStderr(), p.res.Hosts)
}

func (p *profileProposal) write() error {
	hosts := profileHosts(p.b, p.program.Format(), p.res.Hosts)
	return writeDeviceHosts(p.c, p.program, []output.Field{{Name: "layer", Value: p.args.Layer}, {Name: "profile", Value: p.args.Profile}, {Name: "hosts", Value: nestedRows(hosts)}}, hosts)
}

// sendProfile sends the profile once, as an order to the hosts in direct, and follows those orders.
func sendProfile(c *cobra.Command, b Backend, a control.ProfileProposeArgs, direct []string) (res control.ProfileProposeResult, err error) {
	command := control.ControlProfileProposeCommand
	if len(direct) > 0 {
		command = control.ControlProfileAssignCommand
		if err := b.Allow("control propose profile", true); err != nil {
			return res, err
		}
	}
	a.Confirm, a.Direct = true, direct
	if err := b.Run(c.Context(), control.ControlProfileTimeout, command, a, &res); err != nil {
		return res, profileFailure(b, err, true)
	}
	for i, h := range res.Hosts {
		if h.State != control.ProfileHostRunning {
			continue
		}
		last := followOrder(c.Context(), b, control.ControlOrderStatusCommand, control.ControlOrderStatusArgs{Host: h.Name, Number: h.Number},
			control.StationOrderResult{State: h.State, Reason: h.Reason, Profile: h.Run}, longOrderWait)
		res.Hosts[i] = h.Ordered(last)
	}
	return res, nil
}

// read returns the profile from the one place that is named. It runs before a passphrase is asked.
func (from profileFrom) read(c *cobra.Command, env Env, b Backend) (string, error) {
	var data []byte
	var err error
	switch {
	case from.sourceFile != "":
		return readSourceProfile(c, b, from.sourceFile)
	case from.shipped != "":
		if data, err = profile.ShippedOffer(from.shipped, "en"); err != nil {
			return "", clitext.UsageFailure("--shipped names no profile that qhost brings", "Use one of "+strings.Join(shippedNames(), ", ")+".")
		}
	case from.file == "-":
		if data, err = profile.ReadText(env.Terminal.Stdin()); err != nil {
			return "", &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the profile from standard input", NextStep: "Run the command again, or give a file with --file.", Cause: err}
		}
	case from.file != "":
		if data, err = profile.ReadTextFile(from.file); err != nil {
			return "", clitext.UsageFailure("cannot read the profile file: "+clitext.Plain(err.Error()), "Check the path and run the command again.")
		}
	default:
		return "", clitext.UsageFailure("the name of the profile is empty", "Name it with --shipped, --source-file or --file.")
	}
	return string(data), nil
}

// readSourceProfile reads a file of the profile source of this host at its last state.
func readSourceProfile(c *cobra.Command, b Backend, path string) (string, error) {
	if b.Own() {
		return "", clitext.UsageFailure("your own control station has no profile source", "Give the profile as a file with --file, or one that qhost brings with --shipped.")
	}
	var res control.ProfileSourceFileResult
	err := b.Run(c.Context(), control.CoupledTimeout, control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: path}, &res)
	var remote *control.Error
	switch {
	case errors.As(err, &remote) && remote.Code == control.CodeNoProfileSource:
		return "", &cli.Failure{Code: output.CodeNotFound, Message: clitext.Plain(remote.Message), Cause: err,
			NextStep: "Set one with 'sudo qhost profile source set <ssh-url or folder>', or give a file with --file."}
	case errors.As(err, &remote) && remote.Code == control.CodeNotFound:
		return "", &cli.Failure{Code: output.CodeNotFound, Message: clitext.Plain(remote.Message), Cause: err,
			NextStep: "Run 'qhost profile source status' for the files of the last state."}
	case err != nil:
		return "", b.Failure(err)
	case !res.Fits:
		return "", &cli.Failure{Code: output.CodeInvalidRequest, Message: clitext.Plain(res.Path + " does not fit as a stored profile: " + res.Problem),
			NextStep: "Nothing was sent. Fix the file in the repository, commit it, and fetch again with 'sudo qhost profile source fetch'."}
	}
	return res.Content, nil
}

// checkProfile keeps a profile that does not fit on this computer.
func checkProfile(a control.ProfileProposeArgs) error {
	if _, err := profile.ParseLayer(a.Layer); err != nil {
		return clitext.UsageFailure(err.Error(), "Name the layer first, such as 'qhost control propose profile role'.")
	}
	if _, err := profile.CheckOutgoing(a.Layer, a.Profile); err != nil {
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: clitext.Plain(err.Error()), Cause: err,
			NextStep: "Nothing was sent. Fix the profile as the message says and run the command again. A profile with a password is never sent."}
	}
	if err := a.Check(); err != nil {
		return clitext.UsageFailure(err.Error(), "Nothing was sent. Shorten what the message names and run the command again.")
	}
	return nil
}

// profileFailure is the diagnostic of a command that has no answer for each host. A refusal came before a host was asked;
// with sent, a lost answer of the host service leaves open which hosts got the profile.
func profileFailure(b Backend, err error, sent bool) error {
	var remote *control.Error
	refused := errors.As(err, &remote)
	switch {
	case refused && remote.Code == control.CodeNoSuchGroup:
		return clitext.UsageFailure(remote.Message, "'qhost control hosts' shows the groups that exist.")
	case !refused && sent && !b.Own() && !errors.Is(err, client.ErrNotRunning):
		return &cli.Failure{Code: output.CodeRuntime, Message: "the host service gave no answer, so the hosts may have got the profile", Cause: err,
			NextStep: "Look with 'qhost control proposals --host <name>' and 'qhost control order --host <name>' whether it arrived before you send it again."}
	}
	return coupledFailure(b, err, "")
}
