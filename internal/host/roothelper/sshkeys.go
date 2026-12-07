package roothelper

import (
	"context"
	"encoding/json"
)

// SSHKey is one key a user may log in with. It never carries the key itself.
type SSHKey struct {
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
}

// SSHKeys is the result of ssh-keys, in the order of passwd and of each file.
type SSHKeys struct {
	Keys []SSHKey `json:"keys"`
	// Unreadable names the users whose authorized_keys could not be read safely, such as one behind a link.
	Unreadable []string `json:"unreadable"`
	// Truncated says that the list ends early and is not complete.
	Truncated bool `json:"truncated"`
}

const maxKeys = 10000

func (h *Helper) sshKeys(_ context.Context, raw json.RawMessage) (any, error) {
	if len(raw) > 0 && decodeStrict(raw, &struct{}{}) != nil {
		return nil, errInvalid
	}
	users, err := h.Host.AuthorizedKeys()
	if err != nil {
		return nil, err
	}
	res := SSHKeys{Keys: []SSHKey{}, Unreadable: []string{}}
	for _, u := range users {
		if u.Keys == nil {
			res.Unreadable = append(res.Unreadable, u.Name)
			continue
		}
		for _, k := range u.Keys {
			if len(res.Keys) == maxKeys {
				res.Truncated = true
				return res, nil
			}
			res.Keys = append(res.Keys, SSHKey{User: u.Name, Fingerprint: k.Fingerprint})
		}
	}
	return res, nil
}
