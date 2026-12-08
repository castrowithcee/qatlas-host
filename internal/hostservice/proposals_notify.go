package hostservice

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// channelKnown tells whether a channel of the host has this name.
func (s *server) channelKnown(name string) (bool, error) {
	n, err := s.channels()
	if err != nil {
		return false, err
	}
	if _, err := n.settings.Get(name); err != nil {
		if errors.Is(err, notifier.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// normalizeNotifyProposal checks a proposal of kind ProposalKindHostNotifyChannel like notify.add checks a
// channel, without secret parts, and stores it with the defaults of its type written out. A member that carries
// a secret part is refused by name, before any other check. A name that is taken is refused. It reaches no
// network.
func normalizeNotifyProposal(content json.RawMessage, known func(string) (bool, error)) (any, *control.Error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(content, &members); err != nil {
		return nil, proposals.Invalid("the content of a %s proposal must be a JSON object", control.ProposalKindHostNotifyChannel)
	}
	for _, f := range control.ProposalNotifySecretFields {
		if _, named := members[f]; named {
			return nil, proposals.Invalid("a proposal cannot carry a secret part of a channel; the person who approves enters it")
		}
	}
	var c control.ProposalNotifyChannel
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, proposals.Invalid("the content of a %s proposal must be a JSON object with the fields name, type, events, "+
			"host, port, security, user, from, to, chat_id and base_url only", control.ProposalKindHostNotifyChannel)
	}
	ch, err := notifier.ValidateHost(addedChannel(control.NotifyAddArgs{Name: c.Name, Type: c.Type, Events: c.Events, Host: c.Host,
		Port: c.Port, Security: c.Security, User: c.User, From: c.From, To: c.To, ChatID: c.ChatID, BaseURL: c.BaseURL}), nil)
	if err != nil {
		var ie *notifier.InvalidError
		if errors.As(err, &ie) {
			return nil, proposals.Invalid("%s", proposals.Printable(ie.Text))
		}
		return nil, proposals.Invalid("the channel is not valid")
	}
	if exists, err := known(ch.Name); err != nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	} else if exists {
		return nil, proposals.Invalid("a channel of this name exists; remove it first")
	}
	return control.ProposalNotifyChannel{Name: ch.Name, Type: ch.Type, Events: ch.Events, Host: ch.Host, Port: ch.Port,
		Security: ch.Security, User: ch.User, From: ch.From, To: ch.To, ChatID: ch.ChatID, BaseURL: ch.BaseURL}, nil
}
