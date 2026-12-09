package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const demoHostApproveID = "h-0123456789abcdef"

// hostChannelsFake is the channel part of a host service: it keeps channels in memory and records what it was
// asked, so a test sees what reached the host and what did not.
type hostChannelsFake struct {
	mu       sync.Mutex
	channels []control.NotifyChannelInfo
	added    []control.NotifyAddArgs
	set      []control.NotifySetArgs
	tested   []string
	order    []string
}

func (h *hostChannelsFake) note(s string) {
	h.mu.Lock()
	h.order = append(h.order, s)
	h.mu.Unlock()
}

func (h *hostChannelsFake) history() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.order, ",")
}

func (h *hostChannelsFake) handlers() fakeHandlers {
	return fakeHandlers{
		control.NotifyListCommand: func(json.RawMessage) any {
			h.mu.Lock()
			defer h.mu.Unlock()
			return control.NotifyListResult{Channels: slices.Clone(h.channels)}
		},
		control.NotifyAddCommand: func(raw json.RawMessage) any {
			var a control.NotifyAddArgs
			_ = json.Unmarshal(raw, &a)
			h.note("add")
			h.mu.Lock()
			defer h.mu.Unlock()
			h.added = append(h.added, a)
			info := control.NotifyChannelInfo{Name: a.Name, Type: a.Type, Events: a.Events, Report: a.Report}
			h.channels = append(h.channels, info)
			return info
		},
		control.NotifySetCommand: func(raw json.RawMessage) any {
			var a control.NotifySetArgs
			_ = json.Unmarshal(raw, &a)
			h.mu.Lock()
			defer h.mu.Unlock()
			h.set = append(h.set, a)
			for i := range h.channels {
				if h.channels[i].Name == a.Name {
					if a.Report != "" {
						h.channels[i].Report = a.Report
					}
					return h.channels[i]
				}
			}
			return control.NewError(control.CodeNoSuchChannel, "no such channel")
		},
		control.NotifyTestCommand: func(raw json.RawMessage) any {
			var a control.NotifyNameArgs
			_ = json.Unmarshal(raw, &a)
			h.mu.Lock()
			defer h.mu.Unlock()
			h.tested = append(h.tested, a.Name)
			return control.NotifyTestResult{Name: a.Name, Type: control.NotifyWebhook}
		},
		control.NotifyRemoveCommand: func(raw json.RawMessage) any {
			var a control.NotifyNameArgs
			_ = json.Unmarshal(raw, &a)
			h.mu.Lock()
			defer h.mu.Unlock()
			h.channels = slices.DeleteFunc(h.channels, func(c control.NotifyChannelInfo) bool { return c.Name == a.Name })
			return struct{}{}
		},
	}
}

// inventedWebhookSecrets builds the secret parts of a webhook for this test run; they are not literals, so no
// fixture holds a credential.
func inventedWebhookSecrets() (url, key string) {
	return "https://hooks.example.test/" + strings.Repeat("h", 6) + "-demo-path", "key-" + strings.Repeat("k", 8) + "-demo"
}

