package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newProposalCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "proposal",
		Short: "Submit, list, show, withdraw, approve and reject proposals of changes to the setup and the host",
		Long: "A proposal asks for a change of the setup, for example a stack folder, or of the host, for example a user.\n" +
			"The service that owns its kind checks and stores it and changes nothing: the host service keeps the kinds\n" +
			"host-change, station-device, station-profile, command and host-notify-channel, a deploy service every other kind. A host has one deploy service for the system engine and\n" +
			"one for each rootless engine, and a proposal belongs to the one it was submitted to; list shows the\n" +
			"proposals of all services with their engine. Every command runs\n" +
			"without sudo for an administrator in the group qhost; a proposal can be withdrawn by its submitter or by\n" +
			"root. approve and reject are for root at a terminal; a proposal of the host is approved with\n" +
			"'sudo qhost host apply --proposal <id>', or for the kind host-notify-channel with 'sudo qhost proposal approve <id>'. See 'qhost help proposals'.",
	}
	group.AddCommand(newProposalSubmit(program, state), newProposalList(program, state),
		newProposalShow(program, state), newProposalWithdraw(program, state),
		newProposalApprove(program, state, secrets), newProposalReject(program, state),
		newProposalCommandsCommand(program, state), newProposalRunCommand(program, state, secrets))
	return group
}

