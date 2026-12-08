package hostchange

// ActionHostReboot restarts the host. It takes no argument.
const ActionHostReboot = "host.reboot"

// rebootDelayMinutes is the time between the command and the restart. The runner writes the journal entry and
// the audit entry only after the commands have run, so the restart may not be immediate: a restart that comes
// first would lose the record that it happened. shutdown schedules it in the init system, which keeps the
// schedule through the end of this process, warns the people who are logged in, and lets root cancel it with
// "shutdown -c". One minute is the least it takes; writing both records takes well under a second.
const rebootDelayMinutes = "+1"

const rebootNotReversible = "a restart cannot be undone: the run of every service and program before it is gone"

func registerRebootAction(r *Registry) error {
	return r.Register(Definition{ID: ActionHostReboot, Plan: planHostReboot})
}

func planHostReboot(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no argument", ActionHostReboot)
	}
	return Plan{
		Sentence: "Restart the host in one minute. Every service and every stack stops while it restarts, and " +
			"people who are logged in are warned. The change is recorded before the restart starts. " +
			"As root, 'shutdown -c' cancels the restart within that minute.",
		Commands: []Command{{Argv: []string{"shutdown", "-r", rebootDelayMinutes, "qhost: the host restarts to finish updates"}}},
		// The journal entry exists before the command runs, as for every action; no state of the host is restored
		// afterwards, so the plan captures none.
		NotReversible: rebootNotReversible,
	}, nil
}
