package roothelper

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/host/rootresult"
)

// The answers live in rootresult, which the wire protocol reads without this package.
type (
	Admin  = rootresult.Admin
	Admins = rootresult.Admins
)

// admins lists who can still log in as an administrator, so that no proposal of qhost locks the last one out.
func (h *Helper) admins(_ context.Context, raw json.RawMessage) (any, error) {
	if len(raw) > 0 && decodeStrict(raw, &struct{}{}) != nil {
		return nil, errInvalid
	}
	users, err := h.Host.Users()
	if err != nil {
		return nil, err
	}
	res := Admins{Admins: []Admin{}}
	for _, u := range users {
		if !u.Admin || !u.Enabled || u.Expired == nil || *u.Expired {
			continue
		}
		a := Admin{Name: u.Name, Password: u.Locked != nil && !*u.Locked}
		for _, k := range u.SSHKeys {
			a.Keys = append(a.Keys, k.Fingerprint)
		}
		res.Admins = append(res.Admins, a)
	}
	return res, nil
}