func newProposalSubmit(program *cobracli.Program, state *notRunning) *cobra.Command {
	var kind, file, engine, reason string
	c := &cobra.Command{
		Use:   "submit --kind source-add|source-move|stack-settings|window|notify-channel|host-notify-channel|grant|stack-hold|stack-action|stack-promote|stack-datadir|update-version|rollback|source-changes|stack-backup|notify-test|host-notify-test|window-reset|storage-clean|host-storage-clean|hook-service-refresh|notify-remove|host-notify-remove|grant-remove|credential-delete|hook-remove|host-change|command [--reason <text>] [--engine <id>] [--file <path>|-]",
		Short: "Submit a proposal read as JSON from a file or standard input",
		Long: "submit sends the content of a proposal to the service of its kind, which checks and stores it, and prints its id. The\n" +
			"content is a JSON object in the schema of the kind, read from --file or, without it or with '-', from\n" +
			"standard input; the file is read as the calling user, at most a little over 64 KiB. The kind source-add\n" +
			"takes {\"path\": \"/absolute/folder\", \"url\": \"ssh://...\"}, url optional. The kind stack-settings takes\n" +
			"{\"stack\": \"name\", \"settings\": {\"version\": 1, ...}}, with only the sections to change from 'qhost stack settings'. The kind window takes\n" +
			"{\"days\": [\"mon\"], \"start\": \"03:00\", \"duration\": \"2h\", \"zone\": \"UTC\"}, at least one part. Nothing\n" +
			"on the host changes. The kind source-move takes {\"path\": \"/absolute/folder\", \"into\": \"/absolute/source\"} and is checked with the preview of 'qhost source move': a block refuses it. The kind notify-channel takes the fields of 'qhost notify add' except its secret parts, which a\n" +
			"proposal may not name: {\"name\": \"ops\", \"type\": \"webhook\", \"events\": [\"failed\"]}. The kind host-notify-channel takes the same fields for a channel of the host and goes to the host service. The kind grant asks for a\n" +
			"standing grant for yourself, never for another user: {\"action\": \"stack.restart\", \"stack\": \"name\",\n" +
			"\"expires\": \"2030-01-31\", \"reason\": \"why\"}, expires optional, reason required, at most 500 characters;\n" +
			"the action is one 'qhost grant' lists, and a valid equal grant refuses the proposal. " + updateVersionSubmitHelp + " " + rollbackSubmitHelp + " " + actionSubmitHelp + "The kind stack-hold takes {\"stack\": \"name\", \"action\": \"pause\", \"reason\": \"why\"}, the action pause, unpause, pin, unpin or resume, and is refused when the action would change nothing. The kind stack-action takes {\"stack\": \"name\", \"action\": \"restart\", \"reason\": \"why\"}, the action start, stop, restart, deploy or cancel; cancel can roll a run back. The kind stack-promote takes {\"stack\": \"target\", \"source\": \"name\", \"reason\": \"why\"}, two stacks of the same service and no version: the approval reads the versions and the commit of the source and runs bound to the commit it showed. The kind stack-datadir takes {\"stack\": \"name\", \"owner\": \"1000:1000\", \"mode\": \"0750\", \"reason\": \"why\"}, owner and mode optional, and is refused unless the stack has missing data directories now. The kind host-change goes to the\n" +
			"host service and takes one action of 'qhost help host-admin' with its arguments and, for user.create and\n" +
			"user.add-key, public SSH keys: {\"action\": \"user.create\", \"args\": [\"anna\", \"group=dev\"], \"keys\": [\"ssh-ed25519 ...\"]}.\n" +
			"It never holds a password; user.set-password, user.set-admin, user.end-processes, user.create with admin and\n" +
			"member changes of the admin group (sudo, on RHEL wheel) and qhost are refused. The kind command goes to the host service as well and takes\n" +
			"{\"commands\": [\"touch /srv/example/ready\"], \"reason\": \"why\"}: one to 10 commands, each one printable line of at\n" +
			"most 1000 characters, and a reason of at most 1000 characters. It is accepted only while an administrator has\n" +
			"turned it on with 'sudo qhost proposal commands enable'. --reason says in one to three sentences, at most 500\n" +
			"characters, why the change is proposed; the person who decides reads it first, as text of the submitter. It is\n" +
			"part of what the approval covers. " + sourceChangesSubmitHelp + "See 'qhost help proposals'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if kind == "" {
				return usageFailure("--kind is required", "Run 'qhost proposal submit --kind source-add --file <path>'.")
			}
			content, err := readProposalContent(file)
			if err != nil {
				return err
			}
			host := hostKind(kind)
			if host && engine != "" {
				return usageFailure("--engine does not apply to the kind "+kind+", which the host service keeps",
					"Run the command without --engine.")
			}
			if !host {
				if err := routeInstance(c, engine); err != nil {
					return err
				}
			}
			var res control.ProposalInfo
			if err := proposalCallTo(c, state, host, control.ProposalSubmitCommand,
				control.ProposalSubmitArgs{Kind: kind, Content: content, Reason: reason}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: withProposalEngine(c, res.ID, proposalFields(program.Format(), res))})
		},
	}
	c.Flags().StringVar(&kind, "kind", "", "kind of the proposal: source-add, source-move, stack-settings, window, notify-channel, host-notify-channel, grant, stack-hold, stack-action, stack-promote, stack-datadir, update-version, rollback, source-changes, stack-backup, notify-test, host-notify-test, window-reset, storage-clean, host-storage-clean, hook-service-refresh, notify-remove, host-notify-remove, grant-remove, credential-delete, hook-remove, host-change or command")
	c.Flags().StringVar(&reason, "reason", "", "why the change is proposed, at most 500 characters (optional)")
	c.Flags().StringVar(&file, "file", "", "file with the content as JSON, or - for standard input (default)")
	addEngineFlag(c, &engine, "Docker engine whose deploy service stores the proposal: "+engineIDs+" "+instanceDefault,
		"The proposal goes to "+instanceRule+" The proposal itself carries no engine: the deploy service that stored it is "+
			"the one that applies it. The kinds host-change, command, host-notify-channel, host-notify-test, host-notify-remove, host-storage-clean, hook-service-refresh and hook-remove go to the host service and take no --engine.")
	return c
}

func newProposalList(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the proposals of all services, newest first",
		Long: "list shows every proposal of the host service and of every deploy service with its id, kind, service, engine,\n" +
			"state, submitter and times. A proposal of a control station names it as the submitter, such as 'control station\n" +
			"office', and one that Qatlas Host made by itself for a suspicion of a break-in names 'qhost itself'. The engine is that of the deploy service that stores the proposal; a proposal of\n" +
			"the host has none. An open proposal past its time shows as expired. A service that is not running or not\n" +
			"set up is named on standard error and the proposals of the others are listed; it fails only when none answers.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			listed, err := listProposals(c, state)
			if err != nil {
				return err
			}
			format := program.Format()
			rows := make([]output.Row, 0, len(listed))
			for _, p := range listed {
				rows = append(rows, output.Row{"id": text(format, p.ID), "kind": text(format, p.Kind), "service": p.service,
					"engine": p.engine, "state": text(format, p.State), "submitter": text(format, submitterOf(p.ProposalInfo)), "reason": reasonCell(format, p.Reason),
					"submitted": proposalTime(p.Submitted), "expires": proposalTime(p.Expires)})
			}
			return output.Encode(c.OutOrStdout(), format, output.Collection{
				Columns: []string{"id", "kind", "service", "engine", "state", "submitter", "reason", "submitted", "expires"}, Rows: rows})
		},
	}
}

