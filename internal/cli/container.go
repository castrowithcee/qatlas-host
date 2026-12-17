package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newContainerCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "container",
		Short: "Show the containers of the host and their logs, and start, stop or restart one",
		Long: "The container commands read every container of the host from the container engine: the stacks of this\n" +
			"host (own), other Compose projects (foreign) and containers that belong to no project (single). list,\n" +
			"show and logs change nothing; start, stop and restart act on one container after a question. list, show and logs need no sudo for\n" +
			"an administrator in the group qhost; start, stop and restart need sudo, except a restart that a\n" +
			"grant for container.restart covers (see 'qhost help grants'). Every container shows the Docker engine it\n" +
			"runs in. stats shows the history of the container resources of a stack, metrics-settings sets how long it is kept. See 'qhost help containers'.",
	}
	group.AddCommand(newContainerList(program, state), newContainerShow(program, state), newContainerLogs(program, state),
		newContainerMetricsSettingsCommand(program, state), newContainerStats(program, state))
	for _, verb := range []string{"start", "stop", "restart"} {
		group.AddCommand(newContainerAction(program, state, verb))
	}
	return group
}

func newContainerList(program *cobracli.Program, state *notRunning) *cobra.Command {
	var metrics bool
	cmd := &cobra.Command{
		Use:   "list [--metrics]",
		Short: "List all containers of the host, grouped into own stacks, foreign projects and single containers",
		Long: "list shows each group with its kind, name, state, uptime and restart count, and below a stack or project\n" +
			"its containers with their images. restarts is the count of the container engine, which counts only its own\n" +
			"restarts by the restart policy; qhost_restarts are the restarts qhost made in the last 7 days to repair a\n" +
			"failure, or - when they are not known. The state is the worst of the group: unhealthy, restarting, stopped,\n" +
			"starting, running or ok. ok is a running container whose health check passes, running one without a\n" +
			"health check, so a group is ok only when all its containers are. A foreign project shows its working directory and compose files; a foreign project that\n" +
			"has the name of a stack of this host but was started from another folder is marked as a conflict.\n\n" +
			"--metrics adds CPU and memory of the running containers. Reading them takes about two seconds per\n" +
			"running container, so the command may wait up to two minutes; if a reading fails or time runs out, the\n" +
			"result says metrics are incomplete. With --output json the groups are printed with their engine, and notes\n" +
			"holds what a person should know. The history with peaks and limits is 'qhost container stats <stack>'.\n\n" + wrapHelp(containerListEngineNote),
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			res, err := listContainers(c, state, metrics)
			if err != nil {
				return err
			}
			if res.MetricsIncomplete {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "note: metrics are incomplete; a running container has no reading")
			}
			for _, n := range res.notes {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "note: "+n)
			}
			return encodeContainerList(c.OutOrStdout(), program.Format(), res, metrics)
		},
	}
	cmd.Flags().BoolVar(&metrics, "metrics", false, "add CPU and memory of the running containers (slow)")
	return cmd
}

func newContainerShow(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Show the details of one container: ports, mounts, networks, labels and variable names",
		Long: "show takes the name or the ID of a container and shows its group, state, ports, mounts, networks and\n" +
			"labels, and the names of its environment variables. The values of the variables are never shown.\n" +
			"It also shows where the state comes from: the health check command, its interval, timeout and retries,\n" +
			"and the last run with its time, exit code and output, or 'no health check'. The state is ok for a running\n" +
			"container whose health check passes, running for one without a health check. Command and output are\n" +
			"masked: secret values of an own stack are replaced, and a foreign or single container shows neither.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			d, err := locateContainer(c, state, engine, args[0], false)
			if err != nil {
				return err
			}
			return encodeContainerDetail(c.OutOrStdout(), program.Format(), d)
		},
	}
	addEngineFlag(cmd, &engine, containerEngineUsage, containerEngineNote)
	return cmd
}

// containerEngineUsage is the usage of --engine of the commands that name one container.
const containerEngineUsage = "Docker engine of the container: " + engineIDs + "; needed only when several engines have a container of that name"

