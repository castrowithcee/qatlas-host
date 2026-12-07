package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// oneLine joins the lines of a text with single spaces, so a warning that was broken at a space can be found whole.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func removeNotifyList(channels ...control.NotifyChannelInfo) func(json.RawMessage) any {
	return func(json.RawMessage) any { return control.NotifyListResult{Channels: channels} }
}

func TestNotifyRemoveApproveWarnsAndRemovesTheChannelOnce(t *testing.T) {
	useFolderHost(t)
	env := &serviceCmdApproveEnv{kind: control.ProposalKindNotifyRemove, content: control.ProposalNotifyRemove{Name: "ops"}}
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.NotifyListCommand: removeNotifyList(
			control.NotifyChannelInfo{Name: "ops", Type: control.NotifyWebhook, BaseURL: "https://secret.example.test/x", Events: []string{"failed", "succeeded"}},
			control.NotifyChannelInfo{Name: "mail", Type: control.NotifySMTP, Events: []string{"failed"}}),
		control.NotifyRemoveCommand: func(json.RawMessage) any { return struct{}{} },
	}))
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,notify.list,show,notify.list,approve,notify.remove,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	mustContain(t, oneLine(stderr), "channel: ops", "WARNING: afterwards these events reach no channel: succeeded.", "cannot be brought back", "not shown")
	if strings.Contains(stderr+stdout, "secret.example.test") {
		t.Fatalf("an address appears: %q %q", stderr, stdout)
	}
	mustContain(t, stdout, `"removed"`, "true", `"proposal"`)
	if !env.result.Applied {
		t.Fatalf("result %+v", env.result)
	}
}

func TestNotifyRemoveApproveWarnsAboutTheLastChannelAndTheFollowersOfTheHost(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, fakeHandlers{})
	h := &hostChannelsFake{channels: []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifySlack, Events: []string{"failed"}}}}
	env := &serviceCmdApproveEnv{id: demoHostApproveID, kind: control.ProposalKindHostNotifyRemove, content: control.ProposalNotifyRemove{Name: "ops"}}
	removed := 0
	startFakeHostService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.NotifyListCommand: h.handlers()[control.NotifyListCommand],
		control.NotifyRemoveCommand: func(json.RawMessage) any {
			removed++
			return struct{}{}
		},
	}))
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", demoHostApproveID, "--output", "json")
	if code != 0 || removed != 1 || !env.result.Applied {
		t.Fatalf("code %d, removed %d, result %+v, stdout %q, stderr %q", code, removed, env.result, stdout, stderr)
	}
	mustContain(t, oneLine(stderr), "WARNING: this is the last channel", "WARNING: deploy services that follow the channels of the host")
}

func TestNotifyRemoveApproveRefusesAGoneChannelAndADecline(t *testing.T) {
	useFolderHost(t)
	env := &serviceCmdApproveEnv{kind: control.ProposalKindNotifyRemove, content: control.ProposalNotifyRemove{Name: "ops"}}
	removed := 0
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.NotifyListCommand:   removeNotifyList(),
		control.NotifyRemoveCommand: func(json.RawMessage) any { removed++; return struct{}{} },
	}))
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "no channel named ops exists now") || removed != 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

func grantRemoveEnv(t *testing.T, grants func(n int) []control.GrantInfo) (*serviceCmdApproveEnv, *[]control.GrantRemoveArgs) {
	env := &serviceCmdApproveEnv{kind: control.ProposalKindGrantRemove,
		content: control.ProposalGrantRemove{ID: "g-0123abcd", User: "ana", Action: control.GrantActionStackRestart, Stack: "web"}}
	var removed []control.GrantRemoveArgs
	n := 0
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.GrantListCommand: func(json.RawMessage) any {
			n++
			return control.GrantListResult{Grants: grants(n)}
		},
		control.GrantRemoveCommand: func(raw json.RawMessage) any {
			var a control.GrantRemoveArgs
			_ = json.Unmarshal(raw, &a)
			removed = append(removed, a)
			return control.GrantRemoveResult{Grant: control.Grant{ID: a.ID, User: "ana", Action: control.GrantActionStackRestart, Stack: "web"}}
		},
	}))
	return env, &removed
}

func theGrant(user string) []control.GrantInfo {
	return []control.GrantInfo{{Grant: control.Grant{ID: "g-0123abcd", User: user, Action: control.GrantActionStackRestart, Stack: "web"}}}
}

func TestGrantRemoveApproveWarnsWhoNeedsSudoAndRemovesThatGrant(t *testing.T) {
	useFolderHost(t)
	env, removed := grantRemoveEnv(t, func(int) []control.GrantInfo { return theGrant("ana") })
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,grant.list,show,grant.list,approve,grant.remove,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	mustContain(t, oneLine(stderr), "user: ana", "WARNING: afterwards user ana can no longer take the action stack.restart for the stack web without sudo")
	mustContain(t, stdout, `"removed"`, "g-0123abcd")
	if len(*removed) != 1 || (*removed)[0].ID != "g-0123abcd" || (*removed)[0].Stack != "web" {
		t.Fatalf("removed %+v", *removed)
	}
}

