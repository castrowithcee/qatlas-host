// Package notifier holds the notification channels of the service: their settings, the texts of the events,
// the once-per-version record of update notices and the dispatcher that hands events to the notification kit.
// The secret parts of a channel live in the credential store, never in its settings.
package notifier

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/credentials"
)

// The types of a channel.
const (
	TypeWebhook  = "webhook"
	TypeSlack    = "slack"
	TypeTelegram = "telegram"
	TypeSMTP     = "smtp"
)

// The events a channel can select. The first four and not-ready are the result words of a run;
// container-failed, recovered and recovery-failed come from the failure monitor.
const (
	EventSucceeded       = "succeeded"
	EventFailed          = "failed"
	EventRolledBack      = "rolled-back"
	EventRollbackFailed  = "rollback-failed"
	EventContainerFailed = "container-failed"
	EventRecovered       = "recovered"
	EventRecoveryFailed  = "recovery-failed"
	// EventStoppedOutside is a stack with containers that were stopped or removed outside qhost: a notice, no failure.
	EventStoppedOutside = "stopped-outside"
	// EventStacksHeld is new stacks of a source that a limit holds back, once for each incident.
	EventStacksHeld      = "stacks-held"
	EventUpdateAvailable = "update-available"
	// EventPatchAvailable is a patch of a fixed tag the registry has and no update takes.
	EventPatchAvailable = "patch-available"
	// EventNotReady is a run that started the stack but whose HTTP check stayed red; EventReady is the stack
	// answering as wanted afterwards.
	EventNotReady = "not-ready"
	EventReady    = "ready"
	// EventCheckFailed is a stack whose registry check still failed when the repeats of the maintenance window ended.
	EventCheckFailed = "check-failed"
	// EventRebootRequired is the host asking for a restart that finishes its updates. Only the channels of the host
	// select it, see HostEvents; it comes from the host service once for each time the host starts.
	EventRebootRequired = "reboot-required"
	// EventChangeTakenBack is a change of the host that the root helper took back because nobody confirmed it before
	// its deadline, or tried to and failed (CauseRevertFailed). Only the channels of the host select it; it comes
	// at once from the host service when the root helper reports the take-back.
	EventChangeTakenBack = "change-taken-back"
	// EventOOMKilled is a process the kernel ended because the memory was full, EventServiceFailed a system service
	// that went into the failed state and EventServiceRecovered one that is no longer failed. They are events of
	// the host as well, sent at once, see urgentEvents.
	EventOOMKilled        = "oom-killed"
	EventServiceFailed    = "service-failed"
	EventServiceRecovered = "service-recovered"
	// The anomalies the security watch of the host service reports, see security.go. Only the channels of the host
	// select them. The first four go out at once, see urgentEvents; failed logins and new ports are collected.
	EventLoginNewOrigin = "login-new-origin"
	EventLoginRoot      = "login-root"
	EventLoginFailures  = "login-failures"
	EventAdminAdded     = "admin-added"
	EventSSHKeyAdded    = "ssh-key-added"
	EventPortOpened     = "port-opened"
	// EventBreakInSuspicion is a successful login that followed many failed ones or a ban of its address. Detail
	// says which. It goes out at once, see urgentEvents.
	EventBreakInSuspicion = "break-in-suspicion"
	// EventAutostartAdded is a new unit of a service or timer or cron job that neither a package nor qhost brought;
	// collected unless a break-in is suspected. EventRootAccessAdded is a further account with UID 0 or an entry of
	// /etc/ld.so.preload, sent at once. Detail is the file, Cause the kind of the trace.
	EventAutostartAdded  = "autostart-added"
	EventRootAccessAdded = "root-access-added"
	// EventProgramChanged are program files that differ from their packages, sent at once: one event for all a daily
	// comparison found new. Count is how many, Detail names the first of them with their packages.
	EventProgramChanged = "program-changed"
	// EventSystemFilesChanged are system files that neither an update nor qhost changed, sent at once: one event for all a
	// daily run found new. Count is how many, Detail names their folders and some of them.
	EventSystemFilesChanged = "system-files-changed"
	// EventBackupFailed is a run of the regular backup that did not end well, sent at once. EventBackupDone is one
	// that did, collected with the other events. Both come from the host service, once for each result.
	EventBackupFailed = "backup-failed"
	EventBackupDone   = "backup-done"
	// EventBackupCheckFailed is a run of the weekly check of the backups that did not end well: the data read was not
	// sound or the files restored did not match the repository. It is sent at once, once for each run.
	EventBackupCheckFailed = "backup-check-failed"
	// EventResourceWarning is a resource of the host that ran low for its hold time, or a disk forecast to fill up
	// soon, and EventResourceCritical one that ran critically low. EventResourceResolved ends the situation of its
	// subject. A critical one is sent at once, see urgentEvents; the others are collected.
	EventResourceWarning  = "resource-warning"
	EventResourceCritical = "resource-critical"
	EventResourceResolved = "resource-resolved"
)

