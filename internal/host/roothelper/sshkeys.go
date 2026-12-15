package roothelper

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/host/rootresult"
)

// The answers live in rootresult, which the wire protocol reads without this package.
type (
	SSHKey  = rootresult.SSHKey
	SSHKeys = rootresult.SSHKeys
)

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
