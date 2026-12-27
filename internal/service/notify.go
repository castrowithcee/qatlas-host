package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-kit/notify"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

var (
	errNotifyUnreadable = control.NewError(control.CodeInternal,
		"the notification settings cannot be read or stored; see the service log")
	errNotifyCredentials = control.NewError(control.CodeInternal,
		"the credentials of the channel cannot be read or stored; see the service log")
)

// notifyService owns the notification channels: their settings and credentials, the commands that manage them
// and the dispatcher that delivers run events and update notices.
type notifyService struct {
	settings *notifier.Settings
	seen     *notifier.Seen
	creds    *credentials.Store
	disp     *notifier.Dispatcher
	logos    *notifier.Logos
	test     notifier.Sender
	secrets  *redact.Redactor
	log      *slog.Logger
	mu       sync.Mutex // serializes the commands that change channels
	// follow tells whether the instance hands its events to the host service through eventDir instead.
	follow   *notifier.Follow
	eventDir string
	// sending holds the update notices on their way, by stack and variable, with their version.
	sendingMu sync.Mutex
	sending   map[[2]string]string
	// appendLog is set once the engine exists, which is created after this service.
	appendLog atomic.Pointer[func(run, text string) error]
}

func newNotifyService(stateDir, eventDir, displayNameFile string, creds *credentials.Store, opts notify.Options, secrets *redact.Redactor,
	version string, clock notifier.Clock, log *slog.Logger) (*notifyService, error) {
	settings, err := notifier.OpenSettings(stateDir)
	if err != nil {
		return nil, err
	}
	follow, err := notifier.OpenFollow(stateDir)
	if err != nil {
		return nil, err
	}
	seen, err := notifier.OpenSeen(stateDir)
	if err != nil {
		return nil, err
	}
	opts.Redactor = secrets
	if opts.UserAgent == "" {
		opts.UserAgent = "qhost/" + version
	}
	sender, err := notify.New(opts)
	if err != nil {
		return nil, err
	}
	// A test reports the first failure at once instead of retrying for minutes.
	opts.Attempts = 1
	test, err := notify.New(opts)
	if err != nil {
		return nil, err
	}
	logos := notifier.OpenLogos(stateDir)
	n := &notifyService{settings: settings, seen: seen, logos: &logos, creds: creds, test: test, secrets: secrets, log: log,
		follow: follow, eventDir: eventDir, sending: map[[2]string]string{}}
	n.disp = notifier.NewDispatcher(notifier.DispatchConfig{
		Sender: sender, Channels: settings.List, Creds: creds, Log: log, Clock: clock, RunLog: n.runLog, Logos: n.logos, DisplayName: displayname.Reader(displayNameFile, log),
	})
	return n, nil
}

// bindRunLog connects the dispatcher to the engine's run logs.
func (n *notifyService) bindRunLog(f func(run, text string) error) { n.appendLog.Store(&f) }

// runLog records a failed delivery in the log of its run, which may be gone by now; the service log keeps
// the failure either way. The text is redacted again, on top of the kit's own redaction.
func (n *notifyService) runLog(run, text string) {
	f := n.appendLog.Load()
	if f == nil {
		return
	}
	if err := (*f)(run, n.secrets.Apply(text)); err != nil && !errors.Is(err, engine.ErrNoSuchRun) {
		n.log.Warn("notification failure not recorded in the run log", "run", run, "error", err)
	}
}

// close sends the open digests and drains the dispatcher; the service calls it after the engine has stopped.
func (n *notifyService) close() { n.disp.Close() }

// runEvent is the engine's event hook. It only queues, so it returns at once whatever the channels do.
func (n *notifyService) runEvent(ev engine.Event) {
	out := notifier.Event{Type: ev.Kind, Stack: ev.Stack, Run: ev.Run, Commit: ev.Commit, Error: ev.Error, Cause: ev.Cause,
		FindingsMore: ev.Findings.More}
	for _, f := range ev.Findings.Containers {
		out.Findings = append(out.Findings, notifyFinding(f))
	}
	n.submit(out)
}

func notifyFinding(f engine.ContainerFinding) notifier.Finding {
	out := notifier.Finding{Service: f.Service, State: f.State, Health: f.Health,
		ExitCode: f.ExitCode, OOMKilled: f.OOMKilled, Restarts: f.Restarts, Lines: f.Lines, Resources: f.Resources}
	for _, p := range f.Probes {
		out.Probes = append(out.Probes, notifier.Probe{ExitCode: p.ExitCode, Output: p.Output})
	}
	return out
}

