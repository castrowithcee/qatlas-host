package cli

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
)

// ExitServiceNotRunning is the exit code of a command that found no running service. The kit's exit contract
// knows only success, runtime failure and usage, so Run maps this one case on top of it.
const ExitServiceNotRunning = 3

// serviceEndpoint names the channel the commands talk to; tests replace it.
var serviceEndpoint = control.DeployEndpoint

// instanceEndpoint names the channel of a deploy service instance; tests replace it.
var instanceEndpoint = deploysetup.Instance.Endpoint

// notRunning records that the command failed because no service listens, or ended not-ready.
type notRunning struct{ seen, notReady bool }

func newStatusCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show whether the qhost services are running",
		Long: "status shows the host service and the deploy service. For the host service it shows whether it runs and its version\n" +
			"and start time; for a user of the group qhost who is no administrator it shows that it runs and is reserved for administrators. The deploy\n" +
			"service is shown as not set up until 'sudo qhost deploy-service setup'; then status asks it for its version and start time, the state of the last poll of each stack folder\n" +
			"and, per stack, what is deployed, pending or running, the last run result, a pause after a failed rollback, the operator's pause and pin, the observation time after an update, not_ready since when its HTTP check fails, window, the result of its last maintenance window (result, time, for a skip the reason and the windows skipped in a row; absent until a window gave one), and the findings,\n" +
			"whether the maintenance window is open and when it opens next (see 'qhost window'), while its run waits for its turn among the heavy tasks of the host what it waits for in window_waiting_for (window, backup, host-update, report, the security report of the host service, or other; see 'qhost help maintenance-window'), and backups: on or off, the host's switch for all stacks\n" +
			"(see 'qhost stack backup host'); where a stack's backup comes from is in 'qhost stack settings'. A stack is listed as\n" +
			"stack.<name>; when another stack folder holds its name, as source.<id>.stack.<name> (see 'qhost help sources').\n" +
			"A stack with a run in progress shows its number in active_run. A stack held by work that is no run shows what holds it in busy,\n" +
			"for example update (also while an update step waits for its turn and between two steps), backup, restore or secret; the value is a short word\n" +
			"and the list of words is not closed. A stack is free only when both active_run and busy are empty.\n" +
			"A stack folder of the system engine with the finding git-unsafe shows the reason in git_unsafe and the next step in\n" +
			"git_unsafe_fix: 'sudo qhost source secure <path>' (see 'Git in a stack folder' in 'qhost help sources'). Its new stacks that a limit holds back show with number, limit and next step in held; they are listed nowhere else.\n" +
			"Every stack folder and stack has the field engine, system here. Every instance for the rootless engine of a user that is\n" +
			"set up is listed as instance.<user>, with its unit, whether it runs and, when it does, its version and start time,\n" +
			"and its stack folders and stacks as instance.<user>.source.<id> and instance.<user>.stack.<name>, in the same form\n" +
			"with the field engine rootless:<user>. An instance that cannot be asked shows its state in instance.<user>.deploy_service.\n" +
			"A transition of the release that is still pending shows as pending_transition, with the command that runs it in\n" +
			"pending_transition_fix (see 'qhost help deploy-setup').\n" +
			"The webhook receiver is shown as hook_service: not set up until 'sudo qhost hook-service setup', then running or not running\n" +
			"as systemd reports it, with its address (hook_listen) and the number of hooks (hook_count); it needs no root.\n" +
			"Root and administrators in the group qhost may read; run it without sudo. A set up deploy service that is not running ends with exit code 3; its message and a service that shows as not running name\n" +
			"'qhost doctor' as the next step, which finds the cause, also a stored file the service refuses (see 'qhost help troubleshooting').",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			host := append(hostFields(c.Context()), instanceFields(c.Context())...)
			host = append(host, hookFields(c.Context())...)
			host = append(host, pendingTransitionFields()...)
			if !deployInstalled() {
				fields := append([]output.Field{{Name: "running", Value: false}, {Name: "deploy_service", Value: "not set up"}}, host...)
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
			}
			var st control.StatusResult
			if err := call(c.Context(), serviceEndpoint(), control.StatusCommand, nil, &st); err != nil {
				if errors.Is(err, client.ErrNotRunning) {
					state.seen = true
					return failureOf(err)
				}
				return failureOf(err)
			}
			fields := []output.Field{
				{Name: "running", Value: true},
				{Name: "version", Value: st.Version},
				{Name: "started_at", Value: st.StartedAt.UTC().Format(time.RFC3339)},
			}
			fields = append(fields, engineFields(control.EngineSystem, st.Engine)...)
			if w := st.Window; w != nil {
				fields = append(fields, output.Field{Name: "window_open", Value: w.Open},
					output.Field{Name: "window_next_opening", Value: w.NextOpening.Format(time.RFC3339)})
			}
			fields = append(fields, windowWaitFields("", st.Window)...)
			fields = append(fields, backupsFields("", st.Backups)...)
			fields = append(fields, output.Field{Name: "deploy_service", Value: "running"})
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: append(fields, host...)})
		},
	}
}

