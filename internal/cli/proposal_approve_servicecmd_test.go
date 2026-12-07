package cli

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// serviceCmdApproveEnv is a deploy or host service that holds one open proposal of an action kind and records what it
// was asked, in order.
type serviceCmdApproveEnv struct {
	mu          sync.Mutex
	order       []string
	showN       int
	fingerprint func(n int) string
	result      control.ProposalResultArgs
	id          string
	kind        string
	content     any
}

func (e *serviceCmdApproveEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *serviceCmdApproveEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

// handlers are the proposal commands of the env and the given ones, each noted by its short name.
func (e *serviceCmdApproveEnv) handlers(more map[string]func(json.RawMessage) any) fakeHandlers {
	if e.fingerprint == nil {
		e.fingerprint = func(int) string { return "fp-one" }
	}
	if e.id == "" {
		e.id = approveID
	}
	h := fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			e.mu.Lock()
			e.showN++
			n := e.showN
			e.mu.Unlock()
			e.note("show")
			info := proposalInfo(e.id, control.ProposalOpen)
			info.Kind, info.Fingerprint, info.Reason = e.kind, e.fingerprint(n), "weekly check"
			content, _ := json.Marshal(e.content)
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.ProposalApproveCommand: func(json.RawMessage) any {
			e.note("approve")
			return proposalInfo(e.id, control.ProposalApproving)
		},
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			e.note("result")
			_ = json.Unmarshal(raw, &e.result)
			return proposalInfo(e.id, control.ProposalApplied)
		},
	}
	for name, f := range more {
		h[name] = func(raw json.RawMessage) any {
			e.note(name)
			return f(raw)
		}
	}
	return h
}

func backupApproveEnv(t *testing.T, listErr, createErr *control.Error) *serviceCmdApproveEnv {
	env := &serviceCmdApproveEnv{kind: control.ProposalKindStackBackup, content: control.ProposalStackBackup{Stack: "web"}}
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.BackupListCommand: func(json.RawMessage) any {
			if listErr != nil {
				return listErr
			}
			return control.BackupListResult{Stack: "web", Backups: []control.BackupInfo{{ID: "b1"}, {ID: "b2"}}}
		},
		control.BackupCreateCommand: func(json.RawMessage) any {
			if createErr != nil {
				return createErr
			}
			return control.BackupCreateResult{Backup: control.BackupInfo{ID: "b3", Stack: "web", Size: 42}, Removed: []string{"b1"}}
		},
	}))
	return env
}

func TestStackBackupApproveShowsTheEffectAndCreatesTheBackup(t *testing.T) {
	useFolderHost(t)
	env := backupApproveEnv(t, nil, nil)
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,"+control.BackupListCommand+",show,"+control.BackupListCommand+",approve,"+control.BackupCreateCommand+",result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	mustContain(t, stderr, "stack:    web", "2 exist now", "Effect:", "down while the backup runs", "retention limits", "weekly check")
	mustContain(t, stdout, `"backup"`, "b3", `"removed"`, "b1")
	if !env.result.Applied || env.result.Fingerprint != "fp-one" {
		t.Fatalf("result %+v", env.result)
	}
}

