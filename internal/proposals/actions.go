package proposals

import (
	"bytes"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// NormalizeNotifyTest checks the content of a notify-test proposal: a name of the shape valid accepts, of a
// channel that exists now according to known. It sends nothing and reaches no network.
func NormalizeNotifyTest(kind string, content json.RawMessage, valid func(string) bool, known func(string) (bool, error)) (any, *control.Error) {
	name, err := channelName(kind, content, valid, known)
	if err != nil {
		return nil, err
	}
	return control.ProposalNotifyTest{Name: name}, nil
}

// NormalizeNotifyRemove checks the content of a notify-remove proposal like NormalizeNotifyTest does for a test.
// It removes nothing.
func NormalizeNotifyRemove(kind string, content json.RawMessage, valid func(string) bool, known func(string) (bool, error)) (any, *control.Error) {
	name, err := channelName(kind, content, valid, known)
	if err != nil {
		return nil, err
	}
	return control.ProposalNotifyRemove{Name: name}, nil
}

// channelName decodes a content with the field name only and checks the channel it names.
func channelName(kind string, content json.RawMessage, valid func(string) bool, known func(string) (bool, error)) (string, *control.Error) {
	var c struct {
		Name string `json:"name"`
	}
	if err := DecodeStrict(content, &c); err != nil {
		return "", Invalid("the content of a %s proposal must be a JSON object with the field name only", kind)
	}
	if !valid(c.Name) {
		return "", Invalid("the channel name is not valid")
	}
	exists, err := known(c.Name)
	if err != nil {
		return "", control.NewError(control.CodeInternal, "internal error")
	}
	if !exists {
		return "", control.NewError(control.CodeNoSuchChannel, "there is no channel of this name")
	}
	return c.Name, nil
}

// NormalizeNoMembers checks the content of a proposal whose kind takes no member: an empty JSON object.
func NormalizeNoMembers(kind string, content json.RawMessage) *control.Error {
	var members struct{}
	if err := DecodeStrict(content, &members); err != nil || !bytes.HasPrefix(bytes.TrimSpace(content), []byte("{")) {
		return Invalid("the content of a %s proposal must be the empty JSON object {}", kind)
	}
	return nil
}