// stacksHeld queues the notice of new stacks of the source at dir that a limit holds back. The engine calls it
// once for each incident and keeps the incident in its state, so a restart does not repeat it.
func (n *notifyService) stacksHeld(dir string, h engine.Held, limits engine.Limits) {
	notice := &notifier.HeldNotice{Source: printable(dir), Count: h.Count}
	for _, name := range h.Limits {
		value := limits.Stacks
		if name == engine.LimitNew {
			value = limits.New
		}
		notice.Limits = append(notice.Limits, notifier.HeldLimit{Name: name, Max: value})
	}
	n.submit(notifier.Event{Type: notifier.EventStacksHeld, Held: notice, Time: h.Since})
}

// monitorEvent queues the notice of a failed or recovered container, of a halted repair or of a change of the
// readiness. It only queues, so it never holds the monitor.
func (n *notifyService) monitorEvent(ev MonitorEvent) {
	if ev.Outside != nil {
		n.submit(stoppedOutsideEvent(ev))
		return
	}
	typ := notifier.EventContainerFailed
	switch {
	case ev.Kind == engine.FailureNotReady && ev.Recovered:
		typ = notifier.EventReady
	case ev.Kind == engine.FailureNotReady:
		typ = notifier.EventNotReady
	case ev.Recovered:
		typ = notifier.EventRecovered
	case ev.Halted:
		typ = notifier.EventRecoveryFailed
	}
	var found []notifier.Finding
	if ev.Finding != nil {
		found = append(found, notifyFinding(*ev.Finding))
	}
	n.submit(notifier.Event{Type: typ, Findings: found, Stack: ev.Stack, Kind: ev.Kind, Container: ev.Container, Since: ev.Since,
		Time: ev.Time, Restarted: ev.Restarted, Attempts: ev.Attempts, Cause: ev.Cause, Error: ev.Error,
		DuringStack: ev.During.Stack, DuringRun: ev.During.Run, DuringAction: ev.During.Action})
}

// onePerVariable keeps the first item of each variable. Images that share a variable carry the same selected
// version, so the first one speaks for the variable.
func onePerVariable(items []engine.UpdateItem) []engine.UpdateItem {
	seen := map[string]bool{}
	var out []engine.UpdateItem
	for _, it := range items {
		if !seen[it.Variable] {
			seen[it.Variable] = true
			out = append(out, it)
		}
	}
	return out
}

// updateAvailable queues an update notice for the versions no notice was made for yet. The window reports
// only stacks in manual mode. A version is recorded once a channel received the notice and is not queued again
// while it is on its way; a notice no channel received, or that no channel selects, stays unrecorded, so the
// next opening reports it again.
func (n *notifyService) updateAvailable(notice UpdateNotice) {
	var items []notifier.Item
	for _, it := range onePerVariable(notice.Items) {
		if it.Status == engine.UpdateAvailable && it.Selected != "" {
			items = append(items, notifier.Item{Variable: it.Variable, Current: it.Current, Available: it.Selected, Next: it.Next})
		}
	}
	// The record keeps one version per variable: a version of the source counts only where the registry offers
	// none, so the two never replace each other.
	for _, it := range notice.Promote {
		if !slices.ContainsFunc(items, func(i notifier.Item) bool { return i.Variable == it.Variable }) {
			items = append(items, notifier.Item{Variable: it.Variable, Current: it.Current, Available: it.Selected})
		}
	}
	n.submitFresh(notice.Stack, items, func(fresh []notifier.Item) notifier.Event {
		return notifier.Event{Type: notifier.EventUpdateAvailable, Stack: notice.Stack, Items: fresh}
	})
}

// patchAvailable queues a patch notice for the patches no notice was made for yet, once per service and
// available tag, and records them like an update notice.
func (n *notifyService) patchAvailable(stack string, notes []engine.PatchNote) {
	var items []notifier.Item
	for _, p := range notes {
		items = append(items, notifier.Item{Variable: notifier.PatchKey(p.Service), Current: p.Current, Available: p.Available})
	}
	n.submitFresh(stack, items, func(fresh []notifier.Item) notifier.Event {
		ev := notifier.Event{Type: notifier.EventPatchAvailable, Stack: stack}
		for _, p := range notes {
			if slices.ContainsFunc(fresh, func(i notifier.Item) bool { return i.Variable == notifier.PatchKey(p.Service) }) {
				ev.Patches = append(ev.Patches, notifier.PatchItem{Service: p.Service, Image: p.Image, Current: p.Current, Available: p.Available})
			}
		}
		return ev
	})
}

// submitFresh queues the event build makes for the items no notice was made for yet.
func (n *notifyService) submitFresh(stack string, items []notifier.Item, build func(fresh []notifier.Item) notifier.Event) {
	// Claimed before the record is read: a notice on its way is recorded before it is released.
	claimed := n.claim(stack, items)
	fresh, err := n.seen.Fresh(stack, claimed)
	n.release(stack, slices.DeleteFunc(claimed, func(it notifier.Item) bool { return slices.Contains(fresh, it) }))
	if err != nil {
		n.log.Warn("update notice skipped: the record of sent notices cannot be read", "stack", stack)
		return
	}
	if len(fresh) == 0 {
		return
	}
	ev := build(fresh)
	ev.Delivered = func(ok bool) { n.delivered(stack, fresh, ok) }
	if !n.submit(ev) {
		n.release(stack, fresh)
	}
}