// windowWaitFields names what the run of the maintenance window waits for, nothing while it does not wait.
func windowWaitFields(prefix string, w *control.WindowResult) []output.Field {
	if w == nil || w.WaitingFor == "" {
		return nil
	}
	return []output.Field{{Name: prefix + "window_waiting_for", Value: w.WaitingFor}}
}

// doctorHint is the next step shown for a service that does not run; the doctor finds the cause, such as a stored
// file the service refuses.
const doctorHint = "run 'qhost doctor' to find the cause"

// hostFields describes the host service. A failed reading is a state of the host service, never a failure of
// the command: a user who reaches the channel but is no administrator gets "running" without details.
func hostFields(ctx context.Context) []output.Field {
	var st hostservice.StatusResult
	err := call(ctx, hostEndpoint(), control.StatusCommand, nil, &st)
	var remote *control.Error
	switch {
	case err == nil:
		return []output.Field{{Name: "host_service", Value: "running"}, {Name: "host_version", Value: st.Version},
			{Name: "host_started_at", Value: st.StartedAt.UTC().Format(time.RFC3339)}}
	case errors.Is(err, client.ErrNotRunning):
		return []output.Field{{Name: "host_service", Value: "not running"}}
	case errors.As(err, &remote) && remote.Code == control.CodeNotAdmin:
		return []output.Field{{Name: "host_service", Value: "running (reserved for administrators)"}}
	case errors.Is(err, client.ErrNoAccess):
		return []output.Field{{Name: "host_service", Value: "unknown (no access to its channel)"}}
	}
	return []output.Field{{Name: "host_service", Value: "unreachable"}}
}

// hookActive reports whether systemd runs the webhook receiver; it reads the state and changes nothing, so it
// needs no root. Tests replace it.
var hookActive = func(ctx context.Context) bool {
	return exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", deploysetup.HookService+".service").Run() == nil
}

// hookFields describes the webhook receiver: not set up, or its state from systemd with the address and the
// number of hooks from its configuration, which everybody may read. Nothing here fails the command.
func hookFields(ctx context.Context) []output.Field {
	root := deploySetup.host.Root
	if !deploysetup.HookInstalled(root) {
		return []output.Field{{Name: "hook_service", Value: "not set up"}}
	}
	state := "not running"
	if hookActive(ctx) {
		state = "running"
	}
	out := []output.Field{{Name: "hook_service", Value: state}}
	cfg, err := deploysetup.HookConfig(root)
	if err != nil {
		return append(out, output.Field{Name: "hook_config", Value: "unreadable: " + err.Error()})
	}
	return append(out, output.Field{Name: "hook_listen", Value: cfg.Listen}, output.Field{Name: "hook_count", Value: len(cfg.Hooks)})
}

// pendingTransitionFields names a transition of this release that is still pending, with the command that runs it,
// as git_unsafe does for its finding. It changes nothing and needs no root.
func pendingTransitionFields() []output.Field {
	cause := orphanIDsPending(deploySetup.host.Root)
	if cause == "" {
		return nil
	}
	return []output.Field{{Name: "pending_transition", Value: orphanIDsName + ": " + cause},
		{Name: "pending_transition_fix", Value: "sudo qhost update " + migrateCommand}}
}

