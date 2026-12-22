package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/castrowithcee/qatlas-kit/mcpserver"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// The tools that run a function.
const (
	toolInvoke = "functions_invoke"
	toolAct    = "functions_act"
)

const codeNotRoot = control.CodeNotRoot

// mcpUID is the user whose grants count; tests replace it.
var mcpUID = os.Geteuid

// mcpUpdateCheck is the action update.check of a grant. The table has no entry of its own for it, because it is the
// form of updates.list that asks the registries afresh.
var mcpUpdateCheck = tools.Entry{Name: control.GrantActionUpdateCheck, Class: tools.ClassChange, Scope: tools.ScopeStack,
	Exec: tools.ExecDeployService, Command: control.UpdatesListCommand,
	Description: "Ask the registries now for new image versions of a stack, with the release notes if changelog is set. updates.list shows the last answer.",
	Schema: mcpObject([]string{"stack"}, map[string]any{"stack": map[string]any{"type": "string"},
		"changelog": map[string]any{"type": "boolean"}})}

// mcpActSchema holds the one form a grant covers, for the actions whose entry takes more.
var mcpActSchema = map[string]json.RawMessage{
	control.GrantActionContainerRestart: mcpObject([]string{"name"}, map[string]any{"name": map[string]any{"type": "string"}}),
	control.GrantActionUpdateRun: mcpObject([]string{"stacks"}, map[string]any{"stacks": map[string]any{"type": "array",
		"items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 1, "description": "The one stack to update"}}),
}

// mcpCatalog is every function the server knows, by name.
func mcpCatalog() []tools.Entry {
	list := tools.All()
	i, _ := slices.BinarySearchFunc(list, mcpUpdateCheck.Name, func(e tools.Entry, name string) int {
		if e.Name < name {
			return -1
		}
		return 1
	})
	list = slices.Insert(list, i, mcpUpdateCheck)
	for i := range list {
		if s, ok := mcpActSchema[list[i].Name]; ok {
			list[i].Schema = s
		}
	}
	return list
}

func mcpGrantable(e tools.Entry) bool { return slices.Contains(control.GrantActions, e.Name) }

// mcpGrants asks every deploy service which actions the user has a valid grant for. A service that does not answer
// adds none: this only shows what is worth a call, and the service decides each call.
func (m *mcpHost) mcpGrants(ctx context.Context) map[string]bool {
	granted := map[string]bool{}
	if m.noAccess != nil {
		return granted
	}
	targets, err := folders.engineTargets()
	if err != nil {
		return granted
	}
	for _, t := range targets {
		var res control.GrantListResult
		if call(mcpContext(ctx), t.endpoint(), control.GrantListCommand, control.GrantListArgs{}, &res) != nil {
			continue
		}
		for _, g := range res.Grants {
			if g.Invalid == "" && g.Station == "" && int(g.UID) == mcpUID() {
				granted[g.Action] = true
			}
		}
	}
	return granted
}

// act runs what changes something: a proposal of the user's own and the actions a grant can cover.
func (m *mcpHost) act(ctx context.Context, raw json.RawMessage) (any, error) {
	if m.noAccess != nil {
		return nil, mcpError(m.noAccess)
	}
	e, args, err := mcpEntry(raw)
	if err != nil {
		return nil, err
	}
	switch {
	case e.Class == tools.ClassRead:
		return nil, &mcpserver.ToolError{Code: codeNotExecutable, Message: e.Name + " only reads; run it with " + toolInvoke + "."}
	case isCoupled(e) || e.Class != tools.ClassPropose && !mcpGrantable(e):
		return nil, &mcpserver.ToolError{Code: codeNotExecutable, Message: toolAct + " does not run " + e.Name + ". " + mcpWay(e)}
	case mcpGrantable(e) && mcpUID() == 0:
		// Root needs no grant, so the service would not stop an agent; see agentRootFailure.
		return nil, &mcpserver.ToolError{Code: string(codeAgentAsRoot),
			Message: "an agent does not change anything as root; nothing was changed. " + mcpWay(e)}
	case e.Command == control.ProposalSubmitCommand && len(args) > control.ProposalMaxBytes+control.ProposalMaxReasonChars*4:
		return nil, mcpError(proposalTooLarge(nil))
	}
	res, err := m.call(ctx, e, args)
	if tool := (*mcpserver.ToolError)(nil); errors.As(err, &tool) && tool.Code == codeNotRoot {
		return nil, &mcpserver.ToolError{Code: codeNotRoot, Message: "no valid grant of this user covers " + e.Name + " here: " + tool.Message + ". " + mcpWay(e)}
	}
	return res, err
}