// claim marks the items as on their way and returns those that were not already.
func (n *notifyService) claim(stack string, items []notifier.Item) []notifier.Item {
	n.sendingMu.Lock()
	defer n.sendingMu.Unlock()
	var out []notifier.Item
	for _, it := range items {
		key := [2]string{stack, it.Variable}
		if v, ok := n.sending[key]; !ok || v != it.Available {
			n.sending[key] = it.Available
			out = append(out, it)
		}
	}
	return out
}

// release ends the way of the items.
func (n *notifyService) release(stack string, items []notifier.Item) {
	n.sendingMu.Lock()
	defer n.sendingMu.Unlock()
	for _, it := range items {
		if key := [2]string{stack, it.Variable}; n.sending[key] == it.Available {
			delete(n.sending, key)
		}
	}
}

// delivered records an update notice a channel received, before it ends its way, so it is never queued twice.
func (n *notifyService) delivered(stack string, items []notifier.Item, ok bool) {
	if ok {
		if err := n.seen.Mark(stack, items); err != nil {
			n.log.Warn("the record of sent update notices cannot be stored", "stack", stack)
		}
	}
	n.release(stack, items)
}

// checkFailed queues the notice of a stack whose registry check failed until the end of the maintenance window.
func (n *notifyService) checkFailed(stack, reason string, inRow int) {
	n.submit(notifier.Event{Type: notifier.EventCheckFailed, Stack: stack, Error: n.secrets.Apply(reason), SkippedInRow: inRow})
}

func registerNotifyCommands(r *control.Registry, n *notifyService) error {
	for name, h := range map[string]control.Command{
		control.NotifyListCommand:       reading(n.handleList),
		control.NotifyAddCommand:        changing(n.handleAdd),
		control.NotifySetCommand:        changing(n.handleSet),
		control.NotifyRemoveCommand:     changing(n.handleRemove),
		control.NotifyTestCommand:       changing(n.handleTest),
		control.NotifyFollowShowCommand: reading(n.handleFollowShow),
		control.NotifyFollowSetCommand:  changing(n.handleFollowSet),
	} {
		if err := r.Register(name, h); err != nil {
			return err
		}
	}
	return nil
}

func channelInfo(c notifier.Channel) control.NotifyChannelInfo {
	return control.NotifyChannelInfo{
		Name: c.Name, Type: c.Type, Events: c.Events, Host: c.Host, Port: c.Port, Security: c.Security,
		User: c.User, From: c.From, To: c.To, ChatID: c.ChatID, BaseURL: c.BaseURL, SendLogs: c.SendLogs,
		ImmediateEvents: c.ImmediateEvents,
		SenderName:      c.SenderName, AccentColor: c.AccentColor, Footer: c.Footer, HasLogo: c.Logo,
	}
}