// The causes an event carries in addition to its type.
const (
	// CauseObservation is a rolled-back or rollback-failed run that rolled back an update because the stack
	// failed in its observation time.
	CauseObservation = "observation"
	// CauseBackupMissing is a recovery-failed or a not-ready whose update was not rolled back because its backup
	// is gone.
	CauseBackupMissing = "backup-missing"
	// CauseNotReady is a rolled-back or rollback-failed run that rolled back an update because the stack was not
	// ready at the end of its observation time.
	CauseNotReady = "not-ready"
	// CauseTimeout is a failed, rolled-back or rollback-failed run that ran out of its time limit.
	CauseTimeout = "timeout"
	// CauseCancelled is a failed, rolled-back or rollback-failed run that an operator cancelled.
	CauseCancelled = "cancelled"
	// CauseOOM is a container-failed whose container was killed for lack of memory shortly before.
	// A container-failed with a resource at its limit carries the kind of resourcecheck instead.
	CauseOOM = "oom"
	// CauseKernel is a reboot-required event whose reason is a newer installed kernel than the running one, with no
	// package named.
	CauseKernel = "kernel"
	// CauseRevertFailed is a change-taken-back event whose take-back did not succeed: the change may still stand.
	CauseRevertFailed = "revert-failed"
	// CauseEased is a resource-warning that follows a critical level: the value fell below the critical threshold
	// and is still above the warning one.
	CauseEased = "eased"
	// CauseGone is a resource-resolved whose subject, a file system, is no longer measured.
	CauseGone = "gone"
)

// AllEvents lists every event in the order settings and answers show them.
var AllEvents = []string{EventSucceeded, EventFailed, EventRolledBack, EventRollbackFailed, EventContainerFailed, EventRecovered,
	EventRecoveryFailed, EventStoppedOutside, EventStacksHeld, EventUpdateAvailable, EventPatchAvailable, EventNotReady, EventReady, EventCheckFailed, EventResourceLimitNear, EventRecurringFailure, EventProposalSubmitted}

// HostEvents are the events a channel of the host can select: those of AllEvents and the ones of the host itself.
var HostEvents = append(slices.Clone(AllEvents), EventRebootRequired, EventChangeTakenBack, EventOOMKilled, EventServiceFailed, EventServiceRecovered,
	EventLoginNewOrigin, EventLoginRoot, EventLoginFailures, EventAdminAdded, EventSSHKeyAdded, EventPortOpened, EventBackupFailed, EventBackupDone, EventBackupCheckFailed,
	EventResourceWarning, EventResourceCritical, EventResourceResolved, EventSecurityAlert, EventSecurityFinding, EventStationAction,
	EventBreakInSuspicion, EventAutostartAdded, EventRootAccessAdded, EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction)

// The security of an SMTP channel.
const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
)

// The headers of a webhook request. The body is signed as described by the kit's Sign function.
const (
	HeaderEvent     = "X-Qhost-Event"
	HeaderTimestamp = "X-Qhost-Timestamp"
	HeaderSignature = "X-Qhost-Signature"
)

// MaxChannels bounds how many channels a host has.
const MaxChannels = 16

const (
	maxRecipients = 10
	maxFieldLen   = 256
)

// Channel is the non-secret setting of one channel.
type Channel struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Events   []string `json:"events"`
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Security string   `json:"security,omitempty"`
	User     string   `json:"user,omitempty"`
	From     string   `json:"from,omitempty"`
	To       []string `json:"to,omitempty"`
	ChatID   string   `json:"chat_id,omitempty"`
	BaseURL  string   `json:"base_url,omitempty"`
	// SendLogs adds the last log lines of the containers that were not ready or failed to container-failed, rolled-back and
	// rollback-failed. Off unless the operator turns it on: container logs are foreign text and the message
	// leaves the host.
	SendLogs bool `json:"send_logs,omitempty"`
	// ImmediateEvents are the events the channel sends at once in addition to the urgent ones.
	ImmediateEvents []string `json:"immediate_events,omitempty"`
	// Report is how often the channel gets the security report: ReportOff, ReportDaily or ReportWeekly. Only a
	// channel of the host has it; Validate fills in ReportWeekly for one that has none.
	Report string `json:"report,omitempty"`
	// The own look of an email, smtp only and all optional: the display name of the sender, the accent color as
	// #rrggbb, the one-line footer, and whether a logo is stored for the channel (see Logos).
	SenderName  string `json:"sender_name,omitempty"`
	AccentColor string `json:"accent_color,omitempty"`
	Footer      string `json:"footer,omitempty"`
	Logo        bool   `json:"logo,omitempty"`
	// host is set while a channel of the host is validated; it is never stored.
	host bool
}

