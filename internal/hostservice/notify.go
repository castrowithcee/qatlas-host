package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

var (
	errNotifyOff = control.NewError(control.CodeInternal,
		"the notification channels of the host cannot be used; see the log of the host service")
	errNotifyUnreadable = control.NewError(control.CodeInternal,
		"the notification settings of the host cannot be read or stored; see the log of the host service")
	errNotifyCredentials = control.NewError(control.CodeInternal,
		"the credentials of the channel cannot be read or stored; see the log of the host service")
	errNoSuchChannel = control.NewError(control.CodeNoSuchChannel, "no such channel")
)

// hostNotify owns the notification channels of the host: their settings in the state directory, their secret
// parts in the credential store of the host service and the dispatcher that delivers events to them. It is
// bound to no deploy instance.
type hostNotify struct {
	settings *notifier.Settings
	creds    *hostvault.Store
	disp     *notifier.Dispatcher
	test     notifier.Sender
	secrets  *redact.Redactor
	log      *slog.Logger
	mu       sync.Mutex // serializes the commands that change channels
}

// newHostNotify opens the channels of the host in stateDir with their credentials in creds. sender replaces the
// senders of the notification kit when it is set.
func newHostNotify(stateDir, version string, creds *hostvault.Store, secrets *redact.Redactor, sender notifier.Sender, log *slog.Logger) (*hostNotify, error) {
	settings, err := notifier.OpenHostSettings(stateDir)
	if err != nil {
		return nil, err
	}
	test := sender
	if sender == nil {
		opts := kitnotify.Options{Redactor: secrets, UserAgent: "qhost/" + version}
		if sender, err = kitnotify.New(opts); err != nil {
			return nil, err
		}
		// A test reports the first failure at once instead of retrying for minutes.
		opts.Attempts = 1
		if test, err = kitnotify.New(opts); err != nil {
			return nil, err
		}
	}
	n := &hostNotify{settings: settings, creds: creds, test: test, secrets: secrets, log: log}
	n.disp = notifier.NewDispatcher(notifier.DispatchConfig{Sender: sender, Channels: settings.List, Creds: creds, Log: log})
	return n, nil
}

// openNotify opens the channels of the host for Run; a failure, also of the credential store, leaves them off with
// the reason in the log, and the service goes on.
func openNotify(cfg Config, creds *hostvault.Store, secrets *redact.Redactor, log *slog.Logger) *hostNotify {
	var n *hostNotify
	err := errors.New("the credential store of the host service cannot be used")
	if creds != nil {
		n, err = newHostNotify(cfg.StateDir, cfg.Version, creds, secrets, cfg.notifySender, log)
	}
	if err != nil {
		log.Error("the notification channels of the host cannot be used, the service goes on without them", "error", err)
		return nil
	}
	// Before the pickup of the instance events starts, so an event of an instance that follows the host waits for them.
	n.importChannels(cfg.StateDir)
	return n
}

// submit hands an event to the channels of the host that selected it, each one at once or collected after its
// digest wait, and tells whether a channel took it.
func (n *hostNotify) submit(ev notifier.Event) bool { return n.disp.Submit(ev) }

// close sends the open digests and drains the dispatcher.
func (n *hostNotify) close() { n.disp.Close() }

// channels returns the channels of the host, or the answer while they cannot be used.
func (s *server) channels() (*hostNotify, error) {
	if s.notify == nil {
		return nil, errNotifyOff
	}
	return s.notify, nil
}

// decodeArgs reads the arguments of a command strictly; no arguments are an empty object.
func decodeArgs(raw json.RawMessage, into any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	if proposals.DecodeStrict(raw, into) != nil {
		return badRequest()
	}
	return nil
}

func channelInfo(c notifier.Channel) control.NotifyChannelInfo {
	return control.NotifyChannelInfo{
		Name: c.Name, Type: c.Type, Events: c.Events, Host: c.Host, Port: c.Port, Security: c.Security,
		User: c.User, From: c.From, To: c.To, ChatID: c.ChatID, BaseURL: c.BaseURL, SendLogs: c.SendLogs,
		DigestWait: c.DigestWait, ImmediateEvents: c.ImmediateEvents,
	}
}

// invalidChannel is the answer to a refused channel; the text of the refusal never holds a value.
func invalidChannel(err error) error {
	var ie *notifier.InvalidError
	if errors.As(err, &ie) {
		return control.NewError(control.CodeInvalid, ie.Text)
	}
	return control.NewError(control.CodeInvalid, "the channel is not valid")
}

