package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const stackRemoveLong = "remove deletes a stack and everything that belongs to it. This cannot be undone: no command brings the data back, and\n" +
	"the backups qhost made before updates are deleted too.\n\n" +
	"It stops and removes the containers with the volumes and networks Compose made for the stack, deletes the folder of the\n" +
	"stack with its data and secrets.env, and commits and pushes the deletion of the folder and of the settings file in one\n" +
	"commit. It removes the routes to the stack, its network with the reverse proxy, its webhooks, its grants, its dumps and\n" +
	"the entry update.promote_source of other stacks that names it. It works on one stack of the system engine; a stack of a\n" +
	"rootless engine is refused.\n\n" +
	"What stays: the runs with their logs, the action log, the Git history with its tags, the states on backup targets, the\n" +
	"images, external volumes and networks, volumes that containers of others use, and host paths outside of the folder that\n" +
	"the stack mounts. When the stack is the root of its source, the source stays bound and empty.\n\n" +
	"The command first shows the plan: all that goes, uncommitted changes that are lost, and all that stays. At a terminal you\n" +
	"confirm by typing the name of the stack. Without a terminal --confirm-stack repeats the name; --yes is not enough. --plan\n" +
	"shows the plan and changes nothing; it needs no sudo for an administrator of the group qhost. --fingerprint binds the\n" +
	"removal to the plan as you reviewed it.\n\n" +
	"A port the stack published stays open in the firewall unless you say otherwise: the command asks for each one that is\n" +
	"open and that no other stack publishes, and without a terminal --close-port names each port to close.\n\n" +
	"It refuses before anything is removed when a run or a backup of the stack is under way, when something is mounted in its\n" +
	"folder, when the folder holds another project or a Git repository, or when the commit cannot be pushed. If it stops half\n" +
	"way, it names every part that is not done, and the same command continues, also when the folder or the containers are\n" +
	"gone already. A stack whose folder left the repository before can be removed the same way."

// stackRemoveFlags are the flags of stack remove.
type stackRemoveFlags struct {
	engine, confirm, fingerprint string
	planOnly                     bool
	closePorts                   []string
}

func newStackRemoveCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var f stackRemoveFlags
	cmd := &cobra.Command{
		Use:   "remove <stack>",
		Short: "Remove a stack for good with its data; its runs and the Git history stay (needs root)",
		Long:  stackRemoveLong,
		Args:  exactlyOne("stack"),
		Example: "  qhost stack remove shop --plan\n  sudo qhost stack remove shop\n" +
			"  sudo qhost stack remove shop --confirm-stack shop --close-port 8080/tcp",
		RunE: func(c *cobra.Command, args []string) error {
			r := &stackRemove{c: c, program: program, state: state, stack: args[0], flags: f}
			return r.run()
		},
	}
	cmd.Flags().BoolVar(&f.planOnly, "plan", false, "show the plan and change nothing")
	cmd.Flags().StringVar(&f.confirm, "confirm-stack", "", "repeat the name of the stack to confirm the removal without a question")
	cmd.Flags().StringVar(&f.fingerprint, "fingerprint", "", "fingerprint of the plan as you reviewed it with --plan; another plan is refused")
	cmd.Flags().StringArrayVar(&f.closePorts, "close-port", nil, "close this port in the firewall, as <port>/<tcp|udp>; repeat it for each port")
	addEngineFlag(cmd, &f.engine, stackEngineUsage, "Only stacks of the system engine can be removed. When a rootless engine has a stack of the same name too, "+
		"--engine system says which one is meant.")
	return cmd
}

// stackRemove is one call of the command.
type stackRemove struct {
	c       *cobra.Command
	program *cobracli.Program
	state   *notRunning
	stack   string
	flags   stackRemoveFlags
}

// stackRemoveView is the plan of the whole command: that of the deploy service with the parts outside of it.
type stackRemoveView struct {
	control.StackRemovePlan
	Routes        []string             `json:"routes"`
	Webhooks      []string             `json:"webhooks"`
	FirewallPorts []stackRemoveOpening `json:"firewall_ports"`
}