// The names of the services as list shows them.
const (
	serviceHost   = "host"
	serviceDeploy = "deploy"
)

// listedProposal is one proposal of list with the service that keeps it and, for a deploy service, its engine.
type listedProposal struct {
	control.ProposalInfo
	service string
	engine  string
}

// listProposals asks the host service and every deploy service for their proposals and merges them, the newest
// first. A service that is not running or not set up is named on standard error; only when none answers is it
// an error.
func listProposals(c *cobra.Command, state *notRunning) ([]listedProposal, error) {
	targets, err := folders.engineTargets()
	if err != nil {
		return nil, err
	}
	type source struct {
		svc    string
		target engineTarget
		unset  bool
	}
	var sources []source
	for _, t := range targets {
		sources = append(sources, source{svc: serviceDeploy, target: t})
	}
	if len(targets) == 0 {
		sources = append(sources, source{svc: serviceDeploy, unset: true})
	}
	sources = append(sources, source{svc: serviceHost})
	var all []listedProposal
	var missing []error
	for _, src := range sources {
		var res control.ProposalListResult
		var err error
		engine := ""
		switch {
		case src.svc == serviceHost:
			if err = call(c.Context(), hostEndpoint(), control.ProposalListCommand, nil, &res); err != nil {
				err = hostFailure(err)
			}
		case src.unset:
			err = notSetUp(client.ErrNotRunning)
		default:
			engine = src.target.id()
			if err = call(c.Context(), src.target.endpoint(), control.ProposalListCommand, nil, &res); err != nil {
				err = targetFailure(withEngine(c.Context(), src.target), err)
			}
		}
		if err != nil {
			if !errors.Is(err, client.ErrNotRunning) {
				return nil, proposalFailure(err)
			}
			missing = append(missing, err)
			continue
		}
		for _, p := range res.Proposals {
			all = append(all, listedProposal{ProposalInfo: p, service: src.svc, engine: engine})
		}
		who := "the " + src.svc + " service"
		if engine != "" {
			who = "the deploy service of the " + engine + " engine"
		}
		for _, u := range res.Unreadable {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %s has a proposal that cannot be read: %s\n", who, u.Error)
		}
	}
	if len(missing) == len(sources) {
		state.seen = true
		who := "the deploy service"
		if len(targets) > 1 {
			who = "any deploy service"
		}
		return nil, &cli.Failure{Code: output.CodeUnreachable, Message: "neither the host service nor " + who + " answers",
			NextStep: "Run 'qhost doctor' to find the cause, or start the host service with 'sudo systemctl start qhost', then run the command again.", Cause: missing[0]}
	}
	for _, err := range missing {
		var f *cli.Failure
		if errors.As(err, &f) {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %s; its proposals are not listed\n", f.Message)
		}
	}
	// Each service answers newest first; the stable merge keeps its order among proposals of the same time.
	sort.SliceStable(all, func(i, j int) bool { return all[i].Submitted.After(all[j].Submitted) })
	return all, nil
}

// withProposalEngine adds the engine the proposal belongs to, which is that of the deploy service the command
// reached; a proposal of the host has none.
func withProposalEngine(c *cobra.Command, id string, fields []output.Field) []output.Field {
	if hostProposalID(id) {
		return fields
	}
	return append(fields, output.Field{Name: "engine", Value: targetOf(c.Context()).id()})
}

