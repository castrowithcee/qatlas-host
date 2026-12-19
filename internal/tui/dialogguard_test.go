package tui

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// holdYes presses y as a held key repeats it, without the pause that send makes.
func holdYes(m *Model, times int) {
	for range times {
		now := m.now()
		m.now = func() time.Time { return now.Add(500 * time.Millisecond) }
		_, cmd := m.Update(keyMsg("y"))
		drain(m, cmd)
	}
}

// approvalOpener opens a proposal and returns the check whether it was approved.
type approvalOpener func(t *testing.T) (*Model, func() bool)

// approvalsOfEveryKind are the proposals whose approval asks one question, by their kind.
func approvalsOfEveryKind() map[string]approvalOpener {
	asRoot := func(b *fakeBackend, row int) approvalOpener {
		return func(t *testing.T) (*Model, func() bool) {
			m := proposalOpen(t, b, true, row)
			return m, func() bool { return len(b.proposalApproves) > 0 }
		}
	}
	overSudo := func(b *fakeBackend, row int) approvalOpener {
		return func(t *testing.T) (*Model, func() bool) {
			m, f := sudoProposalOpen(t, i18n.English, b, row, nil)
			return m, func() bool { return len(f.reqs) > 0 }
		}
	}
	onHost := func(free bool) approvalOpener {
		return func(t *testing.T) (*Model, func() bool) {
			m, f := systemModel(t, i18n.English, wideWidth, 40)
			if free {
				toFreeProposal(t, m, demoFreeProposals(t, true))
			} else {
				toProposalsPage(t, m, demoHostProposals(t))
			}
			return m, func() bool { return len(f.reqs) > 0 }
		}
	}
	clean := kindsBackend()
	addCleanProposal(control.ProposalKindStorageClean)(clean)
	return map[string]approvalOpener{
		"source-add":        asRoot(approveBackend(), 0),
		"stack-settings":    asRoot(kindsBackend(), kindSettingsRow),
		"window":            asRoot(kindsBackend(), kindWindowRow),
		"stack-hold":        asRoot(stackHoldBackend(), stackHoldPauseRow),
		"stack-action":      asRoot(stackActionBackend(), stackActionFirstRow),
		"settings sudo":     overSudo(kindsBackend(), kindSettingsRow),
		"grant":             overSudo(grantBackend(grantContent(control.GrantActionUpdateCheck, "", grantReason)), grantRow),
		"source-move":       overSudo(moveProposalBackend(), moveProposalWebRow),
		"source-changes":    overSudo(sourceBackend(control.SourceChangesCommit, commitA), 0),
		"update-version":    overSudo(updVersionBackend(updVersionContent("2.1.0", commitA)), updVersionRow),
		"stack-promote":     overSudo(stackKindBackend(), stackKindFirstRow),
		"stack-datadir":     overSudo(stackKindBackend(), stackKindFirstRow+1),
		"stack-backup":      overSudo(serviceCmdBackend(), actionBackupRow),
		"notify-test":       overSudo(serviceCmdBackend(), actionTestRow),
		"window-reset":      overSudo(serviceCmdBackend(), actionResetRow),
		"storage-clean":     overSudo(clean, cleanRow),
		"notify-remove":     overSudo(removeBackend(), removeChannelRow),
		"grant-remove":      overSudo(removeBackend(), removeGrantRow),
		"credential-delete": overSudo(removeBackend(), removeCredentialRow),
		"host-change":       onHost(false),
		"command":           onHost(true),
	}
}

// Neither a double tap nor a held y approves a proposal of any kind, y after a pause does.
func TestApprovingTakesYOnlyAfterAPause(t *testing.T) {
	for name, open := range approvalsOfEveryKind() {
		t.Run(name, func(t *testing.T) {
			m, approved := open(t)
			holdYes(m, 4)
			if m.modal == nil || approved() {
				t.Fatalf("a held y answered the question, or asked none:\n%s", m.render())
			}
			pause(m)
			_, cmd := m.Update(keyMsg("y"))
			drain(m, cmd)
			if !approved() {
				t.Fatalf("y after a pause approved nothing:\n%s", m.render())
			}
		})
	}
}

// The return asks for the data first, and the channel for its secrets: there a second y answers nothing either.
func TestASecondYDecidesNothingBeforeTheQuestion(t *testing.T) {
	for name, tt := range map[string]struct {
		b   *fakeBackend
		row int
	}{"rollback": {rollbackBackend(), rollbackRow}, "notify-channel": {channelBackend(), channelHookRow}} {
		t.Run(name, func(t *testing.T) {
			m := proposalOpen(t, tt.b, true, tt.row)
			holdYes(m, 4)
			if len(tt.b.proposalApproves) != 0 || m.modal == nil && m.set.form == nil {
				t.Fatalf("a held y approved, or opened nothing:\n%s", m.render())
			}
		})
	}
}

// y opens the form of the reason for an acceptance, so a double y only types.
func TestADoubleYAcceptsNoFinding(t *testing.T) {
	m, f, _ := assessModel(t, i18n.English, 0, asRootJSON, asRootJSON)
	reads := len(f.reqs)
	holdYes(m, 4)
	if m.set.form == nil || m.modal != nil || len(f.reqs) != reads {
		t.Fatalf("a held y left the form of the reason:\n%s", m.render())
	}
}

// Every other answer of a guarded question acts at once.
func TestAGuardedQuestionTakesOtherAnswersAtOnce(t *testing.T) {
	for _, key := range []string{"n", "esc", "enter"} {
		m := proposalOpen(t, kindsBackend(), true, kindSettingsRow)
		holdYes(m, 1)
		if m.modal == nil {
			t.Fatal("no question")
		}
		if press(m, key); m.modal != nil {
			t.Errorf("%s did not close the question", key)
		}
	}
}
