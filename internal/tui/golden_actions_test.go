package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"

	"testing"
)

func TestGoldenUpdateConfirmation(t *testing.T) {
	goldenScreens(t, "update.confirm", detailRows, demoBackend, "u")
}

func TestGoldenPinConfirmation(t *testing.T) {
	goldenScreens(t, "pin.confirm", 20, demoBackend, "y")
}

func TestGoldenPinConfirmationInASmallTerminal(t *testing.T) {
	goldenScreens(t, "pin.confirm.small", goldenRows, demoBackend, "y")
}

func TestGoldenTickedStacks(t *testing.T) {
	goldenScreens(t, "stacks.ticked", goldenRows, demoBackend, "space", "down", "down", "down", "down", "down", "space", "up")
}

func TestGoldenMultiActionSummary(t *testing.T) {
	goldenScreens(t, "pin.summary", 24, func() *fakeBackend {
		b := demoBackend()
		b.errs["pin:mail-relay"] = control.NewError(control.CodeLocalChanges, "the stack has local changes")
		return b
	}, "space", "down", "space", "end", "space", "y", "y")
}

// stoppedBackend is the demo host with mail-relay stopped through qhost.
func stoppedBackend() *fakeBackend {
	b := demoBackend()
	b.status.Engine.Stacks[1].Stopped = &control.HoldInfo{Since: at(29, 16, 40)}
	return b
}

func TestGoldenStopConfirmation(t *testing.T) {
	goldenScreens(t, "stop.confirm", 20, stoppedBackend, "S")
}

func TestGoldenStartConfirmation(t *testing.T) {
	goldenScreens(t, "start.confirm", 20, stoppedBackend, "down", "s")
}

func TestGoldenRestartConfirmation(t *testing.T) {
	goldenScreens(t, "restart.confirm", 20, stoppedBackend, "ctrl+r")
}

func TestGoldenStoppedStack(t *testing.T) {
	goldenScreens(t, "stacks.stopped", goldenRows, stoppedBackend)
}

func TestGoldenStoppedStackDetail(t *testing.T) {
	goldenScreens(t, "detail.stopped", detailRows, stoppedBackend, "down", "enter")
}

func TestGoldenStopSummaryEndsAtTheFirstFailure(t *testing.T) {
	goldenScreens(t, "stop.summary", 24, func() *fakeBackend {
		b := demoBackend()
		b.errs["stop:mail-relay"] = control.NewError(control.CodeStackAction, "compose stop failed")
		return b
	}, "space", "down", "space", "end", "space", "S", "y")
}

// failedContainerBackend is the demo host with a container of mail-relay failed.
func failedContainerBackend() *fakeBackend {
	b := demoBackend()
	b.status.Engine.Stacks[1].Failure = &control.FailureInfo{Kind: "unhealthy", Container: "mail-relay-relay-1", Since: at(30, 11, 5)}
	b.status.Engine.Stacks[1].Findings = []control.FindingInfo{{Kind: "container-failed", Detail: "since 2026-10-30T11:05:00Z: unhealthy mail-relay-relay-1"}}
	return b
}

func TestGoldenContainerFailedStack(t *testing.T) {
	goldenScreens(t, "stacks.containerfailed", goldenRows, failedContainerBackend)
}

func TestGoldenContainerFailedStackDetail(t *testing.T) {
	goldenScreens(t, "detail.containerfailed", detailRows, failedContainerBackend, "down", "enter")
}

// outsideBackend is the demo host with mail-relay stopped outside qhost as a whole.
func outsideBackend() *fakeBackend {
	b := demoBackend()
	b.status.Engine.Stacks[1].StoppedOutside = &control.OutsideStopInfo{Since: at(29, 16, 40), Whole: true,
		Containers: []control.OutsideContainerInfo{{Service: "relay", Name: "mail-relay-relay-1", Since: at(29, 16, 40)},
			{Service: "spool", Removed: true, Since: at(29, 16, 40)}}}
	return b
}

func TestGoldenStackStoppedOutside(t *testing.T) {
	goldenScreens(t, "stacks.outside", goldenRows, outsideBackend)
}

func TestGoldenStackStoppedOutsideDetail(t *testing.T) {
	goldenScreens(t, "detail.outside", detailRows, outsideBackend, "down", "enter")
}

func TestGoldenOverviewStoppedOutside(t *testing.T) {
	goldenOverviewScreens(t, "overview.outside", func(m *Model) {
		m.snap.status.Engine.Stacks[1].StoppedOutside = outsideBackend().status.Engine.Stacks[1].StoppedOutside
	})
}