// locateProposal finds the deploy service that stores the proposal. A named engine is taken as it is. On a host
// with one deploy service nothing is asked. Otherwise every service is asked for the proposal: one that holds it
// is the target, two stop the command, and a service that could not be asked is a warning, or an error when the
// proposal is in none of the others, so that a proposal is never applied by another service than its own.
func (h folderHost) locateProposal(ctx context.Context, warn io.Writer, engine, id string) (engineTarget, error) {
	if engine != "" {
		return h.namedEngine(engine)
	}
	targets, err := h.engineTargets()
	if err != nil {
		return engineTarget{}, err
	}
	if len(targets) <= 1 {
		return firstTarget(targets), nil
	}
	errs := make([]error, len(targets))
	held := make([]bool, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			var res control.ProposalShowResult
			err := callFor(ctx, peerLimit, t.endpoint(), control.ProposalShowCommand, control.ProposalIDArgs{ID: id}, &res)
			var remote *control.Error
			switch {
			case err == nil:
				held[i] = true
			case errors.As(err, &remote) && remote.Code == control.CodeNotFound:
			default:
				errs[i] = err
			}
		})
	}
	wg.Wait()
	var found []engineTarget
	var unchecked, answers []engineAnswer
	for i, t := range targets {
		answers = append(answers, engineAnswer{target: t, err: errs[i]})
		switch {
		case errs[i] != nil:
			unchecked = append(unchecked, engineAnswer{target: t, err: errs[i]})
		case held[i]:
			found = append(found, t)
		}
	}
	name := shortText(id)
	switch {
	case len(found) > 1:
		return engineTarget{}, usageFailure(fmt.Sprintf("the proposal %s exists in the engines %s", name, targetIDs(found)),
			"Choose one with --engine, for example --engine "+found[0].id()+".")
	case len(found) == 0 && len(unchecked) == len(answers):
		return engineTarget{}, targetFailure(withEngine(ctx, unchecked[0].target), unchecked[0].err)
	case len(found) == 0 && len(unchecked) > 0:
		return engineTarget{}, &cli.Failure{Code: output.CodeUnreachable,
			Message: fmt.Sprintf("the proposal %s is in none of the engines that answered; %s", name, uncheckedList(unchecked)),
			NextStep: "Run 'qhost doctor' to find the cause. Start that deploy service and run the command again, or name its engine with --engine " +
				unchecked[0].engine() + ".", Cause: unchecked[0].err}
	case len(found) == 0:
		return engineTarget{}, &cli.Failure{Code: output.CodeNotFound,
			Message:  fmt.Sprintf("no such proposal: %s is in none of the engines %s", name, answerIDs(answers)),
			NextStep: "List the proposals with 'qhost proposal list'."}
	}
	for _, u := range unchecked {
		_, _ = fmt.Fprintln(warn, "warning: "+uncheckedText(u))
	}
	return found[0], nil
}

// routeProposal makes the deploy service that stores the proposal the target of every later call of the
// command. A proposal of the host needs no routing.
func routeProposal(c *cobra.Command, state *notRunning, engine, id string) error {
	if hostProposalID(id) {
		if engine != "" {
			return usageFailure("--engine does not apply to a proposal of the host", "Run the command without --engine.")
		}
		return nil
	}
	t, err := folders.locateProposal(c.Context(), c.ErrOrStderr(), engine, id)
	if err != nil {
		if errors.Is(err, client.ErrNotRunning) {
			state.seen = true
		}
		return err
	}
	c.SetContext(withEngine(c.Context(), t))
	return nil
}

// hostProposalID reports whether id names a proposal of the host service.
func hostProposalID(id string) bool { return strings.HasPrefix(id, control.HostProposalIDPrefix) }

// hostKind reports whether the host service keeps proposals of kind.
func hostKind(kind string) bool {
	return hostChangeKind(kind) || kind == control.ProposalKindStationProfile || kind == control.ProposalKindCommand || kind == control.ProposalKindHostNotifyChannel ||
		kind == control.ProposalKindHostNotifyTest || kind == control.ProposalKindHostNotifyRemove || hostServiceCmdKind(kind)
}

// hostServiceCmdKind reports whether kind proposes one command of the host service that takes sudo.
func hostServiceCmdKind(kind string) bool {
	return kind == control.ProposalKindHostStorageClean || kind == control.ProposalKindHookRefresh || kind == control.ProposalKindHookRemove
}

