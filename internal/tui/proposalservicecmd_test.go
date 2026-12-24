package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	actionBackupRow = 3
	actionTestRow   = 4
	actionResetRow  = 5
)

// addServiceCmdProposals adds a stack-backup, a notify-test and a window-reset proposal below those of kindsBackend.
// The stack demo has two backups, the channel ops a webhook and the engine an own window.
func addServiceCmdProposals(b *fakeBackend) {
	info := func(id, kind string, hour int) control.ProposalInfo {
		s := at(30, hour, 0)
		return control.ProposalInfo{ID: id, Kind: kind, State: control.ProposalOpen, Fingerprint: "fp-" + id,
			SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)}
	}
	b.proposals = append(b.proposals, info("p-0030", control.ProposalKindStackBackup, 15),
		info("p-0031", control.ProposalKindNotifyTest, 14), info("p-0032", control.ProposalKindWindowReset, 13))
	b.proposals[actionBackupRow].Reason = "before the release"
	b.proposalContents["p-0030"] = `{"stack":"demo"}`
	b.proposalContents["p-0031"] = `{"name":"ops"}`
	b.proposalContents["p-0032"] = `{}`
	b.backups = map[string]control.BackupListResult{"demo": {Stack: "demo", Backups: []control.BackupInfo{{ID: "b1"}, {ID: "b2"}}}}
	b.notify = []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifySMTP, Host: "mail.example.test", Port: 587, To: []string{"ops@example.test"}}}
	b.window = control.WindowResult{Days: []string{"mon", "thu"}, Start: "02:30", Duration: "2h", Zone: "UTC", Origin: control.WindowOriginOwn}
}

func serviceCmdBackend() *fakeBackend {
	b := kindsBackend()
	addServiceCmdProposals(b)
	return b
}

func TestServiceCmdViewsShowTheEffectInPlainWords(t *testing.T) {
	b := serviceCmdBackend()
	m := proposalOpen(t, b, true, actionBackupRow)
	containsFlat(t, m, "stack backup", "stack: demo", "before the release", "Stack demo is stopped", "down while the backup runs",
		"The stack has 2 backups now", "deleted for good", "approve", "reject")
	m = proposalOpen(t, b, true, actionTestRow)
	containsFlat(t, m, "channel test", "channel: ops", "channel ops (smtp)", "mail to ops@example.test through mail.example.test",
		"The message leaves this host")
	m = proposalOpen(t, b, true, actionResetRow)
	containsFlat(t, m, "window reset", "No further content", "mon,thu 02:30 / 2h / UTC", "host window is not touched")
	noProposalChange(t, b)
}

func TestServiceCmdViewNamesNoAddressOfAWebhook(t *testing.T) {
	b := serviceCmdBackend()
	b.notify = []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifyWebhook, BaseURL: "https://secret.example.test/x"}}
	m := proposalOpen(t, b, true, actionTestRow)
	containsFlat(t, m, "the address kept in the credential store, which is not shown here")
	if strings.Contains(flat(m.render()), "secret.example.test") {
		t.Fatalf("an address shows:\n%s", m.render())
	}
}

func TestServiceCmdProposalCannotBeApprovedWhenWhatItNamesIsGone(t *testing.T) {
	for name, tc := range map[string]struct {
		row   int
		gone  func(*fakeBackend)
		shows string
	}{
		"stack": {actionBackupRow, func(b *fakeBackend) {
			b.errs = map[string]error{"backups:demo": control.NewError(control.CodeNoSuchStack, "no such stack")}
		}, "The stack demo does not exist"},
		"channel": {actionTestRow, func(b *fakeBackend) { b.notify = nil }, "The channel does not exist any more"},
		"window": {actionResetRow, func(b *fakeBackend) { b.window.Origin = control.WindowOriginHost },
			"follows the host window already"},
	} {
		t.Run(name, func(t *testing.T) {
			b := serviceCmdBackend()
			tc.gone(b)
			m := proposalOpen(t, b, true, tc.row)
			containsFlat(t, m, tc.shows)
			send(m, "y")
			noProposalChange(t, b)
			if m.modal != nil {
				t.Fatalf("a question opened:\n%s", m.render())
			}
		})
	}
}

