package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const networkNote = "The join is a compose file that the deploy service keeps in its own state, outside the stacks repository; the\n" +
	"compose files of the stack are never changed. Docker compose gets it as its last file at every call, so it\n" +
	"survives update, rollback and redeploy. The network is qhost-proxy-<stack> and joins the reverse proxy with\n" +
	"this one stack and nothing else. Every joined service of the stack, one or several, has the alias <service>.<stack>.qhost in it, by which the proxy reaches it. The\n" +
	"proxy joins the network by itself once a route leads to the stack ('qhost route add'), at its own next rollout. join and adopt take effect at the next rollout of the stack, which these commands do not\n" +
	"start; leave ends the join at once, because a network cannot be removed while containers are still connected to it."

// networkStates names the state of a join for people.
var networkStates = map[string]string{
	control.NetworkStateNone:    "none",
	control.NetworkStateFile:    "qhost file",
	control.NetworkStateCompose: "in the compose file",
}

func newNetworkCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "network",
		Short: "Join services of a stack to its own network with the reverse proxy, show it, end it or take it over from the compose file",
		Long: "network joins services of a stack to a network of its own, qhost-proxy-<stack>, that they share with the\n" +
			"reverse proxy and with no other stack. Run 'qhost stack network <command> --help' for one command.\n\n" + networkNote,
	}
	group.AddCommand(
		newNetworkOp(program, state, "join <stack> <service>", "Join a service of a stack to its proxy network", 2, control.StackNetworkJoinCommand,
			"join makes the service join the network qhost-proxy-<stack> by qhost's own file, next to the joins of other services of the\n"+
				"stack, which stay as they are: one stack can serve several domains from several services. A service with network_mode host, service: or container: has no network of its own to share and is refused with\n"+
				"the reason. A service the compose files do not define is refused too. It changes the stack only at its next rollout\n"+
				"('qhost stack deploy <stack>' starts one). Repeating it changes nothing. Run it with sudo.\n\n"+networkNote),
		newNetworkOp(program, state, "show <stack>", "Show how a stack is joined to its proxy network", 1, control.StackNetworkShowCommand,
			"show says where the join of the stack is held: none, qhost file (the file of the deploy service) or in the compose file (the\n"+
				"compose files of the stack join the network themselves, so qhost passes no file). It shows the network, the services, the\n"+
				"path of qhost's file and the lines that put a qhost file into the compose file. A service of the qhost file that is gone\n"+
				"or cannot join any more is reported as a problem and does nothing; the other services still join. It needs no sudo for an administrator of the group qhost.\n\n"+networkNote),
		newNetworkOp(program, state, "leave <stack> [service]", "End the join of a stack, or of one service, to its proxy network", 2, control.StackNetworkLeaveCommand,
			"leave without a service ends every join of the stack at once: it removes qhost's file, disconnects the running containers of\n"+
				"this stack from the network qhost-proxy-<stack> ('docker network disconnect') and then removes the network. With a service\n"+
				"it ends only the join of that one: the other services stay joined and the network stays, and the service leaves the\n"+
				"network at the next rollout of the stack. The output names the routes of the proxy that lead to the services whose join\n"+
				"ends, which stop answering. Containers of other stacks are never\n"+
				"disconnected. A foreign container, usually the proxy, that is still connected keeps the network; the command then names it\n"+
				"and the docker command that removes the network later. If a network is left over without a join, leave cleans it up too.\n"+
				"It prints the lines that put the join into the compose file, to keep it there. A join held by the compose files is not\n"+
				"touched: remove its lines yourself. Repeating it changes nothing. Run it with sudo.\n\n"+networkNote),
		newNetworkOp(program, state, "adopt <stack> [service]", "Keep a join from the compose file as qhost's file too", 2, control.StackNetworkAdoptCommand,
			"adopt writes qhost's file for a join that the compose files of the stack already hold. Afterwards you remove those lines\n"+
				"from the compose file yourself: qhost never changes it, and the join then stays as qhost's file from the next rollout on.\n"+
				"Name the service when several services of the compose files join the network. A stack whose compose files hold no join is\n"+
				"refused. Run it with sudo.\n\n"+networkNote),
	)
	return group
}

// newNetworkOp builds one command of the group; maxArgs counts the stack too.
func newNetworkOp(program *cobracli.Program, state *notRunning, use, short string, maxArgs int, command, long string) *cobra.Command {
	var engine string
	minArgs := maxArgs
	if command == control.StackNetworkAdoptCommand || command == control.StackNetworkLeaveCommand {
		minArgs = 1
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < minArgs || len(args) > maxArgs {
				return usageFailure("the number of arguments does not fit 'qhost stack network "+use+"'",
					"Run 'qhost stack network "+use+"' with those arguments; 'qhost stack list' names the stacks.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			a := control.StackNetworkArgs{Stack: args[0]}
			if len(args) > 1 {
				a.Service = args[1]
			}
			var res control.StackNetworkResult
			if err := credentialCall(c, state, command, a, &res); err != nil {
				return err
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: networkFields(program.Format(), command, res)}); err != nil {
				return err
			}
			// A table shows a line break as \n, so a person gets the lines as they are written in a file.
			if res.Lines != "" && !structuredFormat(program.Format()) {
				_, err := fmt.Fprint(c.OutOrStdout(), "\nTo keep the join in the compose file of the stack instead, merge these lines into it:\n\n"+res.Lines)
				return err
			}
			return nil
		},
	}
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	return cmd
}

// networkFields is the output of the four commands. A person reads the state in words and a script the code.
func networkFields(format output.Format, command string, res control.StackNetworkResult) []output.Field {
	state := any(res.State)
	if !structuredFormat(format) {
		state = networkStates[res.State]
	}
	fields := []output.Field{{Name: "stack", Value: res.Stack}, {Name: "state", Value: state}, {Name: "network", Value: res.Network}}
	if len(res.Services) > 0 {
		var services any = res.Services
		if !structuredFormat(format) {
			services = strings.Join(res.Services, ", ")
		}
		fields = append(fields, output.Field{Name: "services", Value: services})
	}
	if len(res.Routes) > 0 {
		routes := make([]string, len(res.Routes))
		for i, r := range res.Routes {
			routes[i] = r.Domain + " (" + r.Service + ")"
		}
		var v any = routes
		if !structuredFormat(format) {
			v = strings.Join(routes, ", ")
		}
		fields = append(fields, output.Field{Name: "routes", Value: v})
	}
	if command != control.StackNetworkShowCommand {
		fields = append(fields, output.Field{Name: "changed", Value: res.Changed})
	}
	for _, f := range []output.Field{{Name: "file", Value: res.File}, {Name: "problem", Value: res.Problem},
		{Name: "notice", Value: res.Notice}, {Name: "note", Value: res.Note}} {
		if f.Value != "" {
			fields = append(fields, f)
		}
	}
	if res.Lines != "" && structuredFormat(format) {
		fields = append(fields, output.Field{Name: "lines", Value: res.Lines})
	}
	return fields
}
