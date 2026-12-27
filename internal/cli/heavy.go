package cli

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

// heavyPlaces maps a kind of heavy task to its place in the schedule.
var heavyPlaces = map[heavy.Kind]string{
	heavy.Window: schedule.PlaceDeployment, heavy.Backup: schedule.PlaceBackup, heavy.HostUpdate: schedule.PlaceHostUpdates,
}

// heavyHolder is what 'heavy hold' needs from the host; tests replace the parts.
type heavyHolder struct {
	line heavy.Line
	// slotEnd returns the deadline of a task of kind started at now.
	slotEnd func(kind heavy.Kind, now time.Time) (time.Time, error)
	// ready tells the service manager that the unit is up; it must not fail the command.
	ready func() error
	log   *slog.Logger
}

// hold takes the turn of kind and says ready when it has it or the wait ended, whichever is first; it keeps the
// turn until ctx ends, then gives it back. A zero until means the end of the slot of the kind.
func (h heavyHolder) hold(ctx context.Context, kind heavy.Kind, until time.Time) error {
	now := time.Now()
	if until.IsZero() {
		var err error
		if until, err = h.slotEnd(kind, now); err != nil {
			// Anyone may hold the line, so a task never waits unbounded: without a slot it does not wait.
			h.log.Warn("the end of the slot is unknown, so the task does not wait", "error", err)
			until = now
		}
	}
	var holder heavy.Kind
	turn, err := h.line.Take(ctx, kind, until, func(k heavy.Kind) { holder = k })
	if err != nil {
		return err
	}
	defer turn.Release()
	if kind.Strict() && turn.Late && holder != heavy.Unknown {
		return fmt.Errorf("%s still runs, so %s does not start", holder.Text(), kind.Text())
	}
	if note := turn.Note(); note != "" {
		h.log.Warn(note)
	}
	if err := h.ready(); err != nil {
		h.log.Warn("the service manager was not told that the turn is taken", "error", err)
	}
	<-ctx.Done()
	return nil
}

// notifyReady sends READY=1 to the socket of the service manager; without one it does nothing.
func notifyReady() error {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return nil
	}
	if path[0] == '@' { // abstract socket
		path = "\x00" + path[1:]
	}
	c, err := net.Dial("unixgram", path)
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Write([]byte("READY=1"))
	return err
}

// scheduleSlotEnd reads the schedule and returns the end of the slot of kind.
func scheduleSlotEnd(kind heavy.Kind, now time.Time) (time.Time, error) {
	s, _, err := schedule.Read(schedulePaths())
	if err != nil {
		return time.Time{}, err
	}
	return s.SlotEnd(heavyPlaces[kind], now)
}

func newHeavyCommand() *cobra.Command {
	var untilText string
	hold := &cobra.Command{
		Use:   "hold <kind> [--until <time>]",
		Short: "Hold the turn of a heavy task until the command ends",
		Long: "hold is what the unit qhost-heavy-turn@<kind>.service starts, as the user qhost. It takes the host's turn for\n" +
			"heavy tasks of the kind (window, backup or host-update; backup-check is a turn of its own with the kind backup, and\n" +
			"qhost-program-check and qhost-file-check are those of the daily checks of the files), so a service of the system that wants and follows\n" +
			"the unit starts only when no other heavy task runs. It tells systemd that it is ready as soon as it has the\n" +
			"turn or the deadline has come, whichever is first, and holds the turn until it receives SIGTERM or SIGINT,\n" +
			"then gives it back and ends with exit code 0. The deadline is --until, a time such as 2030-01-02T04:00:00Z;\n" +
			"without it the end of the slot of the kind in the schedule of the host, or at once where that is unknown. The\n" +
			"turns qhost-program-check and qhost-file-check fail instead when another heavy task still runs at the deadline.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			kind, ok := heavy.ParseKind(args[0])
			var until time.Time
			switch args[0] {
			case ownunits.BackupCheckTurn:
				kind, ok, until = heavy.Backup, true, time.Now().Add(heavy.BackupCheckWait)
			case ownunits.ProgramCheck:
				kind, ok, until = heavy.ProgramCheck, true, time.Now().Add(heavy.ProgramCheckWait)
			case ownunits.FileCheck:
				kind, ok, until = heavy.FileCheck, true, time.Now().Add(heavy.ProgramCheckWait)
			}
			if !ok {
				return usageFailure(fmt.Sprintf("unknown kind %q: use window, backup, backup-check, host-update, qhost-program-check or qhost-file-check", args[0]), "Name one of these kinds.")
			}
			if untilText != "" {
				var err error
				if until, err = time.Parse(time.RFC3339, untilText); err != nil {
					return usageFailure("--until is not a time such as 2030-01-02T04:00:00Z", "Give the deadline in RFC 3339 form, or leave --until out.")
				}
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			h := heavyHolder{line: heavy.Line{}, slotEnd: scheduleSlotEnd, ready: notifyReady,
				log: slog.New(slog.NewTextHandler(c.ErrOrStderr(), nil)).With("pid", os.Getpid())}
			return h.hold(ctx, kind, until)
		},
	}
	// The unit starts hold, so nobody needs it in a listing.
	hold.Hidden = true
	hold.Flags().StringVar(&untilText, "until", "", "deadline of the wait, in RFC 3339 form (default: the end of the slot)")
	group := &cobra.Command{
		Use:    "heavy",
		Short:  "Take part in the line of heavy tasks of the host",
		Long:   "The line orders the heavy tasks of the host one after another. Only the unit of the system starts these commands.",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(hold)
	return group
}