func (n *notifyService) handleList(_ context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	list, err := n.settings.List()
	if err != nil {
		n.log.Error("notification settings not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	res := control.NotifyListResult{Channels: make([]control.NotifyChannelInfo, 0, len(list))}
	for _, c := range list {
		res.Channels = append(res.Channels, channelInfo(c))
	}
	return res, nil
}

// addedChannel is the channel the arguments of notify.add describe.
func addedChannel(a control.NotifyAddArgs) notifier.Channel {
	c := notifier.Channel{
		Name: a.Name, Type: a.Type, Events: a.Events, Host: a.Host, Port: a.Port, Security: a.Security,
		User: a.User, From: a.From, To: a.To, ChatID: a.ChatID, BaseURL: a.BaseURL, SendLogs: a.SendLogs,
		ImmediateEvents: a.ImmediateEvents, SenderName: a.SenderName, AccentColor: a.AccentColor, Footer: a.Footer,
		Logo: len(a.Logo) > 0,
	}
	// An event list that is not valid is left for Validate to refuse.
	if ev, err := notifier.NormalizeEvents(c.Events); err == nil {
		c.Events = ev
	}
	return c
}

func (n *notifyService) handleAdd(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.NotifyAddArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	c, err := notifier.Validate(addedChannel(a), &notifier.Secrets{Secret: a.Secret, Key: a.Key})
	var ie *notifier.InvalidError
	if err != nil {
		if errors.As(err, &ie) {
			return nil, control.NewError(control.CodeInvalid, ie.Text)
		}
		return nil, control.NewError(control.CodeInvalid, "the channel is not valid")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, err := n.settings.Get(c.Name); err == nil {
		return nil, control.NewError(control.CodeChannelExists, "a channel of this name exists; remove it first")
	} else if !errors.Is(err, notifier.ErrNotFound) {
		n.log.Error("notification settings not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	// A leftover of an interrupted removal must not outlive the new channel.
	n.dropCredentials(c.Name)
	n.dropLogo(c.Name)
	if a.Secret != "" {
		if err := n.creds.Set(notifier.SecretName(c.Name), a.Secret); err != nil {
			return nil, n.credentialFailure(err)
		}
	}
	if a.Key != "" {
		if err := n.creds.Set(notifier.KeyName(c.Name), a.Key); err != nil {
			n.dropCredentials(c.Name)
			return nil, n.credentialFailure(err)
		}
	}
	if err := n.storeLogo(c.Name, a.Logo); err != nil {
		n.dropCredentials(c.Name)
		return nil, err
	}
	if err := n.settings.Add(c); err != nil {
		n.dropCredentials(c.Name)
		n.dropLogo(c.Name)
		if errors.As(err, &ie) {
			return nil, control.NewError(control.CodeInvalid, ie.Text)
		}
		n.log.Error("notification settings not stored", "error", err)
		return nil, errNotifyUnreadable
	}
	return channelInfo(c), nil
}

// hasChannel tells whether a channel of that name is stored.
func (n *notifyService) hasChannel(name string) (bool, error) {
	_, err := n.settings.Get(name)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, notifier.ErrNotFound):
		return false, nil
	}
	return false, err
}

func (n *notifyService) credentialFailure(err error) error {
	if errors.Is(err, credentials.ErrInvalidValue) || errors.Is(err, credentials.ErrInvalidName) {
		return control.NewError(control.CodeInvalid, err.Error())
	}
	n.log.Error("notification credential not stored", "error", err)
	return errNotifyCredentials
}

// dropCredentials removes the secret parts of a channel; what is not there is no failure.
func (n *notifyService) dropCredentials(name string) {
	for _, cred := range []string{notifier.SecretName(name), notifier.KeyName(name)} {
		if err := n.creds.Delete(cred); err != nil && !errors.Is(err, credentials.ErrNotFound) {
			n.log.Warn("notification credential not removed", "channel", name, "error", err)
		}
	}
}

func (n *notifyService) handleRemove(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.NotifyNameArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.settings.Remove(a.Name); err != nil {
		if errors.Is(err, notifier.ErrNotFound) {
			return nil, errNoSuchChannel
		}
		n.log.Error("notification settings not stored", "error", err)
		return nil, errNotifyUnreadable
	}
	n.dropCredentials(a.Name)
	n.dropLogo(a.Name)
	return struct{}{}, nil
}

var errNoSuchChannel = control.NewError(control.CodeNoSuchChannel, "no such channel")

// handleTest sends one test message and waits for the outcome. A failed delivery is answered with the error
// code of the notification kit and its redacted message.
func (n *notifyService) handleTest(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.NotifyNameArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	c, err := n.settings.Get(a.Name)
	switch {
	case errors.Is(err, notifier.ErrNotFound):
		return nil, errNoSuchChannel
	case err != nil:
		n.log.Error("notification settings not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	ctx, cancel := context.WithTimeout(ctx, control.NotifyTestTimeout)
	defer cancel()
	logo, lerr := n.logos.For(c)
	if lerr != nil {
		n.log.Warn("the logo of the channel is not used", "channel", c.Name, "error", lerr)
	}
	if err := notifier.Send(ctx, n.test, n.creds, c, notifier.TestMessageFor(c, logo)); err != nil {
		if errors.Is(err, notifier.ErrCredentials) {
			n.log.Error("notification credentials not readable", "channel", c.Name)
			return nil, errNotifyCredentials
		}
		return nil, control.NewError(notifier.ErrorCode(err), n.secrets.Apply(err.Error()))
	}
	return control.NotifyTestResult{Name: c.Name, Type: c.Type}, nil
}

// storeLogo keeps the logo of a channel, checked; no logo is nothing to store.
func (n *notifyService) storeLogo(name string, logo []byte) error {
	if len(logo) == 0 {
		return nil
	}
	err := n.logos.Save(name, logo)
	var ie *notifier.InvalidError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ie):
		return control.NewError(control.CodeInvalid, ie.Text)
	}
	n.log.Error("notification logo not stored", "channel", name, "error", err)
	return errNotifyUnreadable
}

// dropLogo removes the logo of a channel; what is not there is no failure.
func (n *notifyService) dropLogo(name string) {
	if err := n.logos.Remove(name); err != nil {
		n.log.Warn("notification logo not removed", "channel", name, "error", err)
	}
}