// instanceFields describes every deploy service instance set up on the host. As for the host service, a failed
// reading is a state of the instance, never a failure of the command.
func instanceFields(ctx context.Context) []output.Field {
	list, err := deploysetup.Instances(deploySetup.host.Root)
	if err != nil {
		return []output.Field{{Name: "instances", Value: "unknown: " + err.Error()}}
	}
	var out []output.Field
	for _, inst := range list {
		p := "instance." + inst.User() + "."
		out = append(out, output.Field{Name: p + "unit", Value: inst.Unit()})
		var st control.StatusResult
		err := call(ctx, instanceEndpoint(inst), control.StatusCommand, nil, &st)
		var remote *control.Error
		state := "unreachable"
		switch {
		case err == nil:
			out = append(out, output.Field{Name: p + "deploy_service", Value: "running"},
				output.Field{Name: p + "version", Value: st.Version},
				output.Field{Name: p + "started_at", Value: st.StartedAt.UTC().Format(time.RFC3339)})
			out = append(out, backupsFields(p, st.Backups)...)
			out = append(out, windowWaitFields(p, st.Window)...)
			out = append(out, entryFields(p, rootlessPrefix+inst.User(), st.Engine)...)
			continue
		case errors.Is(err, client.ErrNotRunning):
			state = "not running"
			out = append(out, output.Field{Name: p + "next_step", Value: doctorHint})
		case errors.As(err, &remote) && (remote.Code == control.CodeNoAccess || remote.Code == control.CodeNotAdmin):
			state = "running (reserved for administrators)"
		case errors.Is(err, client.ErrNoAccess):
			state = "unknown (no access to its channel)"
		}
		out = append(out, output.Field{Name: p + "deploy_service", Value: state})
	}
	return out
}

// backupsFields is the host-wide backup switch of a deploy service, "on" or "off"; a service that does not tell
// shows nothing.
func backupsFields(prefix, state string) []output.Field {
	if state == "" {
		return nil
	}
	return []output.Field{{Name: prefix + "backups", Value: state}}
}

func call(ctx context.Context, ep localipc.ServiceEndpoint, command string, args, result any) error {
	return callFor(ctx, client.CallTimeout, ep, command, args, result)
}

// callFor is call with its own time limit, for commands that wait on a remote server.
func callFor(ctx context.Context, limit time.Duration, ep localipc.ServiceEndpoint, command string, args, result any) error {
	ctx = client.WithCaller(client.WithOrigin(ctx, control.OriginCLI), callerTerminal(), callerAgent())
	return client.Do(ctx, ep, limit, command, args, result)
}

// remoteNextStep is the next step for a refusal of the service that no case of failureOf names. The caller does
// not know which service answered, so the log hint names both units.
func remoteNextStep(code string) string {
	switch code {
	case control.CodeInternal:
		return "Read the cause in the service log: 'journalctl -u qhost-deploy', or 'journalctl -u qhost-deploy@<user>' for an instance."
	case control.CodeVersion, control.CodeUnknownCommand:
		return "Check that the client and the service are the same version."
	}
	return "Read the message above, correct what it names and run the command again."
}

// refusal is the diagnostic of one refusal code of the service. An empty message means the one the service sent.
type refusal struct {
	code    output.Code
	message string
	usage   bool
	next    string
}