func TestNotifyWithoutEngineActsOnTheChannelsOfTheHostWithoutADeployment(t *testing.T) {
	h := &hostChannelsFake{}
	startFakeHostService(t, h.handlers())
	url, key := inventedWebhookSecrets()
	var all []string
	step := func(stdin string, want []string, args ...string) {
		t.Helper()
		code, stdout, stderr := runWithStdin(t, stdin, args...)
		all = append(all, stdout, stderr)
		if code != 0 {
			t.Fatalf("%v: code %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
		mustContain(t, stdout, want...)
	}
	step(url+"\n"+key+"\n", []string{"ops-hook"}, "notify", "add", "ops-hook", "--type", "webhook", "--events", "failed")
	step("", []string{"ops-hook"}, "notify", "list")
	step("", []string{"ops-hook"}, "notify", "set", "ops-hook", "--immediate-events", "failed")
	step("", []string{"SENT"}, "notify", "test", "ops-hook")
	step("", nil, "notify", "remove", "ops-hook", "--yes")
	if len(h.added) != 1 || h.added[0].Secret != url || h.added[0].Key != key || len(h.set) != 1 || len(h.tested) != 1 || len(h.channels) != 0 {
		t.Fatalf("the host got added %+v, set %+v, tested %v, channels %v", h.added, h.set, h.tested, h.channels)
	}
	for _, text := range all {
		if strings.Contains(text, url) || strings.Contains(text, key) {
			t.Fatalf("a secret part appears in the output: %q", text)
		}
	}
}

func TestNotifyWithoutEngineNeverReachesADeployService(t *testing.T) {
	deploy := startFakeService(t, fakeHandlers{
		control.NotifyListCommand: func(json.RawMessage) any {
			return control.NotifyListResult{Channels: []control.NotifyChannelInfo{{Name: "instance-only", Type: control.NotifySlack}}}
		},
	})
	h := &hostChannelsFake{}
	startFakeHostService(t, h.handlers())
	useDeploySetupDone(t)

	code, stdout, stderr := run(t, "notify", "list")
	if code != 0 || strings.Contains(stdout, "instance-only") || deploy.count(control.NotifyListCommand) != 0 {
		t.Fatalf("host list: code %d, stdout %q, stderr %q, deploy calls %v", code, stdout, stderr, deploy.calls)
	}
	// With --engine the same command acts on the instance, and the host is not asked.
	code, stdout, stderr = run(t, "notify", "list", "--engine", "system")
	if code != 0 || !strings.Contains(stdout, "instance-only") || deploy.count(control.NotifyListCommand) != 1 {
		t.Fatalf("instance list: code %d, stdout %q, stderr %q, deploy calls %v", code, stdout, stderr, deploy.calls)
	}
}

func TestNotifyChangeOnTheHostWithoutSudoIsRefusedAndShowsNoSecret(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the test needs a caller that is not root")
	}
	startHost(t, true)
	url, key := inventedWebhookSecrets()
	code, stdout, stderr := runWithStdin(t, url+"\n"+key+"\n", "notify", "add", "ops-hook", "--type", "webhook")
	if code == 0 || !strings.Contains(stderr, "sudo") {
		t.Fatalf("add without sudo: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	for _, text := range []string{stdout, stderr} {
		if strings.Contains(text, url) || strings.Contains(text, key) {
			t.Fatalf("a secret part appears in the refusal: %q", text)
		}
	}
	// Reading stays open to an administrator.
	if code, stdout, stderr = run(t, "notify", "list"); code != 0 || strings.Contains(stdout, "ops-hook") {
		t.Fatalf("list: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestHostNotifyChannelProposalIsApprovedAtTheHostService(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, fakeHandlers{})
	h := &hostChannelsFake{}
	var mu sync.Mutex
	shows := 0
	handlers := h.handlers()
	handlers[control.ProposalShowCommand] = func(json.RawMessage) any {
		mu.Lock()
		shows++
		mu.Unlock()
		h.note("show")
		info := proposalInfo(demoHostApproveID, control.ProposalOpen)
		info.Kind = control.ProposalKindHostNotifyChannel
		info.Fingerprint = "fp-host"
		content, _ := json.Marshal(control.ProposalNotifyChannel{Name: "ops-hook", Type: control.NotifyWebhook, Events: []string{"failed"}})
		return control.ProposalShowResult{ProposalInfo: info, Content: content}
	}
	handlers[control.ProposalApproveCommand] = func(json.RawMessage) any {
		h.note("approve")
		return proposalInfo(demoHostApproveID, control.ProposalApproving)
	}
	var result control.ProposalResultArgs
	handlers[control.ProposalResultCommand] = func(raw json.RawMessage) any {
		h.note("result")
		_ = json.Unmarshal(raw, &result)
		return proposalInfo(demoHostApproveID, control.ProposalApplied)
	}
	startFakeHostService(t, handlers)
	useTerminalStdin(t, "y\n")
	url, key := inventedWebhookSecrets()
	useHiddenInput(t, url, key)

	code, stdout, stderr := run(t, "proposal", "approve", demoHostApproveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(h.added) != 1 || h.added[0].Name != "ops-hook" || h.added[0].Secret != url || h.added[0].Key != key || !result.Applied {
		t.Fatalf("added %+v, result %+v", h.added, result)
	}
	if got := h.history(); !strings.HasSuffix(got, "approve,add,result") {
		t.Fatalf("order %q", got)
	}
	for _, text := range []string{stdout, stderr, result.Message} {
		if strings.Contains(text, url) || strings.Contains(text, key) {
			t.Fatalf("a secret part appears in the output or the result: %q", text)
		}
	}
}

func TestNotifyReportIsSetAndShown(t *testing.T) {
	h := &hostChannelsFake{}
	startFakeHostService(t, h.handlers())
	useDeploySetupDone(t)
	url, key := inventedWebhookSecrets()
	if code, out, errOut := runWithStdin(t, url+"\n"+key+"\n", "notify", "add", "ops-hook", "--type", "webhook", "--report", "daily"); code != 0 || !strings.Contains(out, "daily") {
		t.Fatalf("add: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, errOut := run(t, "notify", "set", "ops-hook", "--report", "off"); code != 0 || !strings.Contains(out, "off") {
		t.Fatalf("set: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if len(h.added) != 1 || h.added[0].Report != "daily" || len(h.set) != 1 || h.set[0].Report != "off" {
		t.Fatalf("the host got added %+v, set %+v", h.added, h.set)
	}
	if code, out, _ := run(t, "notify", "list"); code != 0 || !strings.Contains(out, "REPORT") || !strings.Contains(out, "off") {
		t.Fatalf("list: code %d, stdout %q", code, out)
	}
	if code, out, _ := run(t, "notify", "list", "--output", "json"); code != 0 || !strings.Contains(out, `"report"`) {
		t.Fatalf("list json: code %d, stdout %q", code, out)
	}
}

func TestNotifyReportIsRefusedForAnInstance(t *testing.T) {
	h := &hostChannelsFake{}
	startFakeHostService(t, h.handlers())
	useDeploySetupDone(t)
	for _, args := range [][]string{{"notify", "set", "ops-hook", "--report", "daily", "--engine", "system"},
		{"notify", "add", "x", "--type", "slack", "--report", "daily", "--engine", "system"}} {
		if code, _, errOut := run(t, args...); code == 0 || !strings.Contains(errOut, "--report belongs to the channels of the host") {
			t.Errorf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	if len(h.set) != 0 || len(h.added) != 0 {
		t.Fatalf("a refused call reached the host: %+v %+v", h.set, h.added)
	}
}