func TestStackBackupApproveRefusesAGoneStackADeclineAndAChangedProposal(t *testing.T) {
	useFolderHost(t)
	env := backupApproveEnv(t, control.NewError(control.CodeNoSuchStack, "no such stack"), nil)
	useTerminalStdin(t, "y\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("a gone stack: code %d, order %q", code, env.history())
	}

	env = backupApproveEnv(t, nil, nil)
	useTerminalStdin(t, "n\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("declined: code %d, order %q", code, env.history())
	}

	env = backupApproveEnv(t, nil, nil)
	env.fingerprint = func(n int) string { return map[bool]string{true: "fp-one", false: "fp-two"}[n == 1] }
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "changed since it was shown") || strings.Contains(env.history(), "approve") {
		t.Fatalf("changed proposal: code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

func TestStackBackupApproveKeepsAFailureOnTheProposalAndNeedsAPerson(t *testing.T) {
	useFolderHost(t)
	env := backupApproveEnv(t, nil, control.NewError(control.CodeBackupFailed, "the helper failed"))
	useTerminalStdin(t, "y\n")
	code, _, _ := run(t, "proposal", "approve", approveID)
	if code == 0 || env.result.Applied || env.result.Message == "" || !strings.HasSuffix(env.history(), control.BackupCreateCommand+",result") {
		t.Fatalf("code %d, order %q, result %+v", code, env.history(), env.result)
	}
	useTerminalStdin(t, "y\n")
	before := env.history()
	if code, _, _ := run(t, "proposal", "approve", approveID, "--agent"); code == 0 || env.history() != before {
		t.Fatalf("agent: code %d, order %q", code, env.history())
	}
}

func TestStackBackupApproveWithFingerprintAppliesOnlyWithConfirm(t *testing.T) {
	useFolderHost(t)
	env := backupApproveEnv(t, nil, nil)
	useTerminalStdin(t, "")
	if code, _, _ := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-one"); code == 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("without --confirm: code %d, order %q", code, env.history())
	}
	if code, _, _ := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-other", "--confirm"); code == 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("another fingerprint: code %d, order %q", code, env.history())
	}
	if code, _, stderr := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-one", "--confirm", "--output", "json"); code != 0 ||
		!strings.Contains(env.history(), control.BackupCreateCommand) {
		t.Fatalf("confirmed: code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

func TestNotifyTestApproveShowsTheTargetWithoutASecretAndSendsOnce(t *testing.T) {
	for name, ch := range map[string]struct {
		info control.NotifyChannelInfo
		want string
	}{
		"smtp":    {control.NotifyChannelInfo{Name: "ops", Type: control.NotifySMTP, Host: "mail.example.test", Port: 587, To: []string{"ops@example.test"}}, "ops@example.test"},
		"slack":   {control.NotifyChannelInfo{Name: "ops", Type: control.NotifySlack}, "not shown"},
		"webhook": {control.NotifyChannelInfo{Name: "ops", Type: control.NotifyWebhook, BaseURL: "https://secret.example.test/x"}, "not shown"},
	} {
		t.Run(name, func(t *testing.T) {
			useFolderHost(t)
			env := &serviceCmdApproveEnv{kind: control.ProposalKindNotifyTest, content: control.ProposalNotifyTest{Name: "ops"}}
			startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
				control.NotifyListCommand: func(json.RawMessage) any {
					return control.NotifyListResult{Channels: []control.NotifyChannelInfo{ch.info}}
				},
				control.NotifyTestCommand: func(json.RawMessage) any { return control.NotifyTestResult{Name: "ops", Type: ch.info.Type} },
			}))
			useTerminalStdin(t, "y\n")
			code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
			if code != 0 {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if got, want := env.history(), "show,notify.list,show,notify.list,approve,notify.test,result"; got != want {
				t.Fatalf("order %q, want %q", got, want)
			}
			mustContain(t, stderr, "channel:  ops", "one short test message", ch.want)
			mustContain(t, stdout, `"sent"`, "true")
			if strings.Contains(stderr, "secret.example.test") {
				t.Fatalf("an address appears in the effect: %q", stderr)
			}
		})
	}
}

func TestNotifyTestApproveRefusesAChannelThatIsGone(t *testing.T) {
	useFolderHost(t)
	env := &serviceCmdApproveEnv{kind: control.ProposalKindNotifyTest, content: control.ProposalNotifyTest{Name: "ops"}}
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.NotifyListCommand: func(json.RawMessage) any { return control.NotifyListResult{} },
	}))
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "no channel named ops exists now") || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

func TestNotifyTestApproveReportsADeliveryFailureOnTheProposal(t *testing.T) {
	useFolderHost(t)
	env := &serviceCmdApproveEnv{kind: control.ProposalKindNotifyTest, content: control.ProposalNotifyTest{Name: "ops"}}
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.NotifyListCommand: func(json.RawMessage) any {
			return control.NotifyListResult{Channels: []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifySlack}}}
		},
		control.NotifyTestCommand: func(json.RawMessage) any { return control.NewError("unreachable", "the channel cannot be reached") },
	}))
	useTerminalStdin(t, "y\n")
	code, _, _ := run(t, "proposal", "approve", approveID)
	if code == 0 || env.result.Applied || !strings.Contains(env.result.Message, "cannot be reached") {
		t.Fatalf("code %d, result %+v", code, env.result)
	}
}

