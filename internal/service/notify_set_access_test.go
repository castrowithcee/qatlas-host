package service

import (
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Changing a channel needs root like adding one, and a grant does not cover it.
func TestNotifySetIsAChangeOfTheDeployService(t *testing.T) {
	var seen atomic.Pointer[control.Registry]
	runService(t, Config{Version: "x", PeerCheck: allowAll, registryHook: seen.Store})
	c, ok := seen.Load().Lookup(control.NotifySetCommand)
	if !ok || c.Class != control.ClassChange || c.Scope != control.ScopeDeploy {
		t.Fatalf("notify.set = %+v, %v", c, ok)
	}
}
