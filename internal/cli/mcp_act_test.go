package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

func mcpDo(t *testing.T, name, args string) mcpReply {
	t.Helper()
	return mcpSession(t, &redact.Redactor{}, mcpTool(toolAct, `{"name":"`+name+`","arguments":`+args+`}`))[0]
}

func (r mcpReply) code() string { return r.Result.Struct.Code }

// asUser makes the calls of the test come from the user, for the service and for the server.
func asUser(t *testing.T, uid int) {
	t.Helper()
	old := mcpUID
	t.Cleanup(func() { mcpUID = old; testPeerUID.Store(0) })
	mcpUID = func() int { return uid }
	testPeerUID.Store(uint32(uid))
}

func searchOne(t *testing.T, name string) mcpFunction {
	t.Helper()
	return functionsOf(t, mcpSession(t, &redact.Redactor{}, mcpTool("functions_search", `{"query":"`+name+`"}`))[0])[name]
}

func TestMCPDescribesEveryKindOfProposal(t *testing.T) {
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	submit, _, err := root.Find([]string{"proposal", "submit"})
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Fields(strings.SplitN(submit.Use, "--kind ", 2)[1])[0]
	want := strings.Split(line, "|")
	var got []string
	for i, name := range []string{"proposal.submit", "host.proposal.submit"} {
		r := mcpSession(t, &redact.Redactor{}, mcpTool("functions_describe", `{"name":"`+name+`"}`))[0]
		var f mcpFunction
		if err := json.Unmarshal(r.answer(t).Result, &f); err != nil || f.Tool != toolAct {
			t.Fatalf("%s: %v %+v", name, err, f)
		}
		for _, k := range f.Kinds {
			got = append(got, k.Kind)
			if _, unnamed := k.Content["properties"].(map[string]any)[""]; unnamed || k.Description == "" || hostKind(k.Kind) != (i == 1) {
				t.Errorf("%s: %+v", name, k)
			}
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("kinds %v, want %v", got, want)
	}
}

func TestMCPSubmitsAndWithdrawsProposals(t *testing.T) {
	startGrantService(t)
	asUser(t, 4100)
	var info control.ProposalInfo
	for _, args := range []string{
		`{"kind":"source-add","content":{"path":"/srv/demo-other"}}`,
		`{"kind":"stack-settings","content":{"stack":"plain-stack","settings":{"version":1,"update":{"mode":"manual"}}}}`,
		`{"kind":"window","content":{"start":"02:30"},"reason":"quieter at night"}`,
		`{"kind":"notify-channel","content":{"name":"demo","type":"webhook"}}`,
		`{"kind":"stack-action","content":{"stack":"plain-stack","action":"restart"}}`,
		`{"kind":"grant","content":{"action":"stack.restart","stack":"plain-stack","reason":"after the import"}}`,
	} {
		r := mcpDo(t, "proposal.submit", args)
		if r.Result.IsError {
			t.Fatalf("%s: %s", args, r.text())
		}
		info = control.ProposalInfo{}
		if err := json.Unmarshal(r.answer(t).Result, &info); err != nil || info.State != control.ProposalOpen ||
			!strings.HasPrefix(info.ID, control.DeployProposalIDPrefix) || info.SubmitterUID != 4100 {
			t.Errorf("%s: %+v %v", args, info, err)
		}
	}
	id := `{"id":"` + info.ID + `"}`
	asUser(t, 4102) // another administrator
	if r := mcpDo(t, "proposal.withdraw", id); !r.Result.IsError || r.code() == codeNotExecutable {
		t.Errorf("withdrawing the proposal of another user: %+v", r.Result)
	}
	asUser(t, 4100)
	if r := mcpDo(t, "proposal.withdraw", id); r.Result.IsError || !strings.Contains(r.text(), control.ProposalWithdrawn) {
		t.Errorf("withdraw: %s", r.text())
	}
}

func TestMCPRefusesWhatIsNoProposal(t *testing.T) {
	startGrantService(t)
	asUser(t, 4100)
	if r := mcpDo(t, "proposal.submit", `{"kind":"window","content":{"start":"26:00"}}`); r.code() != control.CodeInvalid || r.Result.Struct.Message == "" {
		t.Errorf("invalid content: %+v", r.Result)
	}
	if r := mcpOne(t, "proposal.submit", `{"kind":"window","content":{"start":"02:30"}}`); r.code() != codeNotExecutable || !strings.Contains(r.text(), toolAct) {
		t.Errorf("functions_invoke: %+v", r.Result)
	}
	big := strings.Repeat("x", control.ProposalMaxBytes+control.ProposalMaxReasonChars*4)
	if r := mcpDo(t, "proposal.submit", `{"kind":"source-add","content":{"path":"/`+big+`"}}`); !strings.Contains(r.text(), "64 KiB") {
		t.Errorf("a too large proposal: %.200s", r.text())
	}
}

func TestMCPSubmitsProposalsOfTheHost(t *testing.T) {
	startFakeService(t, fakeHandlers{control.StatusCommand: idleStatus})
	startHost(t, true)
	r := mcpDo(t, "host.proposal.submit", `{"kind":"host-change","content":{"action":"group.create","args":["demo"]}}`)
	if r.Result.IsError || !strings.Contains(r.text(), control.HostProposalIDPrefix) {
		t.Errorf("host-change: %s", r.text())
	}
	r = mcpDo(t, "host.proposal.submit", `{"kind":"command","content":{"commands":["true"],"reason":"demo"}}`)
	if r.code() != control.CodeCommandsDisabled || r.Result.Struct.Message == "" {
		t.Errorf("command while it is off: %+v", r.Result)
	}
}

func TestMCPRunsAnActionOnlyUnderAGrant(t *testing.T) {
	old := testDeployer
	testDeployer = okDeployer{}
	t.Cleanup(func() { testDeployer = old })
	startGrantService(t)
	settle(t)
	asUser(t, 4100)
	restart := func(stack string) mcpReply { return mcpDo(t, "stack.restart", `{"stack":"`+stack+`"}`) }
	if f := searchOne(t, "stack.restart"); f.Executable || !strings.Contains(f.Way, "the kind grant") {
		t.Errorf("without a grant: %+v", f)
	}
	if r := restart("plain-stack"); r.code() != codeNotRoot || !strings.Contains(r.text(), "the kind grant") {
		t.Errorf("without a grant: %+v", r.Result)
	}

	testPeerUID.Store(0)
	if code, _, stderr := run(t, "grant", "add", "demo-admin", "stack.restart", "plain-stack", "--confirm"); code != 0 {
		t.Fatalf("grant add: %s", stderr)
	}
	testPeerUID.Store(4100)
	if f := searchOne(t, "stack.restart"); !f.Executable || f.Tool != toolAct || f.Way != "" {
		t.Errorf("with a grant: %+v", f)
	}
	if f := searchOne(t, "update.run"); f.Executable {
		t.Errorf("the grant covers another action: %+v", f)
	}
	if r := restart("plain-stack"); r.Result.IsError {
		t.Errorf("with a grant: %s", r.text())
	}
	if r := restart("demo-stack"); r.code() != codeNotRoot || !strings.Contains(r.text(), "the kind grant") {
		t.Errorf("another stack: %+v", r.Result)
	}

	asUser(t, 0)
	if r := restart("plain-stack"); r.code() != string(codeAgentAsRoot) {
		t.Errorf("as root: %+v", r.Result)
	}
}

func TestMCPActTakesOnlyTheGrantedForm(t *testing.T) {
	var updates []string
	deploy, _ := startMCPServices(t, fakeHandlers{
		control.StacksListCommand: func(json.RawMessage) any {
			return control.StacksResult{Stacks: []control.StackInfo{{Name: "web"}}}
		},
		control.UpdateRunCommand:   func(json.RawMessage) any { return map[string]any{} },
		control.UpdatesListCommand: func(raw json.RawMessage) any { updates = append(updates, string(raw)); return map[string]any{} },
	}, fakeHandlers{})
	asUser(t, 1000)
	for _, args := range []string{`{"stacks":["web"],"version":"2"}`, `{"stacks":["web"],"variable":"TAG"}`, `{"stacks":["web","db"]}`, `{"stacks":[]}`} {
		if r := mcpDo(t, "update.run", args); r.code() != "invalid-arguments" {
			t.Errorf("update.run %s: %+v", args, r.Result)
		}
	}
	if r := mcpDo(t, "container.restart", `{"name":"web","grace_seconds":5}`); r.code() != "invalid-arguments" {
		t.Errorf("container.restart with a grace period: %+v", r.Result)
	}
	if n := deploy.count(control.UpdateRunCommand); n != 0 {
		t.Errorf("%d refused updates reached the service", n)
	}
	if r := mcpDo(t, "update.run", `{"stacks":["web"]}`); r.Result.IsError || deploy.count(control.UpdateRunCommand) != 1 {
		t.Errorf("update.run: %+v", r.Result)
	}
	if r := mcpDo(t, "update.check", `{"stack":"web"}`); r.Result.IsError || len(updates) != 1 || !strings.Contains(updates[0], `"refresh":true`) {
		t.Errorf("update.check: %+v, %v", r.Result, updates)
	}
}

func TestMCPActRefusesEverythingElse(t *testing.T) {
	deploy, host := startMCPServices(t, fakeHandlers{}, fakeHandlers{})
	asUser(t, 1000)
	var calls, names []string
	for _, e := range tools.All() {
		if isCoupled(e) || e.Class != tools.ClassPropose && !mcpGrantable(e) {
			names = append(names, e.Name)
			calls = append(calls, mcpTool(toolAct, `{"name":"`+e.Name+`","arguments":{}}`))
		}
	}
	for _, name := range []string{"proposal.approve", "proposal.reject", "grant.add", "grant.remove", "host.apply"} {
		if !slices.Contains(names, name) {
			t.Errorf("%s is not refused", name)
		}
	}
	for i, r := range mcpSession(t, &redact.Redactor{}, calls...) {
		if r.code() != codeNotExecutable {
			t.Errorf("%s: %+v", names[i], r.Result)
		}
	}
	for _, f := range []*fakeService{deploy, host} {
		for _, c := range f.calls {
			if c != control.StatusCommand {
				t.Errorf("a refused function reached a service: %s", c)
			}
		}
	}
}