// refusals holds the diagnostics of the service refusals that need no more than a fixed next step.
var refusals = map[string]refusal{
	control.CodeGrantsUnreadable: {code: output.CodeRuntime, next: "Run 'sudo qhost doctor --fix' to set the grants file aside; qhost never rewrites it."},
	control.CodeGitUnsafe:        {code: output.CodeRuntime, next: "For a folder of the system engine run 'sudo qhost source secure <path>' to make its .git root-only."},
	control.CodeNotRoot:          {code: output.CodePermission, next: "Run the same command with sudo, or let root add a grant for it with 'qhost grant add'."},
	control.CodeNoAccess:         {code: output.CodePermission, message: "qhost is reserved for administrators (sudo)", next: "Ask an administrator for access, or run the command as root."},
	control.CodeKeyExists:        {code: output.CodeConfirmationRequired, usage: true, next: "Run 'qhost key generate --replace' to replace it; the old key stops working at once."},
	control.CodeInvalid:          {code: output.CodeInvalidRequest, usage: true, next: "Fix the argument and run the command again."},
	control.CodeNotFound:         {code: output.CodeNotFound},
	control.CodeNoSuchCredential: {code: output.CodeNotFound, next: "List the credentials with 'qhost credential list'."},
	control.CodeNoSuchSecret:     {code: output.CodeNotFound, next: "List the secrets with 'qhost stack secret list <stack>'."},
	control.CodeNoSuchSource:     {code: output.CodeNotFound, next: "List the bound folders with 'qhost source list'."},
	control.CodeNoRepo:           {code: output.CodeNotFound, next: "Bind the stacks repository with 'qhost repo set <ssh-url>', or take over a folder with 'qhost source add <path>'."},
	control.CodeRepoBound:        {code: output.CodeInvalidRequest, usage: true, next: "Run 'qhost source remove <path>' to unbind the folder, then bind it again, or bind the repository to another folder with --dir."},
	control.CodeHostKey:          {code: output.CodeAuth, next: "Verify the new host key with the git platform's operator before changing anything; the pinned key is never replaced by this command."},
	control.CodeRemote:           {code: output.CodeUnreachable, next: "Run 'qhost doctor' if the service itself may be the cause. Check the URL, the network and that the deploy key is entered in the git platform ('qhost key show')."},
	control.CodeRunActive:        {code: output.CodeRuntime, next: "Wait for the active run to end ('qhost stack runs'), then run the command again."},
	control.CodePaused:           {code: output.CodeRuntime, next: "Find out why the rollback failed ('qhost stack runs <stack>', 'qhost stack log <run>'), fix the stack, then run 'qhost stack resume <stack>'."},
	control.CodePinned:           {code: output.CodeRuntime, next: "Unpin the stack with 'qhost stack unpin <stack>', then run the command again."},
	control.CodeStackStopped:     {code: output.CodeInvalidRequest, usage: true, next: "Run 'qhost stack start <stack>' to start it and clear the mark, then run the command again."},
	control.CodeStackAction:      {code: output.CodeRuntime, next: "Check the containers with 'qhost container list' and the service log. A stack that was never deployed needs 'qhost stack deploy <stack>'."},
	control.CodeStartNeedsDeploy: {code: output.CodeInvalidRequest, usage: true, next: "Run 'qhost stack deploy <stack>' to roll out the current state of the stack."},
	control.CodeStartRecreates:   {code: output.Code(control.CodeStartRecreates), usage: true, next: "Confirm it with 'sudo qhost stack start <stack> --recreate'."},
	control.CodeStackHeld:        {code: output.CodeInvalidRequest, usage: true, next: "Let the stack in with 'sudo qhost stack admit <stack>' (see 'qhost stack held'), then run the command again."},
	control.CodeNotHeld:          {code: output.CodeInvalidRequest, usage: true, next: "List the stacks held back with 'qhost stack held'."},
	control.CodeHeldChanged:      {code: output.Code(control.CodeHeldChanged), next: "List the stacks held back again with 'qhost stack held' and repeat the command."},
	control.CodeNotPaused:        {code: output.CodeInvalidRequest, next: "Check the stack with 'qhost status'; only a paused stack can be resumed."},
	control.CodeLocalChanges:     {code: output.CodeRuntime, next: "Resolve the local changes in the working copy of the stack; the stack is skipped until then."},
	control.CodeNoMetrics:        {code: output.CodeRuntime, next: "Run 'qhost doctor' to find why the runtime database cannot be used."},
	control.CodeNoSuchStack:      {code: output.CodeNotFound, next: "List the stacks with 'qhost stack list'; deploy one that is listed but never deployed with 'qhost stack deploy <stack>'."},
	control.CodeNoSettings:       {code: output.CodeNotFound, next: "Nothing to remove; set update or check with the TUI or 'qhost stack settings set'."},
	control.CodeNoSuchRun:        {code: output.CodeNotFound, next: "List the runs with 'qhost stack runs'."},
	control.CodeUnreadable:       {code: output.CodeConfigInvalid, next: "Find the problem with 'qhost stack check', fix it in the stacks repository and run the command again."},
	control.CodeNoDeployer:       {code: output.CodeRuntime, next: "Stacks are only reported in this version; nothing can be deployed yet."},
	control.CodeConfirmation:     {code: output.CodeConfirmationRequired, usage: true, next: "Confirm the action explicitly."},
	control.CodeNoBackups:        {code: output.CodeRuntime, next: "Update the service to a version that can back up stacks."},
	control.CodeNoBackupRules:    {code: output.CodeInvalidRequest, usage: true, next: "The stack has no backup section, no data/ directory and no named volume of its own, so there is nothing to save. Add a backup section to the stack settings (qhost TUI or 'qhost stack settings set'), or a data/ directory or a named volume to the stack; see 'qhost help backups'."},
	control.CodeNoSuchBackup:     {code: output.CodeNotFound, next: "List the backups with 'qhost stack backup list <stack>'."},
	control.CodeOtherEngine:      {code: output.CodeInvalidRequest, next: "Run 'qhost stack backup restore <stack> <backup> --engine <engine>' with the engine the backup was made in ('qhost help backups'), or choose another backup from 'qhost stack backup list <stack>'."},
	control.CodeBackupFailed:     {code: output.CodeRuntime, next: "Check the service log, then check that the stack runs; a failed backup is removed and a stopped stack is started again."},
	control.CodeBadVersion:       {code: output.CodeInvalidRequest, usage: true, next: "Choose a version of the same variant above the current one; 'qhost stack updates <stack> --refresh' shows them."},
	control.CodeRegistry:         {code: output.CodeUnreachable, next: "Run 'qhost doctor' if the service itself may be the cause. Check the network and the registry login (see 'qhost help credentials'), then run the command again."},
	control.CodeNotUpdatable:     {code: output.CodeRuntime, next: "Resolve the cause named in the message (see 'qhost status' and 'qhost help stack-settings'), then run the command again."},
	control.CodeBusy:             {code: output.CodeRuntime, next: "Run the command again in a moment."},
	control.CodeHeadMoved:        {code: output.Code(control.CodeHeadMoved), next: "Read the changes again with 'qhost source changes <path>' and the head with 'qhost source list', then run the command again."},
	control.CodePlanChanged:      {code: output.Code(control.CodePlanChanged), next: "Run the command again and read the plan it shows now."},
	control.CodeNotChanged:       {code: output.Code(control.CodeNotChanged), next: "Read the changes again with 'qhost source changes <path>' and name only files it lists, then run the command again."},
	control.CodePushRejected:     {code: output.Code(control.CodePushRejected), next: "Nothing was committed or reverted. If the remote branch moved, read the changes again with 'qhost source changes <path>' and run the command again. If the message names a refusal such as a protected branch, change the setting at the git platform first, or point the folder at another remote with 'qhost source remote <path> <ssh-url>'."},
}

