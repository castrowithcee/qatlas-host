package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// The root helper answers more than one answer frame of the service holds, so the service passes on at most this
// many events and keys and sets truncated for the rest.
const (
	maxHelperEvents     = 1000
	maxHelperKeys       = 2000
	maxHelperUnreadable = 1000
	maxHelperBans       = 5000
	// defaultAuthLookback is how far back auth.events reads without a since.
	defaultAuthLookback = 24 * time.Hour
)

const helperNextStep = " Run 'sudo qhost update migrate' to set up the root helper, then run the command again."

// helperKnownCodes are the codes of the helper that the service passes on, as the last part of its own code.
var helperKnownCodes = map[string]bool{
	roothelper.CodeUnknownTask: true, roothelper.CodeInvalidRequest: true, roothelper.CodeFailed: true, roothelper.CodeRefused: true,
}

// helperContext bounds one run of the helper.
func helperContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), roothelper.Timeout+5*time.Second)
}

// helperError turns a failed run of the helper into the error of the request. The entry of the action log
// carries its code and the client sees a fixed message, never text the helper or the system produced.
func (s *server) helperError(err error) error {
	var he *roothelper.Error
	var op *net.OpError
	switch {
	case errors.As(err, &he):
		if he.Code == roothelper.CodeInvalidRequest {
			return control.NewError(control.CodeBadRequest, "the root helper refused the arguments; since must lie within the last 31 days")
		}
		code := roothelper.CodeFailed
		if helperKnownCodes[he.Code] {
			code = he.Code
		}
		return control.NewError("helper-"+code, "the root helper could not serve the request ("+code+")")
	case errors.As(err, &op) && op.Op == "dial":
		s.log.Warn("the root helper cannot be reached", "error", err.Error())
		return control.NewError(control.CodeHelperUnavailable, "the root helper cannot be reached."+helperNextStep)
	}
	s.log.Warn("the root helper failed", "error", err.Error())
	return control.NewError(control.CodeHelperFailed, "the root helper failed")
}

// helperSince is the time of the request, 24 hours back by default.
func (s *server) helperSince(c *call) (time.Time, error) {
	var a control.HostAuthEventsArgs
	if len(c.args) > 0 && json.Unmarshal(c.args, &a) != nil {
		return time.Time{}, badRequest()
	}
	now := time.Now()
	if s.now != nil {
		now = s.now()
	}
	since := now.Add(-defaultAuthLookback)
	if a.Since != "" {
		t, err := time.Parse(time.RFC3339, a.Since)
		if err != nil {
			return time.Time{}, badRequest()
		}
		since = t
	}
	return since, nil
}

// authEvents reads the logins since the time of the request.
func (s *server) authEvents(c *call) (any, error) {
	since, err := s.helperSince(c)
	if err != nil {
		return nil, err
	}
	ctx, cancel := helperContext()
	defer cancel()
	res, err := s.helper.AuthEvents(ctx, since)
	if err != nil {
		return nil, s.helperError(err)
	}
	if len(res.Events) > maxHelperEvents {
		res.Events, res.Truncated = res.Events[:maxHelperEvents], true
	}
	for i := range res.Events {
		e := &res.Events[i]
		e.User, e.From, e.Fingerprint = maskText(e.User), maskText(e.From), maskText(e.Fingerprint)
	}
	return res, nil
}

// alertsRead answers with the kills for lack of memory the watch saw in the last day. It never asks the root
// helper: the watch is the only place that does.
func (s *server) alertsRead(c *call) (any, error) {
	res := control.HostAlertsResult{OOM: []roothelper.OOMEvent{}}
	if s.alerts != nil {
		res.OOM = s.alerts.recentKills()
		maskOOM(res.OOM)
	}
	if c.forStation {
		return res.ForStation(), nil
	}
	if s.backup != nil {
		res.BackupNotice = s.backup.view().Notice
	}
	return res, nil
}

// maskOOM replaces what a terminal would act on in the text of the kernel's entries.
func maskOOM(events []roothelper.OOMEvent) {
	for i := range events {
		events[i].Program, events[i].Service = maskText(events[i].Program), maskText(events[i].Service)
	}
}

// sshKeys reads the fingerprints of the SSH keys of the local users.
func (s *server) sshKeys(c *call) (any, error) {
	if len(c.args) > 0 && string(c.args) != "null" && string(c.args) != "{}" {
		return nil, badRequest()
	}
	ctx, cancel := helperContext()
	defer cancel()
	res, err := s.helper.SSHKeys(ctx)
	if err != nil {
		return nil, s.helperError(err)
	}
	if len(res.Keys) > maxHelperKeys {
		res.Keys, res.Truncated = res.Keys[:maxHelperKeys], true
	}
	if len(res.Unreadable) > maxHelperUnreadable {
		res.Unreadable, res.Truncated = res.Unreadable[:maxHelperUnreadable], true
	}
	for i := range res.Keys {
		res.Keys[i].User, res.Keys[i].Fingerprint = maskText(res.Keys[i].User), maskText(res.Keys[i].Fingerprint)
	}
	for i := range res.Unreadable {
		res.Unreadable[i] = maskText(res.Unreadable[i])
	}
	return res, nil
}

// maskText replaces what a terminal would act on, as the answer of the helper is foreign data.
func maskText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, strings.ToValidUTF8(s, "?"))
}
