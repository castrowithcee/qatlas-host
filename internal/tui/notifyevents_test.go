package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// The events the channel forms offer are the events of the notifier, in its order: a channel of the host selects
// notifier.HostEvents and nothing else.
func TestChannelEventListsHoldTheEventsOfTheNotifier(t *testing.T) {
	var ids []string
	for _, e := range notifyEvents {
		ids = append(ids, e.id)
	}
	if !slices.Equal(ids, notifier.HostEvents) {
		t.Fatalf("the interface offers %v, the notifier knows %v", ids, notifier.HostEvents)
	}
	for _, id := range ids {
		if hostOnly := !slices.Contains(notifier.AllEvents, id); hostOnly != hostOnlyEvents[id] {
			t.Errorf("%s: host only is %v in the notifier and %v in the interface", id, hostOnly, hostOnlyEvents[id])
		}
	}
}
