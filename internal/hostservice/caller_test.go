package hostservice

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// doAs sends command with the caller claims of a client that has a terminal or not and runs as an agent or not.
func (e env) doAs(terminal, agent bool, command string, args any) error {
	ctx := client.WithCaller(context.Background(), terminal, agent)
	return client.Do(ctx, e.endpoint, 5*time.Second, command, args, nil)
}

func TestHostChangeEntryCarriesSudoAccountTerminalAndAgent(t *testing.T) {
	t.Setenv("SUDO_UID", "1000")
	e := start(t, 0)
	args := control.HostRecordArgs{Action: "demo.set", Result: control.HostResultApplied, SudoUID: 1000, JournalID: testJournalID}
	if err := e.doAs(false, true, control.HostRecordCommand, args); err != nil {
		t.Fatal(err)
	}
	en := e.entries(t)[0].Entry
	if en.SudoUID != 1000 || en.Terminal == nil || *en.Terminal || !en.Agent {
		t.Fatalf("entry = %+v", en)
	}
	if err := e.doAs(true, false, control.HostRecordCommand, args); err != nil {
		t.Fatal(err)
	}
	en = e.entries(t)[0].Entry
	if en.Terminal == nil || !*en.Terminal || en.Agent {
		t.Fatalf("entry = %+v", en)
	}
	var out control.HostLogListResult
	if err := e.do(control.HostLogListCommand, control.HostLogListArgs{Action: auditlog.OperationHostChange}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.Entries[0]; got.SudoUID != 1000 || got.Terminal == nil || !*got.Terminal {
		t.Fatalf("log.list = %+v", got)
	}
}

func TestARequestWithoutCallerLeavesTheClaimsOut(t *testing.T) {
	e := start(t, 0)
	if err := e.status(); err != nil {
		t.Fatal(err)
	}
	en := e.entries(t)[0].Entry
	if en.SudoUID != 0 || en.Terminal != nil || en.Agent {
		t.Fatalf("entry = %+v", en)
	}
}

func TestALocalChangeLeavesAnEntryOfAKnownFunctionOnly(t *testing.T) {
	t.Setenv("SUDO_UID", "1000")
	e := start(t, 0)
	if err := e.doAs(false, false, control.HostLocalCommand, control.HostLocalArgs{Action: control.LocalHookAdd, Result: control.HostResultApplied}); err != nil {
		t.Fatal(err)
	}
	en := e.entries(t)[0].Entry
	if en.Action != auditlog.OperationHostLocal || en.LocalAction != control.LocalHookAdd || en.SudoUID != 1000 || en.Result != auditlog.ResultSuccess {
		t.Fatalf("entry = %+v", en)
	}
	if err := e.do(control.HostLocalCommand, control.HostLocalArgs{Action: control.LocalHookRemove, Result: control.HostResultFailed}, nil); err != nil {
		t.Fatal(err)
	}
	if en = e.entries(t)[0].Entry; en.Result != auditlog.ResultFailure || en.ErrorCode != "change-failed" {
		t.Fatalf("failed entry = %+v", en)
	}
	for _, a := range []control.HostLocalArgs{
		{Action: "rm -rf /", Result: control.HostResultApplied},
		{Action: control.LocalHookAdd, Result: "other"},
	} {
		wantCode(t, e.do(control.HostLocalCommand, a, nil), control.CodeBadRequest)
	}
	// The two refusals are entries too, but name no local action.
	var out control.HostLogListResult
	if err := e.do(control.HostLogListCommand, control.HostLogListArgs{Action: auditlog.OperationHostLocal}, &out); err != nil || len(out.Entries) != 4 {
		t.Fatalf("log.list = %+v, %v", out, err)
	}
	if out.Entries[0].Local != "" || out.Entries[1].Local != "" || out.Entries[3].Local != control.LocalHookAdd {
		t.Fatalf("log.list = %+v", out)
	}
}

func TestALocalChangeNamesTheAccountBehindSudoAsItsUser(t *testing.T) {
	t.Setenv("SUDO_UID", "1000")
	e := start(t, 0)
	if err := e.doAs(false, false, control.HostLocalCommand, control.HostLocalArgs{Action: control.LocalHookAdd, Result: control.HostResultApplied}); err != nil {
		t.Fatal(err)
	}
	if en := e.entries(t)[0].Entry; en.ClientUID == nil || *en.ClientUID != 1000 {
		t.Fatalf("entry = %+v", en)
	}
}

func TestALocalChangeNeedsRoot(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.HostLocalCommand, control.HostLocalArgs{Action: control.LocalHookAdd, Result: control.HostResultApplied}, nil), control.CodeNotRoot)
}