func newProposalShow(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	c := &cobra.Command{
		Use:   "show <id>",
		Short: "Show one proposal with its content",
		Long: "show prints a proposal with its fingerprint, the submitter, the reason as text of the submitter and the content as it was submitted. For a proposal\n" +
			"of the host it also prints the sentence and the commands of the change, as 'sudo qhost host apply --proposal'\n" +
			"would run them, and the type, fingerprint and comment of each proposed SSH key. For a proposal of the kind\n" +
			"command it prints the commands and the reason word for word as text of the submitter, with control\n" +
			"characters replaced, and the notice: unchecked, no computed effect, no undo. For a proposal of the kind grant it\n" +
			"prints the user, action, stack and expiry, whether the stack has a backup and a check set up, and the reason in\n" +
			"quotes as text of the submitter, with control characters replaced. For a handover of a stack it prints the fingerprint\n" +
			"of the key to compare with the other host; 'sudo qhost proposal approve' shows the whole effect before it asks. A proposal of the kind\n" +
			"station-profile prints the profile line by line; 'sudo qhost host apply --proposal' shows what it changes.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeProposal(c, state, engine, args[0]); err != nil {
				return err
			}
			var res control.ProposalShowResult
			if err := proposalCallTo(c, state, hostProposalID(args[0]), control.ProposalShowCommand, control.ProposalIDArgs{ID: args[0]}, &res); err != nil {
				return err
			}
			format := program.Format()
			fields := append(withProposalEngine(c, res.ID, proposalFields(format, res.ProposalInfo)), handoverProposalFields(res)...)
			if hostChangeKind(res.Kind) {
				fields = append(fields, hostChangeFields(program, res)...)
			}
			if res.Kind == control.ProposalKindCommand {
				fields = append(fields, commandProposalFields(format, res)...)
			}
			if res.Kind == control.ProposalKindGrant {
				fields = append(fields, grantProposalFields(c, state, format, res)...)
			}
			fields = append(append(fields, stationProfileFields(res)...), contentFields(format, res)...)
			if err := output.Encode(c.OutOrStdout(), format, output.Object{Fields: fields}); err != nil {
				return err
			}
			showProposedProfile(c.OutOrStdout(), format, res)
			return nil
		},
	}
	addEngineFlag(c, &engine, proposalEngineUsage, proposalEngineNote)
	return c
}

// contentFields are the content of the proposal as it was submitted: as a structure, else a field for each member. A kind
// that shows its content in fields of its own has none.
func contentFields(format output.Format, res control.ProposalShowResult) []output.Field {
	var content map[string]any
	if err := json.Unmarshal(res.Content, &content); err != nil {
		content = map[string]any{}
	}
	if structuredFormat(format) {
		return []output.Field{{Name: "content", Value: content}}
	}
	if res.Kind == control.ProposalKindCommand || res.Kind == control.ProposalKindGrant {
		return nil
	}
	if res.Kind == control.ProposalKindStationProfile {
		// showProposedProfile prints it line by line.
		delete(content, "profile")
	}
	var fields []output.Field
	for _, k := range slices.Sorted(maps.Keys(content)) {
		v, ok := content[k].(string)
		if !ok {
			raw, _ := json.Marshal(content[k])
			v = string(raw)
		}
		fields = append(fields, output.Field{Name: "content." + plainText(k), Value: plainText(v)})
	}
	return fields
}

// The usage of --engine of the commands that name a proposal, and the note in their help.
const (
	proposalEngineUsage = "Docker engine whose deploy service stores the proposal: " + engineIDs + "; needed only when several engines have a proposal of that id"
	proposalEngineNote  = "The command looks for the proposal in the deploy services of all engines and reaches the one that stores it. " +
		"When several do, it stops and names them; " + engineChoice + " chooses one. A deploy service that cannot be " +
		"asked is named in a warning, or in the error when none holds the proposal. A proposal of the host needs no --engine."
)

func newProposalWithdraw(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	c := &cobra.Command{
		Use:   "withdraw <id>",
		Short: "Withdraw an open proposal",
		Long:  "withdraw closes an open proposal of your own as withdrawn; root may withdraw any. It changes nothing else.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeProposal(c, state, engine, args[0]); err != nil {
				return err
			}
			var res control.ProposalInfo
			if err := proposalCallTo(c, state, hostProposalID(args[0]), control.ProposalWithdrawCommand, control.ProposalIDArgs{ID: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: withProposalEngine(c, res.ID, proposalFields(program.Format(), res))})
		},
	}
	addEngineFlag(c, &engine, proposalEngineUsage, proposalEngineNote)
	return c
}