// nothing tells that neither the service nor the host has anything left of the stack.
func (v stackRemoveView) nothing() bool {
	return v.Nothing && len(v.Routes)+len(v.Webhooks) == 0
}

func (r *stackRemove) run() error {
	if err := r.route(); err != nil {
		return err
	}
	if !r.flags.planOnly {
		if err := requireRoot("stack remove"); err != nil {
			return err
		}
	}
	view, err := r.plan()
	if err != nil {
		return err
	}
	if r.flags.planOnly {
		return r.showPlan(view)
	}
	if want := r.flags.fingerprint; want != "" && want != view.Fingerprint {
		return failureOf(control.NewError(control.CodePlanChanged, "the plan of the removal is another one than the one you reviewed; nothing was removed"))
	}
	if view.nothing() {
		return r.finish(control.StackRemoveResult{Stack: r.stack, Complete: true, Parts: []control.StackRemovePart{}})
	}
	_, _ = fmt.Fprint(r.c.ErrOrStderr(), stackRemoveText(view))
	if len(view.Blocked) > 0 {
		return &cli.Failure{Code: codeChangeRefused, Message: "stack " + r.stack + " cannot be removed, nothing was changed: " + plainText(strings.Join(view.Blocked, "; ")),
			NextStep: "Resolve what the message names, then run the command again."}
	}
	ports, err := r.confirm(view)
	if err != nil {
		return err
	}
	return r.apply(view, ports)
}

// route makes the deploy service of the system engine the target and refuses a stack of a rootless engine.
func (r *stackRemove) route() error {
	item := stackItem(r.stack)
	// A stack that is gone from every list may still have a removal to finish, which only the service knows.
	item.byDefault = true
	if err := route(r.c, r.state, r.flags.engine, item); err != nil {
		return err
	}
	if t := targetOf(r.c.Context()); t.inst != nil {
		return usageFailure("the stack "+r.stack+" belongs to the engine "+t.id()+"; stack remove removes stacks of the system engine only, nothing was changed",
			"Remove it by hand as the user of that engine, or name --engine system when the system engine has a stack of that name too.")
	}
	return nil
}

func (r *stackRemove) call(limit time.Duration, command string, args, result any) error {
	err := callFor(r.c.Context(), limit, targetOf(r.c.Context()).endpoint(), command, args, result)
	if err != nil {
		return targetFailure(r.c.Context(), err)
	}
	return nil
}

// plan reads the plan of the service and what the host has of the stack besides.
func (r *stackRemove) plan() (stackRemoveView, error) {
	v := stackRemoveView{Routes: []string{}, Webhooks: []string{}, FirewallPorts: []stackRemoveOpening{}}
	if err := r.call(control.StackSettingsTimeout, control.StackRemovePlanCommand, control.StackRemovePlanArgs{Stack: r.stack}, &v.StackRemovePlan); err != nil {
		return v, err
	}
	return v, r.planHost(&v)
}

// showPlan prints the plan on standard output: as one object for a script, as text for a person.
func (r *stackRemove) showPlan(v stackRemoveView) error {
	if !structuredFormat(r.program.Format()) {
		_, err := fmt.Fprint(r.c.OutOrStdout(), stackRemoveText(v))
		return err
	}
	o, err := orderedObject(v)
	if err != nil {
		return err
	}
	return output.Encode(r.c.OutOrStdout(), r.program.Format(), o)
}

// orderedObject is the JSON object of v as a result with its members in the order of v.
func orderedObject(v any) (output.Object, error) {
	var o output.Object
	data, err := json.Marshal(v)
	if err != nil {
		return o, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if _, err := dec.Token(); err != nil {
		return o, err
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return o, err
		}
		var value any
		if err := dec.Decode(&value); err != nil {
			return o, err
		}
		o.Fields = append(o.Fields, output.Field{Name: fmt.Sprint(name), Value: value})
	}
	return o, nil
}

