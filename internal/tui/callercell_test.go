package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestTheInterfaceClaimsATerminalAndNoAgent(t *testing.T) {
	_, ep := startBackendService(t)
	if err := client.Do(requestContext(), ep, client.CallTimeout, control.StatusCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	var res control.DeployLogListResult
	if err := client.Do(requestContext(), ep, client.CallTimeout, control.HostLogListCommand, control.HostLogListArgs{}, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) == 0 {
		t.Fatal("no entry")
	}
	for _, e := range res.Entries {
		if e.Origin != control.OriginTUI || e.Terminal == nil || !*e.Terminal || e.Agent {
			t.Errorf("entry = %+v", e)
		}
	}
}

func TestCallerCellShowsWhatTheClientClaimed(t *testing.T) {
	yes, no := true, false
	for _, lang := range []struct {
		lang i18n.Lang
		want map[string]control.Caller
	}{
		{i18n.English, map[string]control.Caller{
			"-": {}, "terminal": {Terminal: &yes}, "no terminal, agent": {Terminal: &no, Agent: true},
			"ada, no terminal": {SudoUID: 1000, Terminal: &no},
		}},
		{i18n.German, map[string]control.Caller{"kein Terminal, Agent": {Terminal: &no, Agent: true}}},
	} {
		m, _ := systemModel(t, lang.lang, wideWidth, 40)
		for want, c := range lang.want {
			if got := m.callerCell(c, nil); got != want {
				t.Errorf("%v %+v = %q, want %q", lang.lang, c, got, want)
			}
		}
	}
}

func TestCallerCellLeavesOutTheAccountThatIsTheUserOfTheRow(t *testing.T) {
	yes := true
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	c := control.Caller{SudoUID: 1000, Terminal: &yes}
	same, root := uint32(1000), uint32(0)
	if got := m.callerCell(c, &same); got != "terminal" {
		t.Errorf("same user = %q, want terminal", got)
	}
	if got := m.callerCell(c, &root); got != "ada, terminal" {
		t.Errorf("root = %q, want the account behind sudo", got)
	}
}
