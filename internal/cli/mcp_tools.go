package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/mcpserver"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

const (
	// mcpMaxResult is the longest result the server sends whole.
	mcpMaxResult = 256 << 10
	// mcpDefaultLines is how many log lines a log tool answers without limit or tail.
	mcpDefaultLines = 200
	codeNoAccess    = "no-access"
	// mcpCallLimit is how long a function may take, long enough for the slowest, a stack action.
	mcpCallLimit = control.StackActionTimeout + client.CallTimeout
)

// mcpHost serves the functions of the tool table.
type mcpHost struct {
	diag    io.Writer
	secrets *redact.Redactor
	// noAccess is why the user may use no service; functions_invoke and functions_act then answer no-access.
	noAccess error
}

// mcpResult is what every tool answers. Result is the JSON of the function, or its first bytes as text when
// the answer was cut.
type mcpResult struct {
	Result    any  `json:"result"`
	Untrusted bool `json:"untrusted"`
	Truncated bool `json:"truncated,omitempty"`
}

// mcpSchema is the schema of the entry, with engine for the functions that reach a deploy service and limit
// for the logs.
func mcpSchema(e tools.Entry) (json.RawMessage, error) {
	engine := e.Exec == tools.ExecDeployService && (e.Scope == tools.ScopeStack || e.Scope == tools.ScopeDeploy)
	logs := e.Name == "container.logs" || e.Name == "service.log"
	if !engine && !logs {
		return e.Schema, nil
	}
	var s map[string]any
	if err := json.Unmarshal(e.Schema, &s); err != nil {
		return nil, err
	}
	p := s["properties"].(map[string]any)
	if engine {
		p["engine"] = map[string]any{"type": "string", "description": "Docker engine: " + engineIDs +
			"; needed only when several engines have the stack"}
	}
	if logs {
		p["limit"] = map[string]any{"type": "integer", "minimum": 1, "maximum": control.ServiceLogMaxTail,
			"description": "Most lines to answer; the last lines come first when more exist"}
	}
	return json.Marshal(s)
}

// mcpForeignHost lists the functions of the host service and of this process whose answer holds text that
// others wrote: proposals, files, log lines and the names of login attempts.
var mcpForeignHost = map[string]bool{
	"host.proposal.list": true, "host.proposal.show": true, "host.file.read": true, "host.service.show": true,
	"host.log.list": true, "host.auth.events": true, "host.alerts.read": true, "host.security.read": true,
	"host.control.hosts": true, "host.profile.source": true, "host.profile.source.file": true, "host.profile.show": true,
}

func (m *mcpHost) run(ctx context.Context, e tools.Entry, args json.RawMessage) (json.RawMessage, error) {
	if e.Exec == tools.ExecLocal {
		return tools.Invoke(ctx, e.Name, args)
	}
	params := map[string]json.RawMessage{}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}
	engine := takeString(params, "engine")
	if e.Name == "container.logs" || e.Name == "service.log" {
		if err := limitLines(params); err != nil {
			return nil, err
		}
	}
	if e.Name == mcpUpdateCheck.Name {
		params["refresh"] = json.RawMessage("true")
	}
	t, err := m.target(ctx, e, params, engine)
	if err != nil {
		return nil, err
	}
	var arg any
	if len(params) > 0 {
		arg = params
	}
	var res json.RawMessage
	if err = callFor(ctx, mcpCallLimit, t.endpoint(), e.Command, arg, &res); err != nil && !isNoAccess(err) {
		err = targetFailure(withEngine(ctx, t), err)
	}
	return res, err
}

// takeString removes a string member and returns it.
func takeString(params map[string]json.RawMessage, key string) string {
	var s string
	_ = json.Unmarshal(params[key], &s)
	delete(params, key)
	return s
}

// limitLines turns limit into tail, the smaller of the two, and bounds a log that names neither.
func limitLines(params map[string]json.RawMessage) error {
	var tail, limit int
	_ = json.Unmarshal(params["tail"], &tail)
	_ = json.Unmarshal(params["limit"], &limit)
	switch {
	case limit > 0 && (tail <= 0 || limit < tail):
		tail = limit
	case tail <= 0:
		tail = mcpDefaultLines
	}
	delete(params, "limit")
	raw, err := json.Marshal(tail)
	params["tail"] = raw
	return err
}

// target picks the service that answers: the host service, or the deploy service of the engine that has the
// stack or the proposal, or the one the engine names or the default one.
func (m *mcpHost) target(ctx context.Context, e tools.Entry, params map[string]json.RawMessage, engine string) (engineTarget, error) {
	if e.Exec == tools.ExecHostService {
		return engineTarget{host: true}, nil
	}
	if stack := stackParam(params); e.Scope == tools.ScopeStack && stack != "" {
		return folders.locate(ctx, m.diag, engine, stackItem(stack))
	}
	if e.Command == control.ProposalShowCommand || e.Command == control.ProposalWithdrawCommand {
		var id string
		_ = json.Unmarshal(params["id"], &id)
		return folders.locateProposal(ctx, m.diag, engine, id)
	}
	return folders.instanceEngine(engine)
}

// stackParam is the stack of the arguments, or the only one of a list.
func stackParam(params map[string]json.RawMessage) string {
	var s string
	var list []string
	_ = json.Unmarshal(params["stack"], &s)
	if _ = json.Unmarshal(params["stacks"], &list); s == "" && len(list) == 1 {
		s = list[0]
	}
	return s
}

// answer wraps the JSON of a function, cut at the end when it is too long. Secrets go before the cut, which could
// otherwise leave the start of one that nothing recognizes.
func (m *mcpHost) answer(raw json.RawMessage, untrusted bool) mcpResult {
	if len(raw) <= mcpMaxResult {
		return mcpResult{Result: raw, Untrusted: untrusted}
	}
	text := m.secrets.Apply(string(raw))
	return mcpResult{Result: strings.ToValidUTF8(text[:min(len(text), mcpMaxResult)], ""), Untrusted: untrusted, Truncated: true}
}

// mcpError turns an error of a function into the error of the tool: a code an agent can branch on, never a
// stack trace.
func mcpError(err error) error {
	var tool *mcpserver.ToolError
	var remote *control.Error
	var failure *cli.Failure
	switch {
	case errors.As(err, &tool):
		return err
	case errors.Is(err, tools.ErrInvalidArguments):
		return &mcpserver.ToolError{Code: mcpserver.CodeInvalidArguments, Message: err.Error()}
	case isNoAccess(err):
		return &mcpserver.ToolError{Code: codeNoAccess, Message: noAccessMessage(err)}
	case errors.As(err, &remote):
		// The next steps of the command line name commands and sudo, which are not the ones of an agent here.
		return &mcpserver.ToolError{Code: remote.Code, Message: remote.Message}
	}
	if !errors.As(err, &failure) {
		_ = errors.As(failureOf(err), &failure)
	}
	if failure == nil {
		return err
	}
	if failure.Code == output.CodePermission {
		return &mcpserver.ToolError{Code: codeNoAccess, Message: failure.Message}
	}
	msg := failure.Message
	if failure.NextStep != "" {
		msg += " " + failure.NextStep
	}
	return &mcpserver.ToolError{Code: string(failure.Code), Message: msg}
}

func noAccessMessage(err error) string {
	var remote *control.Error
	if errors.As(err, &remote) {
		return remote.Message
	}
	return "this user may not use the qhost service channel; ask an administrator to give this user access to qhost"
}
