package notifier

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

// Event is one thing to report. Type is one of the Event constants; Error is already redacted.
type Event struct {
	Type  string
	Stack string
	// Instance names the rootless engine the event came from, empty for the event of the engine the sender runs
	// on. The sender sets it from where it got the event, never from the event's content.
	Instance string
	// Subject names what the event is about when that is not its stack or container (see subjectOf). A
	// collection settles events by it and shows it.
	Subject Subject
	Run     string
	Commit  string
	Error   string
	// SkippedInRow, for EventCheckFailed, is the number of maintenance windows in a row, this one included, that
	// skipped the stack.
	SkippedInRow int
	// Items are the variables with a new version, for EventUpdateAvailable.
	Items []Item
	// Patches are the services with a patch, for EventPatchAvailable.
	Patches []PatchItem
	// Action, Sentence and JournalID name the change of the host for EventChangeTakenBack: the action, the sentence
	// of the change that was taken back and its journal ID. Time is when the take-back ended.
	Action, Sentence, JournalID string
	// Station is the control station of EventStationAction. Action, Unit and JournalID name what it ran and Time is when
	// that ended.
	Station string
	// Packages are the packages that ask for the restart, for EventRebootRequired, when the system names them.
	Packages []string
	// Unit is the system service of EventServiceFailed, EventServiceRecovered and, when the kernel names it,
	// EventOOMKilled; Program is the process the kernel ended, for EventOOMKilled. Since is when a service failed,
	// zero when systemd does not tell, and the time of the kill for EventOOMKilled.
	Unit, Program string
	// Resource is the kind of a resource event (the Resource constants) and Mount the file system of a disk, inodes
	// or forecast. Value and Threshold are percent, a multiple of the cores for the load, or days for a forecast;
	// Hold is the time the value must stay beyond a threshold. For a resolved event Since is when the situation began.
	Resource, Mount  string
	Value, Threshold float64
	Hold             time.Duration
	// User, Address, Detail and Count describe a security event: the account and the client address of a login, the
	// key fingerprint or the protocol and port, and the failed attempts of EventLoginFailures.
	User, Address, Detail string
	// Proposals is how many proposals of countermeasures wait for an EventBreakInSuspicion; NoBlockingTool says that no
	// tool is there to block its address.
	Proposals      int
	NoBlockingTool bool
	// Reacting says that qhost now answers an EventBreakInSuspicion by itself, and Reaction, for EventBreakInReaction, how
	// that went.
	Reacting bool
	Reaction *ReactionInfo
	// Urgent sends the event at once, also to a channel that would collect its type.
	Urgent bool
	Count  int
	// Limit describes the container of EventResourceLimitNear, whose name is Container and whose resource is Resource.
	Limit *LimitInfo
	// Recurring describes the failures of the container of EventRecurringFailure, whose name is Container.
	Recurring *RecurringInfo
	// Proposal describes the proposal of EventProposalSubmitted; its stack is Stack.
	Proposal *ProposalInfo
	// Backup describes the run of EventBackupFailed and EventBackupDone; its error text is Error.
	Backup *BackupInfo
	// Kind, Container and Since describe a container failure, for EventContainerFailed, EventRecovered and
	// EventRecoveryFailed; on a recovery Kind is the kind of the ended failure. Time is when the transition was
	// found.
	Kind, Container string
	Since, Time     time.Time
	// Held describes the stacks of EventStacksHeld; it has no stack of its own.
	Held *HeldNotice
	// Stopped are the containers of EventStoppedOutside, or the services of unknown ones; WholeStack says nothing of the
	// stack is left running.
	Stopped    []string
	WholeStack bool
	// Restarted is set on a recovery that followed a restart by the repair.
	Restarted bool
	// Attempts is how many restarts did not help, for EventRecoveryFailed.
	Attempts int
	// Cause is one of the Cause constants or empty.
	Cause string
	// Issue is the finding of EventSecurityAlert and EventSecurityFinding, Report the report of EventSecurityReport.
	// Time is when the finding was found.
	Issue  *SecurityFinding
	Report *SecurityReport
	// Findings are the containers that were not ready before a rollback, for EventRolledBack and
	// EventRollbackFailed; FindingsMore counts those left out of the list.
	Findings     []Finding
	FindingsMore int
	// DuringStack and DuringRun, or DuringAction for work that is no run, name the work of another stack that
	// went on when the monitor found the event.
	DuringStack, DuringRun, DuringAction string
	// DisplayName is the display name of the host and HostName its system host name, both set by the Dispatcher
	// at sending time. Without a name a message is as it is without these fields.
	DisplayName, HostName string
	// SendLogs is set by the Dispatcher for a channel that turned log lines on; without it the lines of the
	// findings are never part of a message.
	SendLogs bool
	// Delivered, if set, is told once every channel had its try at the event whether one of them delivered it.
	// It runs in a goroutine of the Dispatcher and must return quickly without calling it.
	Delivered func(delivered bool)
}