// UnmarshalJSON reads a channel strictly, except that it accepts and drops digest_wait, the quiet time files of
// earlier releases hold: every channel that can collects for CollectWindow now.
func (c *Channel) UnmarshalJSON(b []byte) error {
	type plain Channel
	var in struct {
		plain
		DigestWait json.RawMessage `json:"digest_wait"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return err
	}
	*c = Channel(in.plain)
	return nil
}

// Secrets are the secret parts a channel is added with. Secret is the URL of a webhook or Slack channel, the
// token of a Telegram bot or the password of an SMTP account; Key is the signing key of a webhook.
type Secrets struct {
	Secret string
	Key    string
}

// InvalidError is a refused setting; its text is fixed and never contains a value of the request.
type InvalidError struct{ Text string }

func (e *InvalidError) Error() string { return e.Text }

func invalid(text string) error { return &InvalidError{Text: text} }

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	hostRe   = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	chatIDRe = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z][A-Za-z0-9_]{3,31})$`)
)

// ValidName reports whether name may name a channel. It is short enough for the credential names derived
// from it and has no dot, so one channel's names never collide with another's.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// SecretName is the credential that holds the secret of the channel.
func SecretName(channel string) string { return "notify." + channel }

// KeyName is the credential that holds the signing key of a webhook channel.
func KeyName(channel string) string { return "notify." + channel + ".key" }

// defaultEvents are the events of all that a channel receives when it selects none: every one but the opt-in events.
func defaultEvents(all []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(e string) bool { return slices.Contains(OptInEvents, e) })
}

// NormalizeEvents checks the selected events and returns them in canonical order without repeats; none selected
// means all but the OptInEvents.
func NormalizeEvents(events []string) ([]string, error) { return normalizeEvents(events, AllEvents) }

// NormalizeHostEvents is NormalizeEvents for a channel of the host, which can also select the events of the host itself.
func NormalizeHostEvents(events []string) ([]string, error) {
	return normalizeEvents(events, HostEvents)
}

func normalizeEvents(events, all []string) ([]string, error) {
	if len(events) == 0 {
		return defaultEvents(all), nil
	}
	var out []string
	for _, e := range all {
		if slices.Contains(events, e) {
			out = append(out, e)
		}
	}
	for _, e := range events {
		if !slices.Contains(all, e) {
			return nil, invalid("an event is not one of " + strings.Join(all, ", "))
		}
	}
	return out, nil
}

// Subscribes tells whether the channel selected the event.
func (c Channel) Subscribes(event string) bool { return slices.Contains(c.Events, event) }

// ValidateHost is Validate for a channel of the host, which can also select the events of HostEvents.
func ValidateHost(c Channel, s *Secrets) (Channel, error) {
	c.host = true
	c, err := Validate(c, s)
	c.host = false
	return c, err
}

// universe is the events the channel can select.
func (c Channel) universe() []string {
	if c.host {
		return HostEvents
	}
	return AllEvents
}

