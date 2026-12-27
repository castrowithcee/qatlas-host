package service

import (
	"log/slog"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// MonitorEvent is one transition of the container monitor: a stack's containers failed, run again, or its
// repair was halted. Exactly one failed event is sent per failure and one recovered event when it ends; a
// halted event is sent once per halt. A stop outside qhost is one notice, see Outside. A stack that stops passing its HTTP check is a failure of kind
// engine.FailureNotReady, one that passes it again its recovery; neither is a container failure.
type MonitorEvent struct {
	Stack string
	// Kind is the engine.Failure* kind of the failure; for a recovery, the kind it had.
	Kind string
	// Container is the name of the container (the Compose service for a missing one); may be empty.
	Container string
	Recovered bool
	// Restarted is set on a recovery that followed a repair attempt.
	Restarted bool
	// RepairHalted is set on a failure and on a recovery while the repair of the stack is halted: qhost makes no
	// restart, and a person was told so.
	RepairHalted bool
	// Halted is set when the repair attempts did not end the failure; Attempts is how many were made.
	Halted   bool
	Attempts int
	// Cause is notifier.CauseOOM on a failure whose container was killed for lack of memory, the kind of
	// resourcecheck on one with a resource at its limit, and
	// notifier.CauseBackupMissing on a halt because the update under observation could not be rolled back; Error
	// then says why.
	Cause, Error string
	// Finding is what Docker said about the container of a failure, with redacted text; nil when it was not read.
	Finding *engine.ContainerFinding
	// Since is when the failure was first observed; Time is when this transition was found.
	Since, Time time.Time
	// During is work of another stack that ran, or ended within one reading, when the event was found.
	During During
	// Outside is set on the notice of kind engine.StoppedOutside, which is neither a failure nor a recovery: the mark of
	// the stack after it. Stopped are the containers it is about; Container is the name of the only one, else empty.
	Outside *engine.OutsideStop
	Stopped []engine.OutsideContainer
}

func logMonitorEvent(log *slog.Logger, ev MonitorEvent) {
	if ev.Outside != nil {
		log.Info("containers stopped outside qhost", "stack", ev.Stack, "whole", ev.Outside.Whole, "containers", len(ev.Stopped),
			"container", ev.Container, "since", ev.Since.UTC().Format(time.RFC3339))
		return
	}
	if ev.Kind == engine.FailureNotReady {
		since := ev.Since.UTC().Format(time.RFC3339)
		switch {
		case ev.Recovered:
			log.Info("stack ready again", "stack", ev.Stack, "not_ready_since", since)
		case ev.Halted:
			log.Warn("stack not ready at the end of its observation time and not rolled back; repair halted until resume",
				"stack", ev.Stack, "since", since, "cause", ev.Cause, "error", ev.Error)
		default:
			log.Warn("stack not ready", "stack", ev.Stack)
		}
		return
	}
	if ev.Recovered {
		log.Info("container failure recovered", "stack", ev.Stack, "kind", ev.Kind, "container", ev.Container,
			"since", ev.Since.UTC().Format(time.RFC3339), "restarted", ev.Restarted)
		return
	}
	if ev.Halted {
		log.Warn("container failure not repaired; repair halted until resume", "stack", ev.Stack, "kind", ev.Kind,
			"container", ev.Container, "attempts", ev.Attempts, "cause", ev.Cause, "error", ev.Error)
		return
	}
	log.Warn("container failure", append([]any{"stack", ev.Stack, "kind", ev.Kind, "container", ev.Container,
		"cause", ev.Cause}, findingAttrs(ev.Finding)...)...)
}