// Item is one image variable with an available version.
type Item struct {
	Variable  string `json:"variable"`
	Current   string `json:"current,omitempty"`
	Available string `json:"available"`
	// Next is the first step on the way to Available, empty when that is Available itself.
	Next string `json:"next,omitempty"`
}

// PatchItem is one service whose fixed tag Current has the patch Available on the registry.
type PatchItem struct {
	Service   string `json:"service"`
	Image     string `json:"image"`
	Current   string `json:"current"`
	Available string `json:"available"`
}

// body is the JSON a webhook receives. The field names are stable.
type body struct {
	Event string `json:"event"`
	Stack string `json:"stack,omitempty"`
	// Instance is set on an event from a rootless engine: the user it belongs to.
	Instance string `json:"instance,omitempty"`
	Run      string `json:"run,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Error    string `json:"error,omitempty"`
	// SkippedInRow is set on check-failed: the windows in a row, this one included, that skipped the stack.
	SkippedInRow int    `json:"skipped_in_row,omitempty"`
	Items        []Item `json:"items,omitempty"`
	// Patches is set on patch-available.
	Patches []PatchItem `json:"patches,omitempty"`
	// Station is set on station-action, with the action, the unit and the journal ID.
	Station string `json:"station,omitempty"`
	// Action, Sentence and JournalID are set on change-taken-back.
	Action    string `json:"action,omitempty"`
	Sentence  string `json:"sentence,omitempty"`
	JournalID string `json:"journal_id,omitempty"`
	// Packages is set on reboot-required.
	Packages []string `json:"packages,omitempty"`
	// Unit and Program are set on oom-killed, service-failed and service-recovered.
	Unit    string `json:"unit,omitempty"`
	Program string `json:"program,omitempty"`
	// Resource, Mount, Value, Threshold and HoldSeconds are set on the resource events; Value and Threshold are
	// percent, a multiple of the cores for the load or days for the forecast.
	Resource    string   `json:"resource,omitempty"`
	Mount       string   `json:"mount,omitempty"`
	Value       *float64 `json:"value,omitempty"`
	Threshold   *float64 `json:"threshold,omitempty"`
	HoldSeconds int64    `json:"hold_seconds,omitempty"`
	// The fields of a security event.
	User    string `json:"user,omitempty"`
	Address string `json:"address,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Count   int    `json:"count,omitempty"`
	// Proposals is set on break-in-suspicion.
	Proposals int `json:"proposals,omitempty"`
	// Reaction is set on break-in-reaction.
	Reaction *ReactionInfo `json:"reaction,omitempty"`
	// Backup is set on backup-failed and backup-done, Limit on resource-limit-near,
	// Recurring on recurring-failure.
	Backup    *BackupInfo    `json:"backup,omitempty"`
	Limit     *LimitInfo     `json:"limit,omitempty"`
	Recurring *RecurringInfo `json:"recurring,omitempty"`
	// Proposal is set on proposal-submitted, with the stack in Stack when the proposal names one.
	Proposal *ProposalInfo `json:"proposal,omitempty"`
	// The fields of a container failure; since and at are RFC 3339 times in UTC.
	Kind      string `json:"kind,omitempty"`
	Container string `json:"container,omitempty"`
	Since     string `json:"since,omitempty"`
	At        string `json:"at,omitempty"`
	Restarted bool   `json:"restarted,omitempty"`
	Attempts  int    `json:"attempts,omitempty"`
	Cause     string `json:"cause,omitempty"`
	// Issue is set on security-alert and security-finding, Report on security-report.
	Issue  *SecurityFinding `json:"issue,omitempty"`
	Report *SecurityReport  `json:"report,omitempty"`
	// Stopped and WholeStack are set on stopped-outside.
	Stopped    []string `json:"stopped,omitempty"`
	WholeStack bool     `json:"whole_stack,omitempty"`
	// Held is set on stacks-held.
	Held *HeldNotice `json:"held,omitempty"`
	// The containers that were not ready before a rollback, and how many more were left out.
	Findings     []Finding `json:"findings,omitempty"`
	FindingsMore int       `json:"findings_more,omitempty"`
	// The work of another stack that went on when the monitor found the event; an action has no run.
	DuringStack  string `json:"during_stack,omitempty"`
	DuringRun    string `json:"during_run,omitempty"`
	DuringAction string `json:"during_action,omitempty"`
	// DisplayName is the display name of the host, when it has one.
	DisplayName string `json:"display_name,omitempty"`
}

const shortCommit = 12