// Validate checks the setting of a channel, with its secrets when they are given (add), and fills the defaults
// of the type. It never echoes a value.
func Validate(c Channel, s *Secrets) (Channel, error) {
	if !ValidName(c.Name) {
		return c, invalid("the channel name must be 1 to 32 characters: lowercase letters, digits or '-', starting with a letter")
	}
	events, err := normalizeEvents(c.Events, c.universe())
	if err != nil {
		return c, err
	}
	c.Events = events
	var secret, key string
	if s != nil {
		secret, key = s.Secret, s.Key
	}
	has := func(vals ...any) bool {
		for _, v := range vals {
			switch x := v.(type) {
			case string:
				if x != "" {
					return true
				}
			case int:
				if x != 0 {
					return true
				}
			case []string:
				if len(x) > 0 {
					return true
				}
			}
		}
		return false
	}
	smtpFields := has(c.Host, c.Port, c.Security, c.User, c.From, c.To)
	telegramFields := has(c.ChatID, c.BaseURL)
	switch c.Type {
	case TypeWebhook, TypeSlack:
		if smtpFields || telegramFields {
			return c, invalid("the host, port, security, user, from, to, chat and base URL settings do not belong to this channel type")
		}
		if s != nil {
			if err := checkURL(secret, "the URL", false); err != nil {
				return c, err
			}
			if c.Type == TypeWebhook {
				if err := credentials.ValidateValue(key); err != nil {
					return c, invalid("a webhook needs a signing key of 4 to 8192 bytes of text")
				}
			} else if key != "" {
				return c, invalid("a signing key belongs to a webhook only")
			}
		}
	case TypeTelegram:
		if smtpFields || key != "" {
			return c, invalid("the host, port, security, user, from, to and key settings do not belong to this channel type")
		}
		if s != nil {
			if err := credentials.ValidateValue(secret); err != nil {
				return c, invalid("a Telegram channel needs the bot token as its secret")
			}
		}
		if !chatIDRe.MatchString(c.ChatID) {
			return c, invalid("the chat must be a number or @name")
		}
		if c.BaseURL != "" {
			if err := checkURL(c.BaseURL, "the base URL", true); err != nil {
				return c, err
			}
		}
	case TypeSMTP:
		if telegramFields || key != "" {
			return c, invalid("the chat, base URL and key settings do not belong to this channel type")
		}
		if !hostRe.MatchString(c.Host) {
			return c, invalid("the SMTP host is not valid")
		}
		if c.Port < 0 || c.Port > 65535 {
			return c, invalid("the SMTP port must be from 1 to 65535")
		}
		switch c.Security {
		case "":
			c.Security = SecurityStartTLS
		case SecurityStartTLS, SecurityTLS:
		default:
			return c, invalid("the SMTP security must be starttls or tls")
		}
		if !plain(c.User) || len(c.User) > maxFieldLen {
			return c, invalid("the SMTP user is not valid")
		}
		if err := checkAddress(c.From); err != nil {
			return c, invalid("the sender address is not valid")
		}
		if len(c.To) == 0 || len(c.To) > maxRecipients {
			return c, invalid("name one to ten recipients")
		}
		for _, to := range c.To {
			if checkAddress(to) != nil {
				return c, invalid("a recipient address is not valid")
			}
		}
		if s != nil {
			switch {
			case c.User != "" && credentials.ValidateValue(secret) != nil:
				return c, invalid("an SMTP login needs a password of 4 to 8192 bytes of text")
			case c.User == "" && secret != "":
				return c, invalid("an SMTP password needs a user")
			}
		}
	default:
		return c, invalid("the channel type must be webhook, slack, telegram or smtp")
	}
	return checkReport(c)
}

// checkReport checks the own look of an email and the report setting, which only a channel of the host has and which defaults to weekly, and
// goes on with the immediate events.
func checkReport(c Channel) (Channel, error) {
	c, err := checkLook(c)
	if err != nil {
		return c, err
	}
	switch {
	case !c.host && c.Report != "":
		return c, invalid("the report setting belongs to the channels of the host only")
	case c.host && c.Report == "":
		c.Report = ReportWeekly
	case c.host && c.Report != ReportOff && c.Report != ReportDaily && c.Report != ReportWeekly:
		return c, invalid("the report must be off, daily or weekly")
	}
	return checkImmediate(c)
}

// plain reports whether s is valid text without control characters.
func plain(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// CredentialReader returns the value of a stored credential.
type CredentialReader interface {
	Value(name string) (string, error)
}

// ErrCredentials means the secret parts of a channel cannot be read. Its text names no credential.
var ErrCredentials = errors.New("the credentials of the channel cannot be read")

// Kit returns the channel as the notification kit delivers it.
func Kit(c Channel, creds CredentialReader) (kitnotify.Channel, error) {
	read := func(name string) (string, error) {
		v, err := creds.Value(name)
		if errors.Is(err, credentials.ErrLocked) {
			return "", fmt.Errorf("%w: %w", ErrCredentials, credentials.ErrLocked)
		}
		if err != nil {
			return "", ErrCredentials
		}
		return v, nil
	}
	switch c.Type {
	case TypeWebhook:
		u, err := read(SecretName(c.Name))
		if err != nil {
			return nil, err
		}
		k, err := read(KeyName(c.Name))
		if err != nil {
			return nil, err
		}
		return kitnotify.Webhook{URL: u, Key: k, Headers: kitnotify.WebhookHeaders{
			Event: HeaderEvent, Timestamp: HeaderTimestamp, Signature: HeaderSignature,
		}}, nil
	case TypeSlack:
		u, err := read(SecretName(c.Name))
		if err != nil {
			return nil, err
		}
		return kitnotify.Slack{URL: u}, nil
	case TypeTelegram:
		t, err := read(SecretName(c.Name))
		if err != nil {
			return nil, err
		}
		return kitnotify.Telegram{Token: t, ChatID: c.ChatID, BaseURL: c.BaseURL}, nil
	case TypeSMTP:
		var password string
		if c.User != "" {
			var err error
			if password, err = read(SecretName(c.Name)); err != nil {
				return nil, err
			}
		}
		sec := kitnotify.StartTLS
		if c.Security == SecurityTLS {
			sec = kitnotify.ImplicitTLS
		}
		return kitnotify.SMTP{Host: c.Host, Port: c.Port, Security: sec, User: c.User, Password: password,
			From: kitFrom(c), To: slices.Clone(c.To)}, nil
	}
	return nil, errors.New("unknown channel type")
}