// failureOf turns a channel error into a diagnostic with a next step.
func failureOf(err error) error {
	var remote *control.Error
	isRemote := errors.As(err, &remote)
	switch {
	case errors.Is(err, client.ErrNotRunning):
		if !deployInstalled() {
			return notSetUp(err)
		}
		return &cli.Failure{Code: output.CodeUnreachable, Message: "the deploy service is not running",
			NextStep: "Run 'qhost doctor' to find the cause, or start it with 'sudo systemctl start qhost-deploy', then run the command again.", Cause: err}
	case errors.Is(err, client.ErrNoAccess):
		// A dial error never carries a service refusal, so this check does not compete with the table.
		return &cli.Failure{Code: output.CodePermission, Message: "this user may not use the qhost service channel",
			NextStep: "Ask an administrator to give this user access to qhost, or run the command with sudo.", Cause: err}
	case isRemote && remote.Code == control.CodeNoSuchKey:
		f := &cli.Failure{Code: output.CodeNotFound, Message: remote.Message, Cause: err}
		// The message of a stack folder's key already names the command with its --dir.
		if !strings.Contains(remote.Message, "qhost key generate") {
			f.NextStep = "Create it first with 'qhost key generate'."
		}
		return f
	case isRemote && remote.Code == control.CodeSecrets:
		f := secretsFailure(remote.Message)
		f.Cause = err
		return f
	case isRemote:
		if r, ok := refusals[remote.Code]; ok {
			msg := r.message
			if msg == "" {
				msg = remote.Message
			}
			return &cli.Failure{Code: r.code, Message: msg, Usage: r.usage, NextStep: r.next, Cause: err}
		}
		return &cli.Failure{Code: output.CodeRuntime, Message: "the service refused the request: " + remote.Message,
			NextStep: remoteNextStep(remote.Code), Cause: err}
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "cannot talk to the service: " + err.Error(),
		NextStep: "Check that the service is healthy and run the command again.", Cause: err}
}
