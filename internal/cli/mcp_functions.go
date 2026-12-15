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

// coupledCommands are the commands about the proposals on a coupled host, which the server does not offer, the read
// one included.
var coupledCommands = []string{control.ControlProposeCommand, control.ControlProposalsCommand, control.ControlWithdrawCommand}

// mcpWay says how a function the server does not run gets done. It is empty for one that it runs.
func mcpWay(e tools.Entry) string {
	switch {
	case e.Exec == tools.ExecHostService && slices.Contains(coupledCommands, e.Command):
		return "It reaches another host; run it on the command line with 'qhost control propose', 'qhost control proposals' or 'qhost control withdraw'."
	case e.Class == tools.ClassRead:
		return ""
	case e.Class == tools.ClassPropose:
		return "Submit or withdraw the proposal on the command line with 'qhost proposal'; a person decides it."
	case slices.Contains(control.GrantActions, e.Name):
		return "Ask for a standing grant of this action with a proposal of the kind grant ('qhost help grants'), or let a person run it with sudo."
	}
	return "A person does it with sudo. To propose it, see whether a kind of proposal covers it ('qhost help proposals')."
}

// mcpFunction is one entry of the tool table as the search shows it; the description adds the arguments.
type mcpFunction struct {
	Name        string          `json:"name"`
	Class       tools.Class     `json:"class"`
	Scope       tools.Scope     `json:"scope"`
	Description string          `json:"description"`
	Executable  bool            `json:"executable"`
	Way         string          `json:"way,omitempty"`
	Arguments   json.RawMessage `json:"arguments,omitempty"`
}

func mcpFunctionOf(e tools.Entry) mcpFunction {
	way := mcpWay(e)
	return mcpFunction{Name: e.Name, Class: e.Class, Scope: e.Scope, Description: e.Description, Executable: way == "", Way: way}
}

// tools are the fixed tools. The tool table is their catalog, not a list of tools, so an agent loads only the
// entries it asks for.
func (m *mcpHost) tools() []mcpserver.Tool {
	closed := mcpserver.Annotations{ReadOnly: true, Idempotent: true, ClosedWorld: true}
	return []mcpserver.Tool{
		{Name: "functions_search", Annotations: closed, Call: searchFunctions,
			Description: "Find functions of qhost by text, class and scope; without arguments list all. Each has its name, what it does, " +
				"and, when functions_invoke does not run it, the way to get it done.",
			InputSchema: mcpObject(nil, map[string]any{
				"query": map[string]any{"type": "string", "description": "Words that must all occur in the name or the description"},
				"class": map[string]any{"type": "string", "enum": []tools.Class{tools.ClassRead, tools.ClassPropose, tools.ClassChange, tools.ClassRoot},
					"description": "What a function does: read changes nothing, propose submits a proposal, change changes something through a service, root needs root"},
				"scope": map[string]any{"type": "string", "enum": []tools.Scope{tools.ScopeHost, tools.ScopeDeploy, tools.ScopeStack},
					"description": "What a function reaches: the host, a deploy service or one stack"},
			})},
		{Name: "functions_describe", Annotations: closed, Call: describeFunction,
			Description: "Show the full description of one function of qhost and the JSON schema of its arguments.",
			InputSchema: mcpObject([]string{"name"}, map[string]any{"name": mcpNameArg()})},
		{Name: "functions_invoke", Annotations: mcpserver.Annotations{ReadOnly: true}, Call: m.invoke,
			Description: "Run one function of the class read with its arguments and answer its result. A function of another class is refused with the way to get it done.",
			InputSchema: mcpObject([]string{"name"}, map[string]any{"name": mcpNameArg(),
				"arguments": map[string]any{"type": "object", "description": "Arguments as functions_describe shows them"}})},
	}
}

func mcpNameArg() map[string]any {
	return map[string]any{"type": "string", "description": "Name of the function as functions_search shows it"}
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

func searchFunctions(_ context.Context, raw json.RawMessage) (any, error) {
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
	for _, e := range tools.All() {
		text := strings.ToLower(e.Name + " " + e.Description)
		if (a.Class != "" && a.Class != e.Class) || (a.Scope != "" && a.Scope != e.Scope) ||
			slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			continue
		}
		f := mcpFunctionOf(e)
		if first, _, more := strings.Cut(f.Description, ". "); more {
			f.Description = first + "."
		}
		found = append(found, f)
	}
	return mcpResult{Result: found}, nil
}

func describeFunction(_ context.Context, raw json.RawMessage) (any, error) {
	e, _, err := mcpEntry(raw)
	if err != nil {
		return nil, err
	}
	f := mcpFunctionOf(e)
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
	e, ok := tools.Lookup(a.Name)
	if !ok {
		return e, nil, &mcpserver.ToolError{Code: codeUnknownFunction, Message: "qhost has no function of this name; find it with functions_search"}
	}
	if len(a.Arguments) == 0 {
		a.Arguments = json.RawMessage(`{}`)
	}
	return e, a.Arguments, nil
}

func (m *mcpHost) invoke(ctx context.Context, raw json.RawMessage) (any, error) {
	if m.noAccess != nil {
		return nil, mcpError(m.noAccess)
	}
	e, args, err := mcpEntry(raw)
	if err != nil {
		return nil, err
	}
	if way := mcpWay(e); way != "" {
		why := fmt.Sprintf("functions_invoke runs only functions of the class read, and %s has the class %s.", e.Name, e.Class)
		if e.Class == tools.ClassRead {
			why = "functions_invoke does not run " + e.Name + "."
		}
		return nil, &mcpserver.ToolError{Code: codeNotExecutable, Message: why + " " + way}
	}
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
