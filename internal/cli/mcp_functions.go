package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/jsonschema"
	"github.com/castrowithcee/qatlas-kit/mcpserver"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

const (
	codeUnknownFunction = "unknown-function"
	codeNotExecutable   = "not-executable"
)

// coupledCommands are the commands that reach or concern another host, which the server does not offer, the read ones
// included: those about the proposals on a coupled host and those about the handovers and moves of stacks.
var coupledCommands = []string{control.ControlProposeCommand, control.ControlProposalsCommand, control.ControlWithdrawCommand, control.ControlProfileProposeCommand, control.ControlProfileAssignCommand,
	control.ControlPermissionsCommand, control.ControlStationKeyCommand, control.ControlOrderCommand, control.ControlOrderStatusCommand, control.ControlOrdersCommand,
	control.ControlStackAllowedCommand, control.ControlStackOrderCommand, control.ControlStackOrderStatusCommand, control.ControlStackOrdersCommand,
	control.ControlMovePreviewCommand, control.ControlHandoverStartCommand, control.ControlHandoverContinueCommand, control.ControlHandoverShowCommand, control.ControlHandoverCancelCommand,
	control.ControlMoveStartCommand, control.ControlMoveListCommand, control.ControlMoveShowCommand, control.ControlMoveContinueCommand, control.ControlMoveCancelCommand,
	control.HandoverListCommand, control.HandoverOpenCommand, control.HandoverBeginCommand, control.HandoverDoneCommand}

func isCoupled(e tools.Entry) bool {
	return slices.Contains(coupledCommands, e.Command)
}

// mcpWay says how a function gets done that the user may not run through the server. It is empty for one that every
// user with access may run.
func mcpWay(e tools.Entry) string {
	if isCoupled(e) && e.Exec == tools.ExecDeployService {
		return "It belongs to the move of a stack between two hosts, which only a person at a terminal decides and leads."
	}
	if strings.HasPrefix(e.Command, "control.handover.") || strings.HasPrefix(e.Command, "control.move.") {
		return "It leads the move of stacks between two other hosts; run it on the command line with 'qhost control handover' or 'qhost control move'."
	}
	if e.Command == control.ControlProfileProposeCommand || e.Command == control.ControlProfileAssignCommand {
		return "It sends a profile to other hosts, which only a person does with 'qhost control propose profile'."
	}
	if isCoupled(e) {
		return "It reaches another host; run it on the command line with 'qhost control propose', 'qhost control proposals', 'qhost control withdraw', 'qhost control allowed' or 'qhost control order'."
	}
	if e.Class == tools.ClassRead || e.Class == tools.ClassPropose {
		return ""
	}
	if mcpGrantable(e) {
		return "Ask for a standing grant: " + toolAct + " with proposal.submit, the kind " + control.ProposalKindGrant +
			" and the action " + e.Name + ". A person decides it, or runs the function with sudo."
	}
	for _, line := range e.CLI {
		for _, kind := range proposalKindOf[line] {
			if submit := e.Exec != tools.ExecDeployService; submit == hostKind(kind) {
				return "A person does it with sudo. Propose it: " + toolAct + " with " + submitFunction(submit) + " and the kind " + kind + "."
			}
		}
	}
	return "A person does it with sudo. If one of the kinds that functions_describe shows for proposal.submit and " +
		"host.proposal.submit covers it, propose it."
}

func submitFunction(host bool) string {
	if host {
		return "host.proposal.submit"
	}
	return "proposal.submit"
}

// mcpFunction is one entry of the tool table as the search shows it; the description adds the arguments.
type mcpFunction struct {
	Name        string          `json:"name"`
	Class       tools.Class     `json:"class"`
	Scope       tools.Scope     `json:"scope"`
	Description string          `json:"description"`
	Executable  bool            `json:"executable"`
	Tool        string          `json:"tool,omitempty"`
	Way         string          `json:"way,omitempty"`
	Arguments   json.RawMessage `json:"arguments,omitempty"`
	// Kinds are the kinds of proposal a submission takes as kind, with the schema of content.
	Kinds []mcpKindInfo `json:"kinds,omitempty"`
}

// mcpFunctionOf describes an entry for a user with a grant for the granted actions.
func mcpFunctionOf(e tools.Entry, granted map[string]bool) mcpFunction {
	f := mcpFunction{Name: e.Name, Class: e.Class, Scope: e.Scope, Description: e.Description, Way: mcpWay(e)}
	if granted[e.Name] {
		f.Way = ""
	}
	if f.Executable = f.Way == ""; f.Executable {
		f.Tool = toolAct
		if e.Class == tools.ClassRead {
			f.Tool = toolInvoke
		}
	}
	return f
}