func TestHostNotifyTestProposalIsApprovedAtTheHostService(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, fakeHandlers{})
	h := &hostChannelsFake{channels: []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifyWebhook}}}
	env := &serviceCmdApproveEnv{id: demoHostApproveID, kind: control.ProposalKindHostNotifyTest, content: control.ProposalNotifyTest{Name: "ops"}}
	startFakeHostService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.NotifyListCommand: h.handlers()[control.NotifyListCommand],
		control.NotifyTestCommand: h.handlers()[control.NotifyTestCommand],
	}))
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", demoHostApproveID, "--output", "json")
	if code != 0 || len(h.tested) != 1 || h.tested[0] != "ops" || !env.result.Applied {
		t.Fatalf("code %d, tested %v, result %+v, stdout %q, stderr %q", code, h.tested, env.result, stdout, stderr)
	}
}

func windowResetEnv(t *testing.T, origin func(n int) string) (*serviceCmdApproveEnv, *int) {
	env := &serviceCmdApproveEnv{kind: control.ProposalKindWindowReset, content: control.ProposalWindowReset{}}
	shows, resets := 0, 0
	startFakeService(t, env.handlers(map[string]func(json.RawMessage) any{
		control.WindowShowCommand: func(json.RawMessage) any {
			shows++
			return control.WindowResult{Days: []string{"mon", "thu"}, Start: "02:30", Duration: "2h", Zone: "UTC", Origin: origin(shows)}
		},
		control.WindowResetCommand: func(json.RawMessage) any {
			resets++
			return control.WindowResult{Days: []string{"daily"}, Start: "03:00", Duration: "2h", Zone: "UTC", Origin: control.WindowOriginHost}
		},
	}))
	return env, &resets
}

func TestWindowResetApproveShowsTheOwnWindowAndRemovesIt(t *testing.T) {
	useFolderHost(t)
	env, resets := windowResetEnv(t, func(int) string { return control.WindowOriginOwn })
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 || *resets != 1 || !env.result.Applied {
		t.Fatalf("code %d, resets %d, result %+v, stdout %q, stderr %q", code, *resets, env.result, stdout, stderr)
	}
	mustContain(t, stderr, "mon,thu 02:30 for 2h", "Effect:", "host window is not touched")
	mustContain(t, stdout, `"origin"`, "host")
}

func TestWindowResetApproveRefusesWithoutAnOwnWindowOrWhenItChangedAfterTheQuestion(t *testing.T) {
	useFolderHost(t)
	env, resets := windowResetEnv(t, func(int) string { return control.WindowOriginHost })
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || *resets != 0 || !strings.Contains(stderr, "follows the host window already") || strings.Contains(env.history(), "approve") {
		t.Fatalf("no own window: code %d, resets %d, stderr %q", code, *resets, stderr)
	}
	env, resets = windowResetEnv(t, func(n int) string {
		if n > 1 {
			return control.WindowOriginHost
		}
		return control.WindowOriginOwn
	})
	useTerminalStdin(t, "y\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || *resets != 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("changed after the question: code %d, resets %d, order %q", code, *resets, env.history())
	}
}

func TestAgentAsRootNamesTheKindOfTheActionCommands(t *testing.T) {
	asEuid(t, 0)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"stack", "backup", "create", "web", "--agent"}, "--kind stack-backup"},
		{[]string{"notify", "test", "ops", "--agent"}, "--kind host-notify-test"},
		{[]string{"notify", "test", "ops", "--engine", "system", "--agent"}, "With --engine the kind is notify-test"},
		{[]string{"window", "reset", "--engine", "system", "--agent"}, "--kind window-reset"},
	} {
		code, _, stderr := run(t, tc.args...)
		if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: code %d, stderr %q", tc.args, code, stderr)
		}
	}
}
