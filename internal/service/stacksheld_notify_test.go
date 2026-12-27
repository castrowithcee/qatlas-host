package service_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

func TestStacksHeldBackAreReportedOncePerIncident(t *testing.T) {
	rcv := newReceiver(t)
	h := realGitService(t, withDocker(&fakeDocker{}), withNotify(rcv))
	addWebhook(t, h, "ops", rcv.url("/ok"), "stacks-held")
	h.setLimits(20, 2)
	dir := localRepo(t, stackFiles("a"))
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	h.commitStacks(dir, "x", "y", "z")
	h.setLimits(20, 2) // wakes the poll
	h.awaitHeld(3)
	rcv.await(t, "/ok/", 1)
	// A further poll and one after a restart of the service belong to the same incident.
	h.commitStacks(dir, "w")
	h.setLimits(20, 2)
	h.awaitHeld(4)
	h.stop()
	h.run(nil, func(c *service.Config) { c.Git = nil }, withDocker(&fakeDocker{}), withNotify(rcv))
	h.commitStacks(dir, "v")
	h.setLimits(20, 2)
	h.awaitHeld(5)
	h.stop()
	got := rcv.seen("/ok/")
	if len(got) != 1 || got[0].Event != control.NotifyEventStacksHeld {
		t.Fatalf("events = %v", rcv.events("/ok/"))
	}
	for _, want := range []string{`"count":3`, `"name":"max-new"`, `"max":2`, dir} {
		if !strings.Contains(string(got[0].Body), want) {
			t.Errorf("body has no %s: %s", want, got[0].Body)
		}
	}
}