// tools are the fixed tools. The tool table is their catalog, not a list of tools, so an agent loads only the
// entries it asks for.
func (m *mcpHost) tools() []mcpserver.Tool {
	closed := mcpserver.Annotations{ReadOnly: true, Idempotent: true, ClosedWorld: true}
	return []mcpserver.Tool{
		{Name: "functions_search", Annotations: closed, Call: m.search,
			Description: "Find functions of qhost by text, class and scope; without arguments list all. Each has its name, what it does " +
				"and the tool that runs it, or the way to get it done.",
			InputSchema: mcpObject(nil, map[string]any{
				"query": map[string]any{"type": "string", "description": "Words that must all occur in the name or the description"},
				"class": map[string]any{"type": "string", "enum": []tools.Class{tools.ClassRead, tools.ClassPropose, tools.ClassChange, tools.ClassRoot},
					"description": "What a function does: read changes nothing, propose submits a proposal, change changes something through a service, root needs root"},
				"scope": map[string]any{"type": "string", "enum": []tools.Scope{tools.ScopeHost, tools.ScopeDeploy, tools.ScopeStack},
					"description": "What a function reaches: the host, a deploy service or one stack"},
			})},
		{Name: "functions_describe", Annotations: closed, Call: m.describe,
			Description: "Show the full description of one function of qhost and the JSON schema of its arguments; for the submission of a proposal also every kind with its content.",
			InputSchema: mcpObject([]string{"name"}, map[string]any{"name": mcpNameArg()})},
		{Name: toolInvoke, Annotations: mcpserver.Annotations{ReadOnly: true}, Call: m.invoke,
			Description: "Run one function of the class read with its arguments and answer its result. A function of another class is refused with the way to get it done.",
			InputSchema: mcpObject([]string{"name"}, map[string]any{"name": mcpNameArg(),
				"arguments": mcpArgumentsArg()})},
		{Name: toolAct, Call: m.act,
			Description: "Change something: submit or withdraw a proposal of your own, which a person decides, or run one of the actions " +
				strings.Join(control.GrantActions, ", ") + " that a person granted this user for a stack. Without a grant the action is refused with the way to ask for one.",
			InputSchema: mcpObject([]string{"name"}, map[string]any{"name": mcpNameArg(), "arguments": mcpArgumentsArg()})},
	}
}

func mcpNameArg() map[string]any {
	return map[string]any{"type": "string", "description": "Name of the function as functions_search shows it"}
}

func mcpArgumentsArg() map[string]any {
	return map[string]any{"type": "object", "description": "Arguments as functions_describe shows them"}
}

func mcpObject(required []string, properties map[string]any) json.RawMessage {
	s := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	raw, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return raw
}

func (m *mcpHost) search(ctx context.Context, raw json.RawMessage) (any, error) {
	var a struct {
		Query string
		Class tools.Class
		Scope tools.Scope
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(a.Query))
	found := []mcpFunction{}
	granted := m.mcpGrants(ctx)
	for _, e := range mcpCatalog() {
		text := strings.ToLower(e.Name + " " + e.Description)
		if (a.Class != "" && a.Class != e.Class) || (a.Scope != "" && a.Scope != e.Scope) ||
			slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			continue
		}
		f := mcpFunctionOf(e, granted)
		if first, _, more := strings.Cut(f.Description, ". "); more {
			f.Description = first + "."
		}
		found = append(found, f)
	}
	return mcpResult{Result: found}, nil
}

func (m *mcpHost) describe(ctx context.Context, raw json.RawMessage) (any, error) {
	e, _, err := mcpEntry(raw)
	if err != nil {
		return nil, err
	}
	f := mcpFunctionOf(e, m.mcpGrants(ctx))
	if e.Command == control.ProposalSubmitCommand {
		f.Kinds = mcpKindsOf(e.Exec == tools.ExecHostService)
	}
	f.Arguments, err = mcpSchema(e)
	return mcpResult{Result: f}, err
}

// mcpEntry reads the name and the arguments of a call and finds the entry.
func mcpEntry(raw json.RawMessage) (tools.Entry, json.RawMessage, error) {
	var a struct {
		Name      string
		Arguments json.RawMessage
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return tools.Entry{}, nil, err
	}
	list := mcpCatalog()
	i := slices.IndexFunc(list, func(e tools.Entry) bool { return e.Name == a.Name })
	if i < 0 {
		return tools.Entry{}, nil, &mcpserver.ToolError{Code: codeUnknownFunction, Message: "qhost has no function of this name; find it with functions_search"}
	}
	if len(a.Arguments) == 0 {
		a.Arguments = json.RawMessage(`{}`)
	}
	return list[i], a.Arguments, nil
}

func (m *mcpHost) invoke(ctx context.Context, raw json.RawMessage) (any, error) {
	if m.noAccess != nil {
		return nil, mcpError(m.noAccess)
	}
	e, args, err := mcpEntry(raw)
	if err != nil {
		return nil, err
	}
	if isCoupled(e) {
		return nil, &mcpserver.ToolError{Code: codeNotExecutable, Message: "The server does not run " + e.Name + ". " + mcpWay(e)}
	}
	if e.Class != tools.ClassRead {
		next := mcpWay(e)
		if next == "" {
			next = "Run it with " + toolAct + "."
		}
		return nil, &mcpserver.ToolError{Code: codeNotExecutable,
			Message: fmt.Sprintf("%s runs only functions of the class read, and %s has the class %s. %s", toolInvoke, e.Name, e.Class, next)}
	}
	return m.call(ctx, e, args)
}

// call checks the arguments against the schema of the entry, runs it and wraps its answer.
func (m *mcpHost) call(ctx context.Context, e tools.Entry, args json.RawMessage) (any, error) {
	schema, err := mcpSchema(e)
	if err != nil {
		return nil, err
	}
	if err := jsonschema.ValidateJSON(schema, args); err != nil {
		return nil, &mcpserver.ToolError{Code: mcpserver.CodeInvalidArguments, Message: err.Error()}
	}
	res, err := m.run(mcpContext(ctx), e, args)
	if err != nil {
		return nil, mcpError(err)
	}
	return m.answer(res, e.Exec == tools.ExecDeployService || mcpForeignHost[e.Name]), nil
}
