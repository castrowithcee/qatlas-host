package control

// The events of a run that started the stack without seeing it ready, and of the stack becoming ready.
const (
	NotifyEventNotReady = "not-ready"
	NotifyEventReady    = "ready"
	// NotifyEventCheckFailed is a stack whose registry check failed until the end of the maintenance window.
	NotifyEventCheckFailed = "check-failed"
)
