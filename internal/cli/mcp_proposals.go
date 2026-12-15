package cli

import (
	"reflect"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// mcpKind describes one kind of proposal: what it asks for and the value whose fields are its content. The service
// alone checks a proposal.
type mcpKind struct {
	kind, text string
	content    any
}

var mcpKinds = []mcpKind{
	{control.ProposalKindGrant, "A standing grant for yourself for one action on one stack: " + strings.Join(control.GrantActions, ", ") +
		". expires is a date YYYY-MM-DD.", control.ProposalGrantRequest{}},
	{control.ProposalKindStackAction, "One action on a stack: " + strings.Join(control.StackActions, ", ") + ".", control.ProposalStackAction{}},
	{control.ProposalKindStackHold, "One mark of a stack: " + strings.Join(control.HoldActions, ", ") + ".", control.ProposalStackHoldInput{}},
	{control.ProposalKindUpdateVersion, "One image version variable of a stack to a version its update check offers.", control.ProposalUpdateVersionInput{}},
	{control.ProposalKindStackPromote, "The image versions of the stack source for the stack.", control.ProposalStackPromote{}},
	{control.ProposalKindRollback, "A stack back to the image versions before an update run.", control.ProposalRollbackInput{}},
	{control.ProposalKindStackBackup, "A backup of a stack now.", control.ProposalStackBackup{}},
	{control.ProposalKindStackDatadir, "The missing data directories of a stack. owner is UID:GID, mode octal.", control.ProposalStackDatadirInput{}},
	{control.ProposalKindStackSettings, "Settings of a stack: version 1 and only the sections to change, each as a whole.", control.ProposalStackSettingsInput{}},
	{control.ProposalKindSourceAdd, "A folder as a stack folder, by its absolute path and the SSH address of its repository.", control.ProposalSourceAdd{}},
	{control.ProposalKindSourceMove, "A Compose project folder into a source, both as absolute paths.", control.ProposalSourceMoveInput{}},
	{control.ProposalKindSourceChanges, "To commit or discard local changes of a stack folder.", control.ProposalSourceChangesInput{}},
	{control.ProposalKindWindow, "Parts of the maintenance window, at least one.", control.WindowSetArgs{}},
	{control.ProposalKindWindowReset, "The own maintenance window of the service away, so it follows the host again.", control.ProposalWindowReset{}},
	{control.ProposalKindNotifyChannel, "A notification channel of the deploy service, without its secret parts.", control.ProposalNotifyChannel{}},
	{control.ProposalKindNotifyTest, "A test message through a channel of the deploy service.", control.ProposalNotifyTest{}},
	{control.ProposalKindNotifyRemove, "A notification channel of the deploy service away.", control.ProposalNotifyRemove{}},
	{control.ProposalKindGrantRemove, "A standing grant away.", control.ProposalGrantRemoveRequest{}},
	{control.ProposalKindCredentialDelete, "A stored credential away.", control.ProposalCredentialDelete{}},
	{control.ProposalKindStorageClean, "The cleanup of expired data of the deploy service.", control.ProposalStorageClean{}},

	{control.ProposalKindHostChange, "One registered action of the host administration with its arguments, and for user.create and user.add-key public " +
		"SSH keys. 'qhost help host-admin' lists the actions.", control.ProposalHostChange{}},
	{control.ProposalKindHostNotifyChannel, "A notification channel of the host, without its secret parts.", control.ProposalNotifyChannel{}},
	{control.ProposalKindHostNotifyTest, "A test message through a channel of the host.", control.ProposalNotifyTest{}},
	{control.ProposalKindHostNotifyRemove, "A notification channel of the host away.", control.ProposalNotifyRemove{}},
	{control.ProposalKindHostStorageClean, "The cleanup of expired data of the host service.", control.ProposalStorageClean{}},
	{control.ProposalKindHookRefresh, "The refresh of the webhook receiver to the unit of this version.", control.ProposalHookRefresh{}},
	{control.ProposalKindHookRemove, "A webhook of a stack away.", control.ProposalHookRemoveRequest{}},
	{control.ProposalKindCommand, "Free shell commands, with a reason. Only when no other kind and no action fits, and only while an administrator has " +
		"turned the kind on. A person reads and runs the commands; nothing checks them and nothing undoes them.", control.ProposalCommand{}},
}

// mcpKindInfo is one kind as functions_describe shows it.
type mcpKindInfo struct {
	Kind        string         `json:"kind"`
	Description string         `json:"description"`
	Content     map[string]any `json:"content"`
}

// mcpKindsOf lists the kinds the host service or a deploy service keeps.
func mcpKindsOf(host bool) []mcpKindInfo {
	var out []mcpKindInfo
	for _, k := range mcpKinds {
		if hostKind(k.kind) == host {
			out = append(out, mcpKindInfo{k.kind, k.text, schemaOfType(reflect.TypeOf(k.content))})
		}
	}
	return out
}

// schemaOfType describes how encoding/json reads t. A field without omitempty is required.
func schemaOfType(t reflect.Type) map[string]any {
	switch t.Kind() {
	case reflect.Pointer:
		return schemaOfType(t.Elem())
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schemaOfType(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schemaOfType(t.Elem())}
	case reflect.Struct:
		properties, required := map[string]any{}, []string{}
		for f := range t.Fields() {
			name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
			properties[name] = schemaOfType(f.Type)
			if !strings.Contains(options, "omitempty") {
				required = append(required, name)
			}
		}
		s := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	}
	return map[string]any{}
}