const stackRemoveSentence = "This removes the stack for good. It cannot be undone: its data, its volumes and its backups before updates are deleted."

// confirm has a person type the name of the stack, or takes the flag that repeats it, and returns the ports to
// close. Everything is asked before anything happens.
func (r *stackRemove) confirm(v stackRemoveView) ([]stackRemoveOpening, error) {
	ports, err := v.namedPorts(r.flags.closePorts)
	if err != nil {
		return nil, err
	}
	need := &cli.Failure{Code: output.CodeConfirmationRequired, Usage: true, Message: "removing a stack needs its name repeated; nothing was changed",
		NextStep:      "Read the plan, then run the command again with --confirm-stack " + r.stack + ". --yes is not enough.",
		AgentNextStep: "Do not run this yourself; ask the user to run it with sudo."}
	w := r.c.ErrOrStderr()
	if r.c.Flags().Changed("confirm-stack") {
		if r.flags.confirm != r.stack {
			need.Message = "--confirm-stack does not repeat the name of the stack; nothing was changed"
			return nil, need
		}
		_, _ = fmt.Fprintln(w, stackRemoveSentence)
		return ports, nil
	}
	if r.program.Agent() || !stdinIsTerminal() {
		return nil, need
	}
	in := bufio.NewReader(stdinStream())
	_, _ = fmt.Fprintf(w, "%s\nType the name of the stack (%s) to remove it: ", stackRemoveSentence, r.stack)
	if line, _ := in.ReadString('\n'); strings.TrimSpace(line) != r.stack {
		need.Message, need.NextStep = "the name was not repeated; nothing was changed", "Run the command again and type the name of the stack."
		return nil, need
	}
	for _, o := range v.FirewallPorts {
		if !o.Closable || slices.ContainsFunc(ports, o.same) {
			continue
		}
		_, _ = fmt.Fprintf(w, "Close port %s in the firewall? No other stack publishes it. [y/N] ", o)
		if line, _ := in.ReadString('\n'); slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(line))) {
			ports = append(ports, o)
		}
	}
	return ports, nil
}

// apply carries the plan out and prints the result.
func (r *stackRemove) apply(v stackRemoveView, ports []stackRemoveOpening) error {
	res, err := r.carryOut(v, ports)
	if err != nil {
		return err
	}
	return r.finish(res)
}

// carryOut carries the plan out: first the deploy service, whose commit is what can still be refused without any
// change, then the routes, webhooks and ports, which it may not touch, then the service once more for what had to wait
// for them. An error means that nothing was removed, unless the deploy service did not answer.
func (r *stackRemove) carryOut(v stackRemoveView, ports []stackRemoveOpening) (control.StackRemoveResult, error) {
	res := control.StackRemoveResult{Stack: r.stack, Complete: true}
	if !v.Nothing {
		if err := r.removeBy(v.Fingerprint, false, &res); err != nil {
			return res, err
		}
	}
	if res.Halted {
		res.Parts = append(res.Parts, v.hostParts(control.StackPartSkipped, "an earlier part failed")...)
		return res, nil
	}
	host := r.removeRoutes(v.Routes)
	host = append(host, r.removeWebhooks(v.Webhooks)...)
	again, err := r.plan()
	if err != nil {
		res.Parts = append(append(res.Parts, host...), control.StackRemovePart{Part: control.StackPartPort, State: control.StackPartFailed,
			Detail: "the rest of the plan cannot be read: " + err.Error()})
		return res, nil
	}
	host = append(host, r.closePorts(again, ports)...)
	done := !slices.ContainsFunc(host, unfinished)
	if !again.Nothing {
		if !restOf(v, again) {
			host = append(host, control.StackRemovePart{Part: control.StackPartFolder, State: control.StackPartFailed,
				Detail: "a stack of this name came back meanwhile; look at the plan again"})
		} else {
			var last control.StackRemoveResult
			if err := r.removeBy(again.Fingerprint, done, &last); err != nil {
				host = append(host, control.StackRemovePart{Part: control.StackPartProxyNetwork, State: control.StackPartFailed, Detail: err.Error()})
			} else {
				res.Parts = mergeParts(res.Parts, last.Parts)
				if last.Commit != "" {
					res.Commit = last.Commit
				}
			}
		}
	}
	res.Parts = append(res.Parts, host...)
	return res, nil
}