var containerActionCommands = map[string]string{
	"start": control.ContainerStartCommand, "stop": control.ContainerStopCommand, "restart": control.ContainerRestartCommand,
}

func newContainerAction(program *cobracli.Program, state *notRunning, verb string) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	long := map[string]string{
		"start": "start starts a stopped container and waits up to a minute until it runs and, if it has a health check,\n" +
			"is healthy. A container that already runs is left as it is.",
		"stop": "stop signals the container to end and kills it after ten seconds. A container that is already stopped\n" +
			"is left as it is.",
		"restart": "restart stops the container as stop does, starts it and waits up to a minute until it runs and, if it\n" +
			"has a health check, is healthy.",
	}[verb]
	cmd := &cobra.Command{
		Use:   verb + " <name> [--yes]",
		Short: map[string]string{"start": "Start a container", "stop": "Stop a container", "restart": "Restart a container"}[verb],
		Long: long + "\nIt takes the name or the ID of any container of the host, also a foreign or single one. A\n" +
			"container of a stack of this host is refused while a run of that stack is active. At a terminal the\n" +
			"command asks first (default no); without a terminal it refuses unless --yes is given (with --agent,\n" +
			"--yes is always needed).",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			d, err := locateContainer(c, state, engine, args[0], true)
			if err != nil {
				return err
			}
			question := fmt.Sprintf("%s container %s (%s)?", strings.ToUpper(verb[:1])+verb[1:], d.Name, containerKindText(d))
			return gate.Run(cobracli.Request{Question: question}, func() error {
				var res control.ContainerActionResult
				if err := containerCall(c, state, control.ContainerActionTimeout, containerActionCommands[verb],
					control.ContainerActionArgs{Name: d.ID}, &res); err != nil {
					return err
				}
				if err := encodeContainerAction(c.OutOrStdout(), program.Format(), res); err != nil {
					return err
				}
				if res.NotReady != "" {
					return &cli.Failure{Code: output.CodeRuntime, Message: "container " + res.Name + " is not ready: " + res.NotReady,
						NextStep: "Check the container with 'qhost container show " + res.Name + "'."}
				}
				return nil
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	addEngineFlag(cmd, &engine, containerEngineUsage, containerEngineNote)
	return cmd
}

func containerKindText(d control.ContainerDetail) string {
	var kind string
	switch d.Kind {
	case control.ContainerKindOwn:
		kind = "own, stack " + d.Project
	case control.ContainerKindForeign:
		kind = "foreign, project " + d.Project
	default:
		kind = "single"
	}
	if d.Engine != "" {
		kind += ", engine " + d.Engine
	}
	return kind
}

func encodeContainerAction(w io.Writer, format output.Format, res control.ContainerActionResult) error {
	return output.Encode(w, format, output.Object{Fields: []output.Field{
		{Name: "name", Value: res.Name}, {Name: "kind", Value: res.Kind}, {Name: "state", Value: res.State},
		{Name: "engine_state", Value: res.EngineState}, {Name: "health", Value: res.Health},
		{Name: "not_ready", Value: res.NotReady},
	}})
}

// containerCall adds the codes of the container engine to what failureOf knows.
func containerCall(c *cobra.Command, state *notRunning, limit time.Duration, command string, args, result any) error {
	err := callFor(c.Context(), limit, targetOf(c.Context()).endpoint(), command, args, result)
	if err == nil {
		return nil
	}
	if errors.Is(err, client.ErrNotRunning) {
		state.seen = true
	}
	return containerFailure(c.Context(), err)
}

// containerFailure turns an error of a call to the deploy service of the target of ctx into a diagnostic.
func containerFailure(ctx context.Context, err error) error {
	var remote *control.Error
	if errors.As(err, &remote) {
		switch remote.Code {
		case control.CodeDockerUnreachable:
			return &cli.Failure{Code: output.CodeUnreachable, Message: "the container engine is not reachable",
				NextStep: "Run 'qhost doctor' to find the cause. Start the container engine, or point the service at its socket with 'qhost deploy-service run --docker-socket'.", Cause: err}
		case control.CodeDockerPermission:
			return &cli.Failure{Code: output.CodePermission, Message: "the service may not use the container engine",
				NextStep: "Give the service user access to the engine's socket, then run the command again.", Cause: err}
		case control.CodeDockerTimeout:
			return &cli.Failure{Code: output.CodeTimeout, Message: "the container engine did not answer in time",
				NextStep: "Check that the container engine is healthy, then run the command again.", Cause: err}
		case control.CodeNotFound:
			return &cli.Failure{Code: output.CodeNotFound, Message: "no such container",
				NextStep: "List the containers with 'qhost container list'.", Cause: err}
		case control.CodeTooLarge:
			return &cli.Failure{Code: output.CodeRuntime, Message: "the answer is too large for the service channel: " + remote.Message,
				NextStep: "Use 'qhost container show <name>' for single containers.", Cause: err}
		}
	}
	return targetFailure(ctx, err)
}

func encodeContainerList(w io.Writer, format output.Format, res containerListing, metrics bool) error {
	if format == output.FormatJSON || format == output.FormatTOON {
		fields := []output.Field{{Name: "groups", Value: structured(format, res.Groups)}}
		if res.MetricsIncomplete {
			fields = append(fields, output.Field{Name: "metrics_incomplete", Value: true})
		}
		if len(res.notes) > 0 {
			fields = append(fields, output.Field{Name: "notes", Value: res.notes})
		}
		return output.Encode(w, format, output.Object{Fields: fields})
	}
	columns := []string{"kind", "engine", "name", "state", "uptime", "restarts", "qhost_restarts", "image"}
	if metrics {
		columns = append(columns, "cpu", "memory")
	}
	columns = append(columns, "details")
	rows := make([]output.Row, 0, len(res.Groups))
	for _, g := range res.Groups {
		name := g.Name
		if g.Conflict {
			name += " (conflict)"
		}
		row := output.Row{"kind": g.Kind, "engine": g.Engine, "name": name, "state": g.State, "uptime": uptimeText(g.UptimeSeconds),
			"restarts": int64(g.Restarts), "qhost_restarts": control.CountText(g.QhostRestarts), "details": groupDetails(g)}
		metricsCells(row, g.Metrics)
		if g.Kind == control.ContainerKindSingle && len(g.Containers) == 1 {
			row["image"] = g.Containers[0].Image
			if g.Containers[0].Health != "" {
				row["details"] = "health " + g.Containers[0].Health
			}
			rows = append(rows, row)
			continue
		}
		rows = append(rows, row)
		for _, ct := range g.Containers {
			cr := output.Row{"name": "  " + ct.Name, "state": ct.State, "uptime": uptimeText(ct.UptimeSeconds),
				"restarts": int64(ct.Restarts), "qhost_restarts": control.CountText(ct.QhostRestarts), "image": ct.Image}
			if ct.Health != "" {
				cr["details"] = "health " + ct.Health
			}
			metricsCells(cr, ct.Metrics)
			rows = append(rows, cr)
		}
	}
	return output.Encode(w, format, output.Collection{Columns: columns, Rows: rows})
}

func groupDetails(g control.ContainerGroup) string {
	var parts []string
	if g.ReadOnly {
		parts = append(parts, "read-only: the engine has no deploy service")
	}
	if g.Conflict {
		parts = append(parts, "conflict: has the name of a stack of this host but was started from another folder")
	}
	if g.WorkingDir != "" {
		parts = append(parts, "dir "+g.WorkingDir)
	}
	if len(g.ConfigFiles) > 0 {
		parts = append(parts, "files "+strings.Join(g.ConfigFiles, ","))
	}
	return strings.Join(parts, "; ")
}

func metricsCells(row output.Row, m *control.ContainerMetrics) {
	if m == nil {
		return
	}
	row["cpu"] = fmt.Sprintf("%.1f%%", m.CPUPercent)
	row["memory"] = bytesText(m.MemoryUsed)
}

// uptimeText shortens seconds to the two largest units; a container that does not run has no uptime.
func uptimeText(s int64) string {
	switch {
	case s <= 0:
		return "-"
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 86400:
		return fmt.Sprintf("%dh%dm", s/3600, s%3600/60)
	}
	return fmt.Sprintf("%dd%dh", s/86400, s%86400/3600)
}

func bytesText(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	v, suffix := float64(n), ""
	for _, s := range []string{"K", "M", "G", "T"} {
		v /= unit
		suffix = s
		if v < unit {
			break
		}
	}
	return fmt.Sprintf("%.1f%s", v, suffix)
}

func encodeContainerDetail(w io.Writer, format output.Format, d control.ContainerDetail) error {
	if format == output.FormatJSON || format == output.FormatTOON {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "name", Value: d.Name}, {Name: "id", Value: d.ID}, {Name: "engine", Value: d.Engine}, {Name: "kind", Value: d.Kind},
			{Name: "project", Value: d.Project}, {Name: "conflict", Value: d.Conflict},
			{Name: "image", Value: d.Image}, {Name: "state", Value: d.State}, {Name: "engine_state", Value: d.EngineState},
			{Name: "health", Value: d.Health}, {Name: "health_check", Value: structured(format, d.HealthCheck)},
			{Name: "uptime_seconds", Value: d.UptimeSeconds}, {Name: "restarts", Value: d.Restarts},
			{Name: "qhost_restarts", Value: structured(format, d.QhostRestarts)},
			{Name: "metrics", Value: structured(format, d.Metrics)},
			{Name: "ports", Value: structured(format, d.Ports)}, {Name: "mounts", Value: structured(format, d.Mounts)}, {Name: "networks", Value: structured(format, d.Networks)},
			{Name: "labels", Value: d.Labels}, {Name: "env_names", Value: d.EnvNames},
		}})
	}
	var ports, mounts, networks, labels []string
	for _, p := range d.Ports {
		s := fmt.Sprintf("%d/%s", p.PrivatePort, p.Protocol)
		if p.PublicPort != 0 {
			s = fmt.Sprintf("%s:%d->%s", p.HostIP, p.PublicPort, s)
		}
		ports = append(ports, s)
	}
	for _, m := range d.Mounts {
		src := m.Source
		if m.Name != "" {
			src = m.Name
		}
		s := fmt.Sprintf("%s %s:%s", m.Type, src, m.Destination)
		if m.ReadOnly {
			s += " (ro)"
		}
		mounts = append(mounts, s)
	}
	for _, n := range d.Networks {
		s := n.Name
		if n.IPAddress != "" {
			s += " " + n.IPAddress
		}
		networks = append(networks, s)
	}
	for k, v := range d.Labels {
		labels = append(labels, k+"="+v)
	}
	sort.Strings(labels)
	fields := []output.Field{
		{Name: "name", Value: d.Name}, {Name: "id", Value: d.ID}, {Name: "engine", Value: d.Engine}, {Name: "kind", Value: d.Kind},
		{Name: "project", Value: d.Project}, {Name: "conflict", Value: d.Conflict},
		{Name: "image", Value: d.Image}, {Name: "state", Value: d.State}, {Name: "engine_state", Value: d.EngineState},
		{Name: "health", Value: d.Health}, {Name: "uptime", Value: uptimeText(d.UptimeSeconds)}, {Name: "restarts", Value: int64(d.Restarts)}, {Name: "qhost_restarts", Value: control.CountText(d.QhostRestarts)},
		{Name: "ports", Value: strings.Join(ports, ", ")}, {Name: "mounts", Value: strings.Join(mounts, ", ")},
		{Name: "networks", Value: strings.Join(networks, ", ")}, {Name: "labels", Value: strings.Join(labels, ", ")},
		{Name: "env_names", Value: strings.Join(d.EnvNames, ", ")},
	}
	check, last := healthLines(d.HealthCheck)
	fields = append(fields, output.Field{Name: "health_check", Value: check})
	if last != "" {
		fields = append(fields, output.Field{Name: "last_health_run", Value: last})
	}
	return output.Encode(w, format, output.Object{Fields: fields})
}

// structured hands JSON the typed value, which keeps the order of its fields, and TOON a generic copy, because
// the TOON encoder reads maps and lists but no structs.
func structured(format output.Format, v any) any {
	if format != output.FormatTOON {
		return v
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var generic any
	if json.Unmarshal(raw, &generic) != nil {
		return v
	}
	return generic
}
