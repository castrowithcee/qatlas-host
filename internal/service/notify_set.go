package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// changedChannel is the stored channel c with the settings the arguments name. Secrets are not part of it.
func changedChannel(c notifier.Channel, a control.NotifySetArgs) notifier.Channel {
	if len(a.Events) > 0 {
		c.Events = a.Events
		// An event list that is not valid is left for Validate to refuse.
		if ev, err := notifier.NormalizeEvents(c.Events); err == nil {
			c.Events = ev
			if len(a.ImmediateEvents) == 0 {
				c.ImmediateEvents = slices.DeleteFunc(slices.Clone(c.ImmediateEvents), func(e string) bool { return !c.Subscribes(e) })
			}
		}
	}
	setString := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	setString(&c.Host, a.Host)
	setString(&c.Security, a.Security)
	setString(&c.User, a.User)
	setString(&c.From, a.From)
	setString(&c.ChatID, a.ChatID)
	setString(&c.BaseURL, a.BaseURL)
	if a.Port != 0 {
		c.Port = a.Port
	}
	if len(a.To) > 0 {
		c.To = a.To
	}
	if a.SendLogs != nil {
		c.SendLogs = *a.SendLogs
	}
	if len(a.ImmediateEvents) > 0 {
		c.ImmediateEvents = a.ImmediateEvents
	}
	return c.WithLook(a.SenderName, a.AccentColor, a.Footer, a.Logo, a.ClearLogo)
}

// handleSet changes the non-secret settings of an existing channel and leaves its credentials alone.
func (n *notifyService) handleSet(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.NotifySetArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	old, err := n.settings.Get(a.Name)
	switch {
	case errors.Is(err, notifier.ErrNotFound):
		return nil, errNoSuchChannel
	case err != nil:
		n.log.Error("notification settings not readable", "error", err)
		return nil, errNotifyUnreadable
	}
	// A login needs a password, which only notify.add can store.
	if a.User != "" && old.User == "" {
		return nil, control.NewError(control.CodeInvalid, "a user cannot be added to a channel without one: its password cannot be set; remove the channel and add it again")
	}
	if a.ClearLogo && len(a.Logo) > 0 {
		return nil, control.NewError(control.CodeInvalid, "a logo cannot be set and removed together")
	}
	c, err := notifier.Validate(changedChannel(old, a), nil)
	var ie *notifier.InvalidError
	if err != nil {
		if errors.As(err, &ie) {
			return nil, control.NewError(control.CodeInvalid, ie.Text)
		}
		return nil, control.NewError(control.CodeInvalid, "the channel is not valid")
	}
	if err := n.storeLogo(c.Name, a.Logo); err != nil {
		return nil, err
	}
	if err := n.settings.Replace(c); err != nil {
		if errors.Is(err, notifier.ErrNotFound) {
			return nil, errNoSuchChannel
		}
		n.log.Error("notification settings not stored", "error", err)
		return nil, errNotifyUnreadable
	}
	if !c.Logo {
		n.dropLogo(c.Name)
	}
	return channelInfo(c), nil
}