func TestGrantRemoveApproveRefusesAGrantThatIsGoneOrAnotherOne(t *testing.T) {
	for name, grants := range map[string][]control.GrantInfo{"gone": nil, "other user": theGrant("bob")} {
		t.Run(name, func(t *testing.T) {
			useFolderHost(t)
			env, removed := grantRemoveEnv(t, func(int) []control.GrantInfo { return grants })
			useTerminalStdin(t, "y\n")
			code, _, stderr := run(t, "proposal", "approve", approveID)
			if code == 0 || len(*removed) != 0 || strings.Contains(env.history(), "approve") || !strings.Contains(stderr, "nothing was applied") {
				t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
			}
		})
	}
}

func TestGrantRemoveApproveRefusesAnEffectThatChangedAfterTheQuestion(t *testing.T) {
	useFolderHost(t)
	env, removed := grantRemoveEnv(t, func(n int) []control.GrantInfo {
		g := theGrant("ana")
		if n > 1 {
			g[0].Expires = "2031-01-01"
		}
		return g
	})
	useTerminalStdin(t, "y\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || len(*removed) != 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("changed: code %d, removed %v, order %q", code, *removed, env.history())
	}
}

func credentialDeleteEnv(t *testing.T, name string, stacks ...control.StackStatus) (*serviceCmdApproveEnv, *[]string) {
	env := &serviceCmdApproveEnv{kind: control.ProposalKindCredentialDelete, content: control.ProposalCredentialDelete{Name: name}}
	var deleted []string
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.CredentialListCommand: func(json.RawMessage) any {
			return control.CredentialListResult{Credentials: []control.CredentialInfo{{Name: name}}}
		},
		control.StatusCommand: func(json.RawMessage) any {
			return control.StatusResult{Engine: control.EngineStatus{Stacks: stacks}}
		},
		control.CredentialDeleteCommand: func(raw json.RawMessage) any {
			var a control.CredentialNameArgs
			_ = json.Unmarshal(raw, &a)
			deleted = append(deleted, a.Name)
			return struct{}{}
		},
	}))
	return env, &deleted
}

func TestCredentialDeleteApproveNamesTheStacksThatLoseTheirLoginAndNeverTheValue(t *testing.T) {
	useFolderHost(t)
	web := control.StackStatus{Name: "web", Images: []control.FingerprintInfo{{Image: "registry.example.test:5000/team/web:1.2"}}}
	env, deleted := credentialDeleteEnv(t, "registry.registry.example.test-5000", web,
		control.StackStatus{Name: "db", Images: []control.FingerprintInfo{{Image: "postgres:16"}}})
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,credential.list,status,show,credential.list,status,approve,credential.delete,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	mustContain(t, oneLine(stderr), "credential: registry.registry.example.test-5000", "WARNING: afterwards the registry is asked without a login: the stacks web can no longer pull")
	if strings.Contains(stderr, "db") && strings.Contains(stderr, "stacks web, db") {
		t.Fatalf("a stack of another registry is named: %q", stderr)
	}
	mustContain(t, stdout, `"deleted"`, "true")
	if len(*deleted) != 1 || (*deleted)[0] != "registry.registry.example.test-5000" {
		t.Fatalf("deleted %v", *deleted)
	}
}

func TestCredentialDeleteApproveWarnsForTheGitHubTokenAndRefusesAGoneCredential(t *testing.T) {
	useFolderHost(t)
	env, _ := credentialDeleteEnv(t, "github.com")
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", approveID); code != 0 || !strings.Contains(oneLine(stderr), "WARNING: afterwards release notes are asked from GitHub without a token") {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}

	useFolderHost(t)
	env, _ = credentialDeleteEnv(t, "notify.ops.key")
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", approveID); code != 0 || !strings.Contains(oneLine(stderr), "holds the address, token or key of the channel ops") {
		t.Fatalf("channel credential: code %d, order %q, stderr %q", code, env.history(), stderr)
	}

	useFolderHost(t)
	gone := &serviceCmdApproveEnv{kind: control.ProposalKindCredentialDelete, content: control.ProposalCredentialDelete{Name: "github.com"}}
	startFakeService(t, gone.handlers(map[string]func(json.RawMessage) any{
		control.CredentialListCommand: func(json.RawMessage) any { return control.CredentialListResult{} },
	}))
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "no credential named github.com exists now") || strings.Contains(gone.history(), "approve") {
		t.Fatalf("code %d, order %q, stderr %q", code, gone.history(), stderr)
	}
}

func TestAgentAsRootNamesTheKindOfTheRemovalCommands(t *testing.T) {
	asEuid(t, 0)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"notify", "remove", "ops", "--yes", "--agent"}, "--kind host-notify-remove"},
		{[]string{"notify", "remove", "ops", "--engine", "system", "--yes", "--agent"}, "With --engine the kind is notify-remove"},
		{[]string{"grant", "remove", "g-0123abcd", "--yes", "--agent"}, "--kind grant-remove"},
		{[]string{"credential", "delete", "github.com", "--yes", "--agent"}, "--kind credential-delete"},
	} {
		code, _, stderr := run(t, tc.args...)
		if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: code %d, stderr %q", tc.args, code, stderr)
		}
	}
}
