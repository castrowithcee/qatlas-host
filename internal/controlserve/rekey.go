package controlserve

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// rekeyAnswer answers the question control.StationRekeyCommand, such as
// {"v":1,"question":"station.rekey","key":"ssh-ed25519 AAAA..."}, with {"id":"<id>","fingerprint":"SHA256:..."} as
// the result once the host holds the new key in place of the old one.
func rekeyAnswer(ctx context.Context, key *string, rekey Register) control.Response {
	if key == nil {
		return failure(control.CodeBadKey, control.ErrBadKey().Message)
	}
	return registerKey(ctx, *key, rekey, rekeyMessage)
}

func rekeyMessage(code string) string {
	switch code {
	case control.CodeBadKey:
		return control.ErrBadKey().Message
	case control.CodeNotRekeyable:
		return control.ErrNotRekeyable().Message
	case control.CodeNotAllowed:
		return control.ErrNotAllowed().Message
	}
	return "the host could not swap the key"
}
