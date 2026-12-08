package hostservice

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// redeemState lets one redemption run at a time, so the key of the instance is made once and the list of pairings
// is changed by one request.
type redeemState struct{ mu sync.Mutex }

// controlRedeem couples this host to the host that made the token, as a control station. It checks the form and the
// end of the token with the clock of this host, makes the key of the instance on first use, connects, and keeps
// the pairing only after the other host registered the key. The token and the keys are never logged or kept; the
// entry of the action log names the id of the station and the result.
func (s *server) controlRedeem(c *call) (any, error) {
	var a control.RedeemArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	tok, err := pairtoken.Decode(a.Token)
	if err != nil {
		return nil, control.NewError(control.CodeTokenInvalid, err.Error()+"; copy the whole token again from the host")
	}
	if !control.ValidStationID(tok.ID) {
		return nil, control.NewError(control.CodeTokenInvalid, "the token holds an id that is not valid")
	}
	c.station = tok.ID
	if tok.Expired(s.now()) {
		return nil, control.NewError(control.CodeTokenExpired, "the invitation ended at "+tok.Expires.UTC().Format("2006-01-02 15:04:05")+" UTC by the clock of this host")
	}
	s.redeem.mu.Lock()
	defer s.redeem.mu.Unlock()
	signer, err := pairings.LoadOrCreateKey(s.stateDir)
	if err != nil {
		return nil, s.redeemInternal("the key of this instance cannot be used", err)
	}
	store, err := pairings.Open(s.stateDir)
	if err != nil {
		return nil, s.redeemInternal("the list of pairings cannot be used", err)
	}
	id, err := pairclient.Redeem(context.Background(), tok, signer.PublicKey(), pairclient.Limit)
	if err != nil {
		var ce *control.Error
		if errors.As(err, &ce) {
			return nil, ce
		}
		return nil, s.redeemInternal("the pairing failed", err)
	}
	p := pairings.Pairing{Address: tok.Address, Port: tok.Port, HostKeyType: tok.HostKeyType, HostKeyFingerprint: tok.HostKeyFingerprint,
		ID: id, Role: tok.Role, PairedAt: s.now().UTC()}
	if err := store.Add(p); err != nil {
		s.log.Error("the pairing stands on the other host but cannot be kept", "station", id, "error", err.Error())
		return nil, control.NewError(control.CodePairUnclear, "the other host registered this instance, but this host could not keep the pairing")
	}
	return control.RedeemResult{Address: p.Address, Port: p.Port, ID: id, Role: p.Role, KeyType: p.HostKeyType, Fingerprint: p.HostKeyFingerprint}, nil
}

// redeemInternal logs the cause and returns the fixed answer of an internal error.
func (s *server) redeemInternal(what string, err error) error {
	s.log.Error(what, slog.String("error", err.Error()))
	return control.NewError(control.CodeInternal, what+"; see the log of the host service")
}