func (r *stackRemove) removeBy(fingerprint string, finish bool, res *control.StackRemoveResult) error {
	return r.call(control.StackRemoveTimeout, control.StackRemoveCommand,
		control.StackRemoveArgs{Stack: r.stack, Confirm: r.stack, Fingerprint: fingerprint, Finish: finish}, res)
}

// restOf tells whether the second plan is only what the first left, so that the confirmation covers it.
func restOf(first, rest stackRemoveView) bool {
	within := func(a, b []string) bool {
		return !slices.ContainsFunc(a, func(s string) bool { return !slices.Contains(b, s) })
	}
	return !rest.Listed && rest.Folder == "" && len(rest.Containers) == 0 && within(rest.Volumes, first.Volumes) && within(rest.Networks, first.Networks)
}

func unfinished(p control.StackRemovePart) bool {
	return p.State == control.StackPartFailed || p.State == control.StackPartSkipped
}

// mergeParts takes over what the second call did with the parts of the first; a part that failed and has nothing
// left to do is done.
func mergeParts(first, second []control.StackRemovePart) []control.StackRemovePart {
	out := slices.Clone(first)
	for _, p := range second {
		i := slices.IndexFunc(out, func(o control.StackRemovePart) bool { return o.Part == p.Part })
		switch {
		case i < 0:
			out = append(out, p)
		case p.State != control.StackPartNothing:
			out[i] = p
		case unfinished(out[i]):
			out[i] = control.StackRemovePart{Part: p.Part, State: control.StackPartDone}
		}
	}
	return out
}

func (r *stackRemove) unfinishedParts(res control.StackRemoveResult) []string {
	var open []string
	for _, p := range res.Parts {
		if unfinished(p) {
			open = append(open, plainText(p.Part+" ("+p.Detail+")"))
		}
	}
	return open
}

// finish prints the result and fails when a part is not done, so that nobody takes it for removed.
func (r *stackRemove) finish(res control.StackRemoveResult) error {
	open := r.unfinishedParts(res)
	res.Complete = len(open) == 0
	if err := r.report(res); err != nil {
		return err
	}
	if res.Complete {
		return nil
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "the stack " + r.stack + " is not completely removed; not done: " + strings.Join(open, "; "),
		NextStep:      "Resolve what the parts name, then run 'sudo qhost stack remove " + r.stack + "' again; it does only what is left.",
		AgentNextStep: "Do not repeat it yourself; tell the user which parts are not done.", Cause: errors.New("incomplete")}
}

// report prints the result: one object for a script, the parts that had something to do for a person.
func (r *stackRemove) report(res control.StackRemoveResult) error {
	w, f := r.c.OutOrStdout(), r.program.Format()
	if structuredFormat(f) {
		return output.Encode(w, f, output.Object{Fields: []output.Field{{Name: "stack", Value: r.stack}, {Name: "complete", Value: res.Complete},
			{Name: "commit", Value: res.Commit}, {Name: "parts", Value: res.Parts}}})
	}
	list := output.Collection{Columns: []string{"part", "state", "detail"}}
	for _, p := range res.Parts {
		if p.State != control.StackPartNothing {
			list.Rows = append(list.Rows, output.Row{"part": p.Part, "state": p.State, "detail": plainText(p.Detail)})
		}
	}
	if len(list.Rows) == 0 {
		_, err := fmt.Fprintf(w, "Nothing is left of the stack %s.\n", r.stack)
		return err
	}
	return output.Encode(w, f, list)
}
