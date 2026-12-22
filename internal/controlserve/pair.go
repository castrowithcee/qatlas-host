package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// PairTimeout bounds the answer of the host service to a pairing or a swap of the key, which waits for a run of the
// root helper.
const PairTimeout = 3 * time.Minute

// PairRequest is the one line a control station sends to the forced command of its invitation, such as
// {"v":1,"key":"ssh-ed25519 AAAA..."}: its permanent public key as a line of authorized_keys writes it, without a
// comment. The answer is one line too: {"v":1,"ok":true,"result":{"id":"<id>"}} or {"v":1,"error":{...}}. Escrow is
// the recipient the station wants the backup keys of the host encrypted to. A station that names one also gets
// "escrow":true in the result when the host took it. A host of an earlier release answers the field with
// control.CodeBadRequest and keeps the invitation. Voucher, of stationorder.Vouch, comes only with a token of an invitation
// that allows the station actions without an approval; the host keeps it beside the key and checks it when an order runs.
type PairRequest struct {
	V      int    `json:"v"`
	Key    string `json:"key"`
	Escrow string `json:"escrow,omitempty"`
	// Voucher is empty for none.
	Voucher string `json:"voucher,omitempty"`
}

// RegisterPair is Register for a pairing; recipient and voucher are those of the PairRequest, empty for none.
type RegisterPair func(ctx context.Context, key, recipient, voucher string) (json.RawMessage, error)

// Register hands the base64 blob of the ssh-ed25519 key of the station to the host service and returns its result.
// A refusal of the service is a *control.Error.
type Register func(ctx context.Context, key string) (json.RawMessage, error)

// Pair reads one PairRequest from in, registers its key and writes one answer to out. It returns only an error of
// writing out.
func Pair(ctx context.Context, in io.Reader, out io.Writer, register RegisterPair) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lines := make(chan line, 1)
	go read(ctx, in, MaxPairLineBytes, lines)
	idle := time.NewTimer(IdleTimeout)
	defer idle.Stop()
	var l line
	select {
	case <-ctx.Done():
		return write(out, failure(CodeLimit, "the session ended before a key arrived"))
	case <-idle.C:
		return write(out, failure(CodeLimit, "no key arrived in time"))
	case l = <-lines:
	}
	switch {
	case errors.Is(l.err, control.ErrTooLarge):
		return write(out, failure(control.CodeTooLarge, "the request is too large"))
	case l.err != nil:
		return write(out, failure(control.CodeBadRequest, "the request is incomplete"))
	}
	return write(out, pairAnswer(ctx, l.raw, register))
}

// pairAnswer answers one request line of a pairing.
func pairAnswer(ctx context.Context, raw []byte, register RegisterPair) control.Response {
	var req PairRequest
	if control.DecodeStrict(raw, &req) != nil || (req.Escrow != "" && !keyescrow.ValidRecipient(req.Escrow)) ||
		(req.Voucher != "" && !stationkeys.ValidVoucher(req.Voucher)) {
		return failure(control.CodeBadRequest, "the request is not a valid pairing")
	}
	if req.V != control.Version {
		return failure(control.CodeVersion, fmt.Sprintf("the protocol version is not supported; this host speaks version %d", control.Version))
	}
	return registerKey(ctx, req.Key, func(ctx context.Context, key string) (json.RawMessage, error) {
		return register(ctx, key, req.Escrow, req.Voucher)
	}, pairMessage)
}

// registerKey hands the blob of key, an ssh-ed25519 public key without a comment, to register and answers with its
// result, or with the code of its refusal and the message of that code.
func registerKey(ctx context.Context, key string, register Register, message func(code string) string) control.Response {
	blob, ok := strings.CutPrefix(key, "ssh-ed25519 ")
	if !ok || !stationkeys.ValidEd25519(blob) {
		return failure(control.CodeBadKey, control.ErrBadKey().Message)
	}
	ctx, cancel := context.WithTimeout(ctx, PairTimeout)
	defer cancel()
	result, err := register(ctx, blob)
	var refused *control.Error
	switch {
	case errors.As(err, &refused):
		// Only the fixed code passes; the message is ours.
		return failure(codeOf(refused.Code), message(refused.Code))
	case err != nil:
		return failure(CodeUnavailable, "the host service is not available")
	}
	return control.Response{V: control.Version, OK: true, Result: result}
}

func pairMessage(code string) string {
	switch code {
	case control.CodeNoInvitation:
		return control.ErrNoInvitation().Message
	case control.CodeBadKey:
		return control.ErrBadKey().Message
	}
	return "the host could not register the key"
}