func short(commit string) string {
	if len(commit) > shortCommit {
		return commit[:shortCommit]
	}
	return commit
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// noun names what failed: a missing one is a Compose service, the others are containers.
func noun(kind string) string {
	if kind == "missing" {
		return "Service"
	}
	return "Container"
}

func nameSuffix(name string) string {
	if name == "" {
		return ""
	}
	return " " + name
}

func restarts(n int) string {
	if n == 1 {
		return "1 restart"
	}
	return strconv.Itoa(n) + " restarts"
}

func failurePhrase(kind string) string {
	switch kind {
	case "exited":
		return "has exited"
	case "unhealthy":
		return "is unhealthy"
	case "restart-loop":
		return "is restarting in a loop"
	case "missing":
		return "is missing"
	}
	return "failed (" + kind + ")"
}

func causeNote(cause string) string {
	if cause == CauseOOM {
		return ", killed for lack of memory (oom)"
	}
	if n := resourcecheck.Note(cause); n != "" {
		return ", " + n + " (" + cause + ")"
	}
	return ""
}

// failedRun is the start of the text of a failed run: it names the time limit for a run that ran out of time
// and the operator for a run that was cancelled.
func failedRun(ev Event) string {
	switch ev.Cause {
	case CauseTimeout:
		return "Run " + ev.Run + " exceeded its time limit at commit " + short(ev.Commit)
	case CauseCancelled:
		return "Run " + ev.Run + " was cancelled at commit " + short(ev.Commit)
	}
	return "Run " + ev.Run + " failed at commit " + short(ev.Commit)
}

// Message writes the notification of an event: a subject, a short text and the JSON body of a webhook. The JSON
// body of a host with a display name carries it; its first line of the text is added by WithHostLine.
func Message(ev Event) kitnotify.Message {
	raw, ev := rawAndOrigin(ev)
	var subject string
	var text []string
	switch ev.Type {
	case EventSucceeded:
		subject = "Stack " + ev.Stack + " deployed"
		text = append(text, "Run "+ev.Run+" deployed commit "+short(ev.Commit)+".")
	case EventFailed:
		subject = "Stack " + ev.Stack + " failed"
		text = append(text, failedRun(ev)+".")
	case EventRolledBack:
		subject = "Stack " + ev.Stack + " rolled back"
		if t, ok := observedText(ev, "rolled the update back"); ok {
			text = append(text, t)
			break
		}
		text = append(text, failedRun(ev)+" and the stack was rolled back.")
	case EventRollbackFailed:
		subject = "Stack " + ev.Stack + ": rollback failed"
		if t, ok := observedText(ev, "could not roll the update back"); ok {
			text = append(text, t)
		} else {
			text = append(text, failedRun(ev)+" and the rollback failed too.")
		}
		text = append(text, "The stack is stopped and gets no further runs until an operator acts.")
	case EventContainerFailed:
		subject = "Stack " + ev.Stack + ": " + noun(ev.Kind) + nameSuffix(ev.Container) + " failed (" + ev.Kind + ")"
		text = append(text, noun(ev.Kind)+nameSuffix(ev.Container)+" of stack "+ev.Stack+" "+failurePhrase(ev.Kind)+causeNote(ev.Cause)+".",
			"Since: "+utc(ev.Since))
	case EventRecovered:
		subject = "Stack " + ev.Stack + ": " + noun(ev.Kind) + nameSuffix(ev.Container) + " recovered"
		text = append(text, noun(ev.Kind)+nameSuffix(ev.Container)+" of stack "+ev.Stack+" is fine again; it had failed ("+ev.Kind+").",
			"Failed since: "+utc(ev.Since)+" (down for "+ev.Time.Sub(ev.Since).Round(time.Second).String()+")")
		if ev.Restarted {
			text = append(text, "A restart by qhost fixed it.")
		}
	case EventRecoveryFailed:
		subject = "Stack " + ev.Stack + ": " + noun(ev.Kind) + nameSuffix(ev.Container) + " not repaired"
		text = append(text, noun(ev.Kind)+nameSuffix(ev.Container)+" of stack "+ev.Stack+" "+failurePhrase(ev.Kind)+
			" and "+restarts(ev.Attempts)+" did not fix it.")
		if ev.Cause == CauseBackupMissing {
			text = append(text, "It failed in the observation time after its update, but the update was not rolled back: "+
				"the backup of the update is missing. Nothing was changed.")
		}
		text = append(text, "No further restart is made until an operator resumes the stack.", "Failed since: "+utc(ev.Since))
	case EventUpdateAvailable:
		subject = "Update available for stack " + ev.Stack
		for _, it := range ev.Items {
			line := it.Variable + ": "
			if it.Current != "" {
				line += it.Current + " -> "
			}
			if it.Next != "" {
				line += it.Next + ", then up to "
			}
			text = append(text, line+it.Available)
		}
	default:
		subject, text = laterMessage(ev)
	}
	if ev.Error != "" {
		text = append(text, "Error: "+ev.Error)
	}
	text = append(text, duringText(ev)...)
	text = append(text, findingsText(ev)...)
	return kitnotify.Message{Event: ev.Type, Subject: subject, Text: strings.Join(text, "\n"), JSON: raw}
}

// hostLine is the first line of a message from a host with a display name.
func hostLine(name, host string) string { return "Host: " + displayname.Label(name, host) }

// WithHostLine puts the host line before the text of m when the event of m carries a display name.
func WithHostLine(m kitnotify.Message, ev Event) kitnotify.Message {
	if ev.DisplayName != "" {
		m.Text = hostLine(ev.DisplayName, ev.HostName) + "\n" + m.Text
	}
	return m
}

// originStack is the stack name as the text shows it: with the rootless engine the event came from, so it is
// told apart from a stack of the same name elsewhere.
func originStack(ev Event) string {
	if ev.Instance == "" {
		return ev.Stack
	}
	return ev.Stack + " (rootless engine of " + ev.Instance + ")"
}

// rawAndOrigin is the webhook JSON of ev and ev with the stack as the text shows it. The texts of a proposal event are
// limited to their forms first.
func rawAndOrigin(ev Event) ([]byte, Event) {
	if ev.Type == EventProposalSubmitted {
		ev = cleanProposal(ev)
	}
	raw, _ := json.Marshal(webhookBody(ev))
	ev.Stack = originStack(ev)
	return raw, ev
}

// TestMessage is what a test sends.
func TestMessage() kitnotify.Message {
	text := "This is a test message from the qhost service. If you can read it, the channel works."
	raw, _ := json.Marshal(struct {
		Event string `json:"event"`
		Text  string `json:"text"`
	}{"test", text})
	return kitnotify.Message{Event: "test", Subject: "qhost test message", Text: text, JSON: raw}
}

// webhookBody is the JSON body of an event.
func webhookBody(ev Event) body {
	b := body{Event: ev.Type, Stack: ev.Stack, Run: ev.Run, Commit: ev.Commit, Error: ev.Error, Instance: ev.Instance, Items: ev.Items, Patches: ev.Patches, Packages: ev.Packages, Cause: ev.Cause, SkippedInRow: ev.SkippedInRow,
		DuringStack: ev.DuringStack, DuringRun: ev.DuringRun, DuringAction: ev.DuringAction, Backup: ev.Backup, Limit: ev.Limit, Recurring: ev.Recurring, Proposal: ev.Proposal, Held: ev.Held, DisplayName: ev.DisplayName}
	switch ev.Type {
	case EventChangeTakenBack, EventStationAction:
		b.Station, b.Action, b.Unit, b.Sentence, b.JournalID, b.At = ev.Station, ev.Action, ev.Unit, ev.Sentence, ev.JournalID, utc(ev.Time)
	case EventOOMKilled, EventServiceFailed, EventServiceRecovered:
		b.Unit, b.Program = ev.Unit, ev.Program
		if !ev.Since.IsZero() {
			b.Since = utc(ev.Since)
		}
		if ev.Type == EventServiceRecovered {
			b.At = utc(ev.Time)
		}
	case EventResourceWarning, EventResourceCritical, EventResourceResolved:
		resourceBody(&b, ev)
	case EventResourceLimitNear, EventRecurringFailure:
		b.Container, b.Resource, b.At = ev.Container, ev.Resource, utc(ev.Time)
	case EventLoginNewOrigin, EventLoginRoot, EventLoginFailures, EventAdminAdded, EventSSHKeyAdded, EventPortOpened, EventBreakInSuspicion, EventAutostartAdded, EventRootAccessAdded, EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction:
		b.User, b.Address, b.Detail, b.Count, b.At = ev.User, ev.Address, ev.Detail, ev.Count, utc(ev.Time)
		b.Proposals, b.Reaction = ev.Proposals, ev.Reaction
	case EventSecurityAlert, EventSecurityFinding:
		b.Issue, b.At = safeIssue(ev.Issue), utc(ev.Time)
	case EventSecurityReport:
		b.Report = safeReport(ev.Report)
	case EventRolledBack, EventRollbackFailed:
		b.Findings, b.FindingsMore = safeFindings(ev), ev.FindingsMore
	case EventContainerFailed, EventRecovered, EventRecoveryFailed:
		b.Kind, b.Container, b.Since = ev.Kind, ev.Container, utc(ev.Since)
		switch ev.Type {
		case EventContainerFailed:
			b.Findings = safeFindings(ev)
		case EventRecovered:
			b.At, b.Restarted = utc(ev.Time), ev.Restarted
		case EventRecoveryFailed:
			b.At, b.Attempts = utc(ev.Time), ev.Attempts
		}
	default:
		stoppedOutsideBody(&b, ev)
	}
	return b
}
