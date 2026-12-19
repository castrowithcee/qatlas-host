package stationquery

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const stackTestID = "p-0123456789abcdef"

var restartStack = control.StationStackProposeArgs{Stack: "web", Engine: "rootless:alice", Action: control.StackActionRestart, Reason: "stuck"}

func stackProposalJSON(state, engine string) string {
	return `{"id":"` + stackTestID + `","state":"` + state + `","stack":"web","engine":"` + engine + `","action":"restart","reason":"stuck\u001b[31m",` +
		`"submitted":"2026-01-01T10:00:00Z","expires":"2026-01-15T10:00:00Z","message":"no"}`
}

func TestProposeStackSendsOnceToTheEngineAndReadsTheProposal(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(okAnswer(stackProposalJSON("open", "system"))), keys.Current)
	got, err := ProposeStack(context.Background(), p, keys, restartStack)
	// The engine is the one that was asked, whatever the answer names.
	if err != nil || got.ID != stackTestID || got.Engine != "rootless:alice" || got.State != control.ProposalOpen || strings.ContainsRune(got.Reason, 0x1b) || got.Message != "" {
		t.Fatalf("propose = %+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.stack.propose","args":{"stack":"web","engine":"rootless:alice","action":"restart","reason":"stuck"}}` || lines(host) != 0 {
		t.Fatalf("sent %q and %d more", line, lines(host))
	}
}

func TestAnUnclearAnswerToAStackProposalIsUnclear(t *testing.T) {
	keys := newKeys(t)
	for _, answer := range map[string]string{
		"lost":          "",
		"no json":       "nonsense\n",
		"other stack":   okAnswer(strings.Replace(stackProposalJSON("open", "system"), `"stack":"web"`, `"stack":"db"`, 1)),
		"not open":      okAnswer(stackProposalJSON("applied", "system")),
		"no valid id":   okAnswer(strings.Replace(stackProposalJSON("open", "system"), stackTestID, "x-1", 1)),
		"internal":      refusal(control.CodeInternal, "x"),
		"unavailable":   refusal("unavailable", "x"),
		"other action":  okAnswer(strings.Replace(stackProposalJSON("open", "system"), `"restart"`, `"deploy"`, 1)),
		"unknown state": okAnswer(stackProposalJSON("done", "system")),
	} {
		_, p := proposeFixture(t, []byte(answer), keys.Current)
		_, err := ProposeStack(context.Background(), p, keys, restartStack)
		wantReason(t, err, ReasonUnclear)
	}
}

// A host of an earlier release refuses the question before anything is stored, which is not unclear.
func TestAnOlderHostTakesNoProposalForAStack(t *testing.T) {
	keys := newKeys(t)
	for _, code := range []string{control.CodeNotAllowed, control.CodeBadRequest, control.CodeVersion} {
		_, p := proposeFixture(t, []byte(refusal(code, "x")), keys.Current)
		_, err := ProposeStack(context.Background(), p, keys, restartStack)
		wantReason(t, err, ReasonUnsupported)
	}
	_, p := proposeFixture(t, []byte(refusal(control.CodeInvalid, "no update is offered\x1b[31m")), keys.Current)
	_, err := ProposeStack(context.Background(), p, keys, restartStack)
	if e := wantReason(t, err, ReasonRefused); e.Code != control.CodeInvalid || !strings.HasPrefix(e.Message, "no update is offered") || strings.ContainsRune(e.Message, 0x1b) {
		t.Fatalf("refusal = %q, %q", e.Code, e.Message)
	}
}

func TestWithdrawStackNamesTheEngineAndChecksTheAnswer(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(okAnswer(stackProposalJSON("withdrawn", "system"))), keys.Current)
	got, err := WithdrawStack(context.Background(), p, keys, "rootless:alice", stackTestID)
	if err != nil || got.State != control.ProposalWithdrawn || got.Engine != "rootless:alice" {
		t.Fatalf("withdraw = %+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.stack.withdraw","args":{"engine":"rootless:alice","id":"`+stackTestID+`"}}` {
		t.Fatalf("sent %q", line)
	}
	_, p = proposeFixture(t, []byte(okAnswer(stackProposalJSON("open", "system"))), keys.Current)
	_, err = WithdrawStack(context.Background(), p, keys, "system", stackTestID)
	wantReason(t, err, ReasonUnclear)
}

func TestStackProposalsAreCheckedPerEntryAndByEngine(t *testing.T) {
	keys := newKeys(t)
	entry := func(id, engine string) string {
		return strings.Replace(stackProposalJSON("open", engine), stackTestID, id, 1)
	}
	list := `{"proposals":[` + strings.Join([]string{entry("p-0123456789abcdef", "system"), entry("p-0123456789abcdef", "system"), entry("p-0123456789abcdef", "rootless:bob"),
		entry("p-1123456789abcdef", "/srv"), entry("h-1123456789abcdef", "system"), entry("p-2123456789abcdef", "rootless:alice")}, ",") + `],"unanswered":true}`
	_, p := proposeFixture(t, []byte(okAnswer(list)), keys.Current)
	got, err := StackProposals(context.Background(), p, keys)
	if err != nil || !got.Unanswered || len(got.Proposals) != 3 {
		t.Fatalf("list = %+v, %v", got, err)
	}
	_, p = proposeFixture(t, []byte(refusal(control.CodeNotAllowed, "x")), keys.Current)
	_, err = StackProposals(context.Background(), p, keys)
	wantReason(t, err, ReasonUnsupported)
}
