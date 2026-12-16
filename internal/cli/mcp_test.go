package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

const mcpMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

// mcpReply is one answer of the server to a request.
type mcpReply struct {
	Error  *struct{ Code int }
	Result struct {
		Content []struct{ Text string }
		IsError bool
		Struct  struct{ Code, Message string } `json:"structuredContent"`
		Tools   []struct {
			Name        string
			InputSchema json.RawMessage
			Annotations map[string]bool
		}
	}
}

// toolResult is the answer of a tool that did not fail.
type toolResult struct {
	Result    json.RawMessage
	Untrusted bool
	Truncated bool
}

func (r mcpReply) text() string { return r.Result.Content[0].Text }

func (r mcpReply) answer(t *testing.T) toolResult {
	t.Helper()
	if r.Result.IsError || len(r.Result.Content) == 0 {
		t.Fatalf("the call failed: %+v", r)
	}
	var out toolResult
	if err := json.Unmarshal([]byte(r.text()), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// mcpSession sends the requests and returns the answers in their order.
func mcpSession(t *testing.T, secrets *redact.Redactor, requests ...string) []mcpReply {
	t.Helper()
	fakeRisks(t, "", "demo")
	var replies []mcpReply
	// The server turns calls away above 16 at once.
	for batch := range slices.Chunk(requests, 16) {
		replies = append(replies, mcpStream(t, secrets, batch)...)
	}
	return replies
}

// mcpStream sends the requests with the ids 1, 2, ... over the protocol streams of one server.
func mcpStream(t *testing.T, secrets *redact.Redactor, requests []string) []mcpReply {
	t.Helper()
	srv, err := newMCPServer(context.Background(), secrets, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var in strings.Builder
	for i, r := range requests {
		in.WriteString(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,%s}`+"\n", i+1, r))
	}
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(in.String()), &out); err != nil {
		t.Fatal(err)
	}
	replies := make([]mcpReply, len(requests))
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var id struct{ ID int }
		var r mcpReply
		if json.Unmarshal([]byte(line), &id) != nil || json.Unmarshal([]byte(line), &r) != nil || id.ID < 1 || id.ID > len(requests) {
			t.Fatalf("not a protocol line: %q", line)
		}
		replies[id.ID-1] = r
	}
	return replies
}

func mcpTool(tool, args string) string {
	return fmt.Sprintf(`"method":"tools/call","params":{%s,"name":%q,"arguments":%s}`, mcpMeta, tool, args)
}

// mcpCall runs a function of the table.
func mcpCall(name, args string) string {
	return mcpTool("functions_invoke", fmt.Sprintf(`{"name":%q,"arguments":%s}`, name, args))
}

var mcpList = `"method":"tools/list","params":{` + mcpMeta + `}`

func mcpOne(t *testing.T, name, args string) mcpReply {
	t.Helper()
	return mcpSession(t, &redact.Redactor{}, mcpCall(name, args))[0]
}

func idleStatus(json.RawMessage) any {
	return control.StatusResult{Version: "9.9.9"}
}

// startMCPServices starts a fake deploy service and a fake host service with the handlers and a status each.
func startMCPServices(t *testing.T, deploy, host fakeHandlers) (*fakeService, *fakeService) {
	t.Helper()
	deploy[control.StatusCommand] = idleStatus
	host[control.StatusCommand] = func(json.RawMessage) any { return hostservice.StatusResult{Version: "9.9.9"} }
	d := startFakeService(t, deploy)
	return d, startFakeHostService(t, host)
}

// functionsOf decodes the answer of functions_search.
func functionsOf(t *testing.T, r mcpReply) map[string]mcpFunction {
	t.Helper()
	var list []mcpFunction
	if err := json.Unmarshal(r.answer(t).Result, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]mcpFunction{}
	for _, f := range list {
		out[f.Name] = f
	}
	return out
}

func TestMCPOffersFourFixedToolsAndOnlyActChanges(t *testing.T) {
	var got []string
	for _, tool := range mcpSession(t, &redact.Redactor{}, mcpList)[0].Result.Tools {
		got = append(got, tool.Name)
		if a := tool.Annotations; a["readOnlyHint"] != (tool.Name != toolAct) || a["destructiveHint"] != (tool.Name == toolAct) ||
			(tool.Name == toolAct && a["idempotentHint"]) {
			t.Errorf("%s is announced wrongly: %v", tool.Name, a)
		}
	}
	if want := []string{"functions_search", "functions_describe", "functions_invoke", "functions_act"}; !slices.Equal(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}

func TestMCPSearchFindsEveryFunctionAndNamesTheWay(t *testing.T) {
	replies := mcpSession(t, &redact.Redactor{}, mcpTool("functions_search", `{}`), mcpTool("functions_search", `{"class":"read"}`))
	all, reads := functionsOf(t, replies[0]), functionsOf(t, replies[1])
	for _, e := range tools.All() {
		f, ok := all[e.Name]
		read := e.Class == tools.ClassRead
		open := (read || e.Class == tools.ClassPropose) && !isCoupled(e)
		if _, found := reads[e.Name]; !ok || found != read || f.Class != e.Class || f.Scope != e.Scope || f.Description == "" ||
			f.Executable != open || (f.Way == "") != open {
			t.Errorf("%s: %+v", e.Name, f)
		}
	}
	if !strings.Contains(all["stack.restart"].Way, "the kind grant") || !strings.Contains(all["stack.stop"].Way, "the kind stack-action") {
		t.Errorf("ways: %q, %q", all["stack.restart"].Way, all["stack.stop"].Way)
	}
}

func TestMCPSearchFilters(t *testing.T) {
	replies := mcpSession(t, &redact.Redactor{}, mcpTool("functions_search", `{"query":"RESTART stack","class":"change","scope":"stack"}`),
		mcpTool("functions_search", `{"query":"no such words"}`))
	one := functionsOf(t, replies[0])
	for name, f := range one {
		if f.Class != tools.ClassChange || f.Scope != tools.ScopeStack {
			t.Errorf("%s does not fit the filter: %+v", name, f)
		}
	}
	if _, ok := one["stack.restart"]; !ok {
		t.Errorf("stack.restart not found: %v", one)
	}
	if got := string(replies[1].answer(t).Result); got != "[]" {
		t.Errorf("nothing found: %s", got)
	}
}

func TestMCPDescribeShowsTheArguments(t *testing.T) {
	describe := func(name string) string { return mcpTool("functions_describe", `{"name":"`+name+`"}`) }
	replies := mcpSession(t, &redact.Redactor{}, describe("stack.restart"), describe("stacks.list"), describe("container.logs"), describe("nope"))
	var f mcpFunction
	if err := json.Unmarshal(replies[0].answer(t).Result, &f); err != nil || f.Executable || f.Way == "" || !strings.Contains(string(f.Arguments), `"stack"`) {
		t.Errorf("stack.restart: %+v, %v", f, err)
	}
	if text := replies[1].text(); !strings.Contains(text, `"engine"`) || strings.Contains(text, `"way"`) {
		t.Errorf("stacks.list: %s", text)
	}
	if text := replies[2].text(); !strings.Contains(text, `"limit"`) {
		t.Errorf("container.logs: %s", text)
	}
	if code := replies[3].Result.Struct.Code; code != codeUnknownFunction {
		t.Errorf("an unknown name: %q", code)
	}
}

func TestMCPAnswersWhatTheFunctionsAnswer(t *testing.T) {
	useHostFixture(t, 0)
	deploy := control.StacksResult{Dir: "/srv/demo-stacks"}
	startMCPServices(t, fakeHandlers{control.StacksListCommand: func(json.RawMessage) any { return deploy }},
		fakeHandlers{"usage": func(json.RawMessage) any { return map[string]any{"cpu_percent": 1.5} }})
	// A local function answers what the command prints with --output json.
	_, want, _ := run(t, "host", "users", "--output", "json")
	got := mcpOne(t, "host.users.list", `{}`).answer(t)
	if string(got.Result) != strings.TrimSpace(want) || got.Untrusted {
		t.Errorf("host.users.list = %s (untrusted %v), want %s", got.Result, got.Untrusted, want)
	}
	wantDeploy, _ := json.Marshal(deploy)
	if r := mcpOne(t, "stacks.list", `{"engine":"system"}`).answer(t); string(r.Result) != string(wantDeploy) || !r.Untrusted {
		t.Errorf("stacks.list = %s (untrusted %v), want %s", r.Result, r.Untrusted, wantDeploy)
	}
	if r := mcpOne(t, "host.usage", `{}`).answer(t); string(r.Result) != `{"cpu_percent":1.5}` {
		t.Errorf("host.usage = %s", r.Result)
	}
}

func TestMCPRefusesWhatIsNoReadFunction(t *testing.T) {
	var calls, names []string
	for _, e := range tools.All() {
		if e.Class != tools.ClassRead || e.Name == "host.control.proposals" {
			names = append(names, e.Name)
			calls = append(calls, mcpCall(e.Name, `{}`))
		}
	}
	for i, r := range mcpSession(t, &redact.Redactor{}, calls...) {
		if e, _ := tools.Lookup(names[i]); !r.Result.IsError || r.Result.Struct.Code != codeNotExecutable || !strings.Contains(r.Result.Struct.Message, mcpWay(e)) {
			t.Errorf("%s is not refused with its way: %+v", names[i], r.Result)
		}
	}
	for i, want := range []string{codeUnknownFunction, "invalid-arguments", "invalid-arguments"} {
		r := mcpSession(t, &redact.Redactor{}, mcpCall("no.such.function", `{}`), mcpCall("host.users.show", `{"name":1}`),
			mcpCall("stacks.list", `{"other":"x"}`))[i]
		if !r.Result.IsError || r.Result.Struct.Code != want {
			t.Errorf("call %d: %+v, want %s", i, r.Result, want)
		}
	}
}

func TestMCPMarksLogContentCutsAndRedacts(t *testing.T) {
	secret := randomHex(t)
	// The secret lies across the cut: its start must not stay behind.
	big := strings.Repeat("x", mcpMaxResult-len(`{"text":"`)-10) + secret + strings.Repeat("x", 100)
	text := "line one " + secret
	startMCPServices(t, fakeHandlers{control.LogCommand: func(raw json.RawMessage) any {
		var a control.LogArgs
		_ = json.Unmarshal(raw, &a)
		if a.ID == "big" {
			return control.LogResult{Text: big}
		}
		return control.LogResult{Text: text}
	}}, fakeHandlers{})
	secrets := &redact.Redactor{}
	secrets.Add(secret)
	replies := mcpSession(t, secrets, mcpCall("log", `{"id":"small"}`), mcpCall("log", `{"id":"big"}`))
	small := replies[0].answer(t)
	if !small.Untrusted || small.Truncated || strings.Contains(replies[0].text(), secret) || !strings.Contains(replies[0].text(), redact.Marker) {
		t.Errorf("small log: %s", replies[0].text())
	}
	cut := replies[1].answer(t)
	var body string
	if err := json.Unmarshal(cut.Result, &body); err != nil || !cut.Truncated || !cut.Untrusted || len(body) != mcpMaxResult || strings.Contains(body, secret[:8]) {
		t.Errorf("big log: truncated %v untrusted %v, body %d bytes, %v", cut.Truncated, cut.Untrusted, len(body), err)
	}
}

func randomHex(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "demo-" + hex.EncodeToString(b)
}

func TestMCPBoundsLogLines(t *testing.T) {
	var mu sync.Mutex
	tails := map[string]int{}
	startMCPServices(t, fakeHandlers{control.ContainerLogsCommand: func(raw json.RawMessage) any {
		var a control.ContainerLogsArgs
		_ = json.Unmarshal(raw, &a)
		mu.Lock()
		tails[a.Name] = a.Tail
		mu.Unlock()
		return control.ContainerLogsResult{Lines: []control.ContainerLogLine{}}
	}}, fakeHandlers{})
	mcpSession(t, &redact.Redactor{}, mcpCall("container.logs", `{"name":"a","limit":5,"tail":10}`),
		mcpCall("container.logs", `{"name":"b","limit":50,"tail":10}`), mcpCall("container.logs", `{"name":"c"}`))
	if want := map[string]int{"a": 5, "b": 10, "c": mcpDefaultLines}; !maps.Equal(tails, want) {
		t.Errorf("tails = %v", tails)
	}
}

func TestMCPAnswersNoAccessWithoutAccess(t *testing.T) {
	startService(t, func(net.Conn) (uint32, error) { return 0, control.ErrNoAccess() })
	var calls []string
	for _, e := range tools.All() {
		if e.Class == tools.ClassRead && !strings.Contains(string(e.Schema), `"required"`) {
			calls = append(calls, mcpCall(e.Name, `{}`))
		}
	}
	if len(calls) < 20 {
		t.Fatalf("only %d functions without required arguments", len(calls))
	}
	for i, r := range mcpSession(t, &redact.Redactor{}, calls...) {
		if !r.Result.IsError || r.Result.Struct.Code != "no-access" || r.Result.Struct.Message == "" {
			t.Errorf("call %d: %+v", i, r.Result)
		}
	}
	if r := mcpSession(t, &redact.Redactor{}, mcpTool("functions_search", `{}`))[0]; r.Result.IsError {
		t.Errorf("the search needs no access: %+v", r.Result)
	}
}

func TestMCPRequestsNameTheOriginMCP(t *testing.T) {
	startService(t, func(net.Conn) (uint32, error) { return 0, nil })
	replies := mcpSession(t, &redact.Redactor{}, mcpCall("status", `{}`), mcpCall("log.list", `{}`))
	var list control.DeployLogListResult
	if err := json.Unmarshal(replies[1].answer(t).Result, &list); err != nil {
		t.Fatal(err)
	}
	for _, e := range list.Entries {
		if e.Command == control.StatusCommand && e.Origin == control.OriginMCP {
			return
		}
	}
	t.Fatalf("no status request with the origin mcp: %+v", list.Entries)
}
