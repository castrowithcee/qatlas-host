package service

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestEntryCarriesSudoAccountTerminalAndAgentOfTheClient(t *testing.T) {
	t.Setenv("SUDO_UID", "1000")
	e := startAudited(t)
	e.uid.Store(0)
	for _, c := range []struct{ terminal, agent bool }{{false, true}, {true, false}} {
		ctx := client.WithCaller(client.WithOrigin(context.Background(), control.OriginCLI), c.terminal, c.agent)
		if err := client.Do(ctx, e.ep, client.CallTimeout, control.StatusCommand, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.as(0, control.OriginCLI, control.StatusCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	got := e.entries(t, control.HostLogListArgs{}).Entries
	// Newest first: no claims, then the terminal, then the agent without one.
	if c := got[1].Caller; c.SudoUID != 1000 || c.Terminal == nil || !*c.Terminal || c.Agent {
		t.Errorf("terminal entry = %+v", c)
	}
	if c := got[2].Caller; c.SudoUID != 1000 || c.Terminal == nil || *c.Terminal || !c.Agent {
		t.Errorf("agent entry = %+v", c)
	}
	if c := got[0].Caller; c.SudoUID != 0 || c.Terminal != nil || c.Agent {
		t.Errorf("entry without claims = %+v", c)
	}
}