func (s *server) notifyList(c *call) (any, error) {
	n, err := s.channels()
	if err != nil {
		return nil, err
	}
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	list, err := n.settings.List()
	if err != nil {
		n.log.Error("notification settings of the host not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	res := control.NotifyListResult{Channels: make([]control.NotifyChannelInfo, 0, len(list))}
	for _, ch := range list {
		res.Channels = append(res.Channels, channelInfo(ch))
	}
	return res, nil
}

// addedChannel is the channel the arguments of notify.add describe, with the digest defaults of what they leave out.
func addedChannel(a control.NotifyAddArgs) notifier.Channel {
	c := notifier.Channel{
		Name: a.Name, Type: a.Type, Events: a.Events, Host: a.Host, Port: a.Port, Security: a.Security,
		User: a.User, From: a.From, To: a.To, ChatID: a.ChatID, BaseURL: a.BaseURL, SendLogs: a.SendLogs,
	}
	// An event list that is not valid is left for Validate to refuse.
	if ev, err := notifier.NormalizeEvents(c.Events); err == nil {
		c.Events = ev
	}
	return notifier.WithDigestDefaults(c, a.DigestWait, a.ImmediateEvents)
}

func (s *server) notifyAdd(c *call) (any, error) {
	n, err := s.channels()
	if err != nil {
		return nil, err
	}
	var a control.NotifyAddArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	ch, err := notifier.Validate(addedChannel(a), &notifier.Secrets{Secret: a.Secret, Key: a.Key})
	if err != nil {
		return nil, invalidChannel(err)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, err := n.settings.Get(ch.Name); err == nil {
		return nil, control.NewError(control.CodeChannelExists, "a channel of this name exists; remove it first")
	} else if !errors.Is(err, notifier.ErrNotFound) {
		n.log.Error("notification settings of the host not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	// A leftover of an interrupted removal must not outlive the new channel.
	n.dropCredentials(ch.Name)
	if err := n.storeSecrets(ch.Name, a.Secret, a.Key); err != nil {
		return nil, err
	}
	if err := n.settings.Add(ch); err != nil {
		n.dropCredentials(ch.Name)
		var ie *notifier.InvalidError
		if errors.As(err, &ie) {
			return nil, invalidChannel(err)
		}
		n.log.Error("notification settings of the host not stored", "error", err)
		return nil, errNotifyUnreadable
	}
	return channelInfo(ch), nil
}

// storeSecrets stores the secret parts a channel is added with; on a failure none of them stays.
func (n *hostNotify) storeSecrets(name, secret, key string) error {
	for _, p := range []struct{ cred, value string }{{notifier.SecretName(name), secret}, {notifier.KeyName(name), key}} {
		if p.value == "" {
			continue
		}
		if err := n.creds.Set(p.cred, p.value); err != nil {
			n.dropCredentials(name)
			return n.credentialFailure(err)
		}
	}
	return nil
}

func (n *hostNotify) credentialFailure(err error) error {
	if errors.Is(err, credentials.ErrInvalidValue) || errors.Is(err, credentials.ErrInvalidName) {
		return control.NewError(control.CodeInvalid, err.Error())
	}
	if errors.Is(err, credentials.ErrLocked) {
		return errVaultLocked
	}
	n.log.Error("notification credential of the host not stored", "error", err)
	return errNotifyCredentials
}

// dropCredentials removes the secret parts of a channel; what is not there is no failure.
func (n *hostNotify) dropCredentials(name string) {
	for _, cred := range []string{notifier.SecretName(name), notifier.KeyName(name)} {
		if err := n.creds.Delete(cred); err != nil && !errors.Is(err, credentials.ErrNotFound) {
			n.log.Warn("notification credential of the host not removed", "channel", name, "error", err)
		}
	}
}

func (s *server) notifyRemove(c *call) (any, error) {
	n, err := s.channels()
	if err != nil {
		return nil, err
	}
	var a control.NotifyNameArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.settings.Remove(a.Name); err != nil {
		if errors.Is(err, notifier.ErrNotFound) {
			return nil, errNoSuchChannel
		}
		n.log.Error("notification settings of the host not stored", "error", err)
		return nil, errNotifyUnreadable
	}
	n.dropCredentials(a.Name)
	return struct{}{}, nil
}

// notifyTest sends one test message from the host service and waits for the outcome. A failed delivery is
// answered with the error code of the notification kit and its message, redacted again.
func (s *server) notifyTest(c *call) (any, error) {
	n, err := s.channels()
	if err != nil {
		return nil, err
	}
	var a control.NotifyNameArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	ch, err := n.settings.Get(a.Name)
	switch {
	case errors.Is(err, notifier.ErrNotFound):
		return nil, errNoSuchChannel
	case err != nil:
		n.log.Error("notification settings of the host not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	ctx, cancel := context.WithTimeout(context.Background(), control.NotifyTestTimeout)
	defer cancel()
	if err := notifier.Send(ctx, n.test, n.creds, ch, notifier.TestMessage()); err != nil {
		if errors.Is(err, credentials.ErrLocked) {
			return nil, errVaultLocked
		}
		if errors.Is(err, notifier.ErrCredentials) {
			n.log.Error("notification credentials of the host not readable", "channel", ch.Name)
			return nil, errNotifyCredentials
		}
		return nil, control.NewError(notifier.ErrorCode(err), n.secrets.Apply(err.Error()))
	}
	return control.NotifyTestResult{Name: ch.Name, Type: ch.Type}, nil
}