func TestServiceCmdApproveRunsTheCommandWithTheFingerprintShown(t *testing.T) {
	for name, tc := range map[string]struct {
		row      int
		id       string
		question string
		reply    string
		done     string
	}{
		"backup": {actionBackupRow, "p-0030", "Approve proposal p-0030 and back up the stack demo now?",
			`{"proposal":"p-0030","stack":"demo","backup":"b3"}`, "The stack demo is backed up"},
		"test": {actionTestRow, "p-0031", "Approve proposal p-0031 and send a test message through the channel ops?",
			`{"proposal":"p-0031","name":"ops","type":"smtp","sent":true}`, "The test message through the channel ops was sent"},
		"reset": {actionResetRow, "p-0032", "Approve proposal p-0032 and remove the own maintenance window?",
			`{"proposal":"p-0032","engine":"system","origin":"host"}`, "The own maintenance window is removed"},
	} {
		for who, root := range map[string]bool{"root": true, "no root": false} {
			t.Run(name+"."+who, func(t *testing.T) {
				b := serviceCmdBackend()
				m, f := sudoProposalOpen(t, i18n.English, b, tc.row, map[string]string{"proposal approve": tc.reply})
				if root {
					m.euid = func() int { return 0 }
				}
				send(m, "y")
				args := approveArgsOf(tc.id)
				says(t, m, tc.question, "reads the proposal and what it acts on again")
				showsCommand(t, m, args)
				if len(f.reqs) != 0 {
					t.Fatalf("sudo ran before the answer: %+v", f.reqs)
				}
				send(m, "y")
				wantCommands(t, m, f, args)
				if got := b.actions(); slices.ContainsFunc(got, func(a string) bool {
					return strings.HasPrefix(a, "proposalapprove") || strings.HasPrefix(a, "proposalresult")
				}) {
					t.Fatalf("the service was called directly: %v", got)
				}
				contains(t, m, tc.done)
			})
		}
	}
}

func TestServiceCmdApproveCancelRunsNothingAndAFailureIsShown(t *testing.T) {
	b := serviceCmdBackend()
	m, f := sudoProposalOpen(t, i18n.English, b, actionBackupRow, nil)
	send(m, "y", "n")
	if len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("requests %+v", f.reqs)
	}
	f.stderr = "qhost: backup-failed: the helper failed\n"
	f.runErr = exitCode(t, "1")
	send(m, "y", "y")
	contains(t, m, "Qatlas Host reported: the helper failed")
}

func TestHostChannelTestProposalAsksForTheCommand(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	b := m.backend.(*fakeBackend)
	info := control.ProposalInfo{ID: "h-0009", Kind: control.ProposalKindHostNotifyTest, State: control.ProposalOpen,
		Fingerprint: "fp-h-0009", SubmitterUID: 1001, SubmitterName: "ana", Submitted: at(30, 15, 0), Expires: at(30, 15, 0).Add(control.ProposalLifetime)}
	b.proposals = append(b.proposals, info)
	raw, _ := json.Marshal(control.ProposalNotifyTest{Name: "ops"})
	b.proposalContents = map[string]string{"h-0009": string(raw)}
	b.notify = []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifySlack}}
	toProposalsPage(t, m, &fakeHostProposals{list: []control.ProposalInfo{info}})
	contains(t, m, "host channel test")
	send(m, "enter")
	containsFlat(t, m, "channel ops (slack)", "The message leaves this host")
	send(m, "y")
	says(t, m, "Approve proposal h-0009 and send a test message through the channel ops?")
	showsCommand(t, m, approveArgsOf("h-0009"))
	if got := b.proposalEngines; len(got) == 0 || got[0] != "show:h-0009@host" {
		t.Fatalf("proposal calls %v", got)
	}
}

func TestGoldenProposalsViewStackBackup(t *testing.T) {
	goldenKindsWith(t, "proposals.view.backup", actionBackupRow, addServiceCmdProposals)
}

func TestGoldenProposalsViewNotifyTest(t *testing.T) {
	goldenKindsWith(t, "proposals.view.test", actionTestRow, addServiceCmdProposals)
}

func TestGoldenProposalsViewWindowReset(t *testing.T) {
	goldenKindsWith(t, "proposals.view.reset", actionResetRow, addServiceCmdProposals)
}
