package stationquery

import (
	"context"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationdial"
)

// The reasons a swap stays open, besides those of Query.
const (
	// ReasonRefused: the host refused the swap; SwapResult.Code names its code.
	ReasonRefused Reason = "refused"
	// ReasonUnclear: the new key was sent, but no valid answer came, the answer named another key or station, or
	// the host did not take the new key afterwards. The host holds the old or the new key.
	ReasonUnclear Reason = "unclear"
	// ReasonNotSaved: this instance could not keep that it was about to send the new key, so it sent nothing.
	ReasonNotSaved Reason = "not-saved"
)

// swapAnswerLimit bounds the answer of the host to a swap, which waits for its root helper.
const swapAnswerLimit = controlserve.PairTimeout + 10*time.Second

// SwapLimit bounds one swap: the logins, the answer of the host and the login with the new key.
const SwapLimit = Limit + swapAnswerLimit + Limit

// SwapResult is what one swap learned. Holds is the fingerprint of the key the host accepted at the login, empty
// when it accepted none. Trying is the new key when it was sent and the host did not confirm it, so the host may
// hold it. Reason and Code are set when the swap is not done.
type SwapResult struct {
	Swapped bool
	Holds   string
	Trying  string
	Reason  Reason
	Code    string
	// Detail is what qrelay said, as in Result.
	Detail string
}

// Swap moves the host of p to the current key of keys through the forced command of this station. It logs in with
// the key the pairing holds, then with the one of an earlier unclear swap, then with the current key, and goes on
// with the first the host accepts. With the current key the swap happened already and a status question confirms
// it. With another key it calls beforeSend, which must keep that the host may hold the current key from now on,
// sends the public half of the current key and nothing else, checks the fingerprint and station the host answers
// and logs in with the current key to confirm. It never returns an error: a swap that does not end is a result.
func Swap(ctx context.Context, p pairings.Pairing, keys pairings.Keys, beforeSend func(holds string) error) SwapResult {
	current := pairings.Fingerprint(keys.Current)
	first, cancel := context.WithTimeout(ctx, Limit+swapAnswerLimit)
	defer cancel()
	conn, fp, err := login(first, p, keys)
	if err != nil {
		reason, detail := failed(first, err)
		return SwapResult{Reason: reason, Detail: detail}
	}
	defer conn.Close()
	if fp == current {
		if err := confirm(conn.Client); err != nil {
			return SwapResult{Reason: reasonOf(first, err)}
		}
		return SwapResult{Swapped: true, Holds: current}
	}
	res := send(first, conn.Client, p, fp, keys.Current, beforeSend)
	if res.Reason != "" {
		return res
	}
	return confirmNew(ctx, p, keys.Current, res)
}

// login logs in to the host of p with the first of candidates the host accepts and returns its fingerprint. A login
// sends no question, so a key the host does not accept costs nothing but the try.
func login(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (conn *stationdial.Conn, fp string, err error) {
	for _, fp := range candidates(p, pairings.Fingerprint(keys.Current)) {
		signer := keys.Find(fp)
		if signer == nil {
			continue
		}
		conn, err := dial(ctx, p, signer)
		if err == nil {
			return conn, fp, nil
		}
		if reasonOf(ctx, err) != ReasonRejected {
			return nil, "", err
		}
	}
	return nil, "", reasonError(ReasonRejected)
}

// candidates are the fingerprints of the keys to log in with, in order and each once.
func candidates(p pairings.Pairing, current string) []string {
	var out []string
	for _, fp := range []string{p.KeyFingerprint, p.TryingKeyFingerprint, current} {
		if fp != "" && !slices.Contains(out, fp) {
			out = append(out, fp)
		}
	}
	return out
}

// send asks the host, logged in with the key holds, to take next in its place. A result without a reason means the
// host answered that it holds next.
func send(ctx context.Context, client *ssh.Client, p pairings.Pairing, holds string, next ssh.Signer, beforeSend func(string) error) SwapResult {
	sh, err := openShell(client)
	if err != nil {
		return SwapResult{Holds: holds, Reason: reasonOf(ctx, err)}
	}
	defer sh.close()
	if beforeSend(holds) != nil {
		return SwapResult{Holds: holds, Reason: ReasonNotSaved}
	}
	unclear := SwapResult{Holds: holds, Trying: pairings.Fingerprint(next), Reason: ReasonUnclear}
	key := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(next.PublicKey())))
	resp, err := exchange(sh.in, sh.br, controlserve.Request{V: control.Version, Question: control.StationRekeyCommand, Key: &key})
	switch {
	case err != nil:
		return unclear
	case !resp.OK && resp.Error != nil && len(resp.Result) == 0:
		unclear.Reason, unclear.Code = ReasonRefused, pairclient.Clean(resp.Error.Code)
		return unclear
	case !resp.OK || resp.Error != nil || len(resp.Result) == 0:
		return unclear
	}
	var r control.StationRekeyResult
	if control.DecodeStrict(resp.Result, &r) != nil || r.ID != p.ID || r.Fingerprint != unclear.Trying {
		return unclear
	}
	unclear.Reason = ""
	return unclear
}

// confirmNew logs in with the new key after the host answered that it holds it.
func confirmNew(ctx context.Context, p pairings.Pairing, next ssh.Signer, sent SwapResult) SwapResult {
	ctx, cancel := context.WithTimeout(ctx, Limit)
	defer cancel()
	conn, err := dial(ctx, p, next)
	if err == nil {
		defer conn.Close()
		err = confirm(conn.Client)
	}
	if err != nil {
		sent.Reason = ReasonUnclear
		return sent
	}
	return SwapResult{Swapped: true, Holds: sent.Trying}
}

// confirm asks the status question; any valid answer, a refusal too, shows the login works.
func confirm(client *ssh.Client) error {
	sh, err := openShell(client)
	if err != nil {
		return err
	}
	defer sh.close()
	_, err = roundTrip(sh.in, sh.br, control.StatusCommand)
	return err
}
