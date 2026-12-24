// Package station is what a control station does with the hosts it is coupled to: it redeems a token, swaps its key,
// groups the hosts, sends proposals, leads the handover of stacks and shows the backup keys it keeps. It knows neither where the state lies nor who
// asks, so the host service and a person's own control station share it.
package station

import (
	"context"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// Station is one control station.
type Station struct {
	// Hosts asks the coupled hosts. Its storage, its lock and its log are those of the station.
	Hosts *hostwatch.Watch
	Now   func() time.Time
	// Internal returns the answer for an error of the station itself, where what says what failed.
	Internal func(what string, err error) error

	// Background says that RunMoves runs, so the moves of stacks go on without a caller.
	Background bool
	// MoveTimer makes the waits of RunMoves; nil is time.After.
	MoveTimer func(time.Duration) <-chan time.Time

	transfers transfers
	moves     moveLoop
}

// ReadToken decodes the token of an invitation and checks its form.
func ReadToken(text string) (pairtoken.Token, error) {
	tok, err := pairtoken.Decode(text)
	if err != nil {
		return pairtoken.Token{}, control.NewError(control.CodeTokenInvalid, err.Error()+"; copy the whole token again from the host")
	}
	if !control.ValidStationID(tok.ID) {
		return pairtoken.Token{}, control.NewError(control.CodeTokenInvalid, "the token holds an id that is not valid")
	}
	return tok, nil
}

// Redeem couples this station to the host that made tok. It checks the end of the token with the clock of this host,
// makes the keys of the instance on first use, connects, and keeps the pairing only after the other host registered the
// key. The token and the keys are never logged or kept. The ways are those of a.
func (s *Station) Redeem(ctx context.Context, tok pairtoken.Token, a control.RedeemArgs) (control.RedeemResult, error) {
	var none control.RedeemResult
	relay, err := relayOf(a)
	if err != nil {
		return none, err
	}
	if a.RelayOnly {
		tok.Address, tok.Port = "", 0
	}
	if tok.Expired(s.Now()) {
		return none, control.NewError(control.CodeTokenExpired, "the invitation ended at "+tok.Expires.UTC().Format("2006-01-02 15:04:05")+" UTC by the clock of this host")
	}
	s.Hosts.KeyMu.Lock()
	defer s.Hosts.KeyMu.Unlock()
	signer, err := pairings.LoadOrCreateKey(s.Hosts.Files)
	if err != nil {
		return none, s.Internal("the key of this instance cannot be used", err)
	}
	escrow, err := pairings.LoadOrCreateEscrowKey(s.Hosts.Files)
	if err != nil {
		return none, s.Internal("the key for the backup keys of other hosts cannot be used", err)
	}
	paired, err := pairclient.Redeem(ctx, tok, relay, signer.PublicKey(), escrow.Recipient(), pairclient.Limit)
	if err != nil {
		var ce *control.Error
		if errors.As(err, &ce) {
			return none, ce
		}
		return none, s.Internal("the pairing failed", err)
	}
	p := pairings.Pairing{Address: tok.Address, Port: tok.Port, Relay: relay, HostKeyType: tok.HostKeyType, HostKeyFingerprint: tok.HostKeyFingerprint,
		ID: paired.ID, Role: tok.Role, PairedAt: s.Now().UTC(), KeyFingerprint: pairings.Fingerprint(signer)}
	if err := pairings.Open(s.Hosts.Files).Add(p); err != nil {
		s.Hosts.Log.Error("the pairing stands on the other host but cannot be kept", "station", paired.ID, "error", err.Error())
		return none, control.NewError(control.CodePairUnclear, "the other host registered this instance, but this host could not keep the pairing")
	}
	return control.RedeemResult{Name: stationquery.Name(p), Address: p.Address, Port: p.Port, Relay: a.Relay, ID: p.ID, Role: p.Role, KeyType: p.HostKeyType,
		Fingerprint: p.HostKeyFingerprint, KeepsBackupKeys: paired.KeepsBackupKeys}, nil
}

// Rekey makes a new key of this instance, keeps it with every older key a coupled host still holds, and moves each
// coupled host to it. A host that is not moved now stays open until a round or a later swap moves it.
func (s *Station) Rekey() (control.RekeyResult, error) {
	s.Hosts.KeyMu.Lock()
	defer s.Hosts.KeyMu.Unlock()
	keys, err := pairings.Rotate(s.Hosts.Files)
	if err != nil {
		return control.RekeyResult{}, s.Internal("the new key cannot be kept, nothing was sent", err)
	}
	list, err := pairings.Open(s.Hosts.Files).List()
	if err != nil {
		return control.RekeyResult{}, s.Internal("the list of pairings cannot be used", err)
	}
	results := s.Hosts.SwapOpen(keys, list)
	res := control.RekeyResult{Fingerprint: pairings.Fingerprint(keys.Current), Hosts: []control.RekeyHost{}}
	for _, p := range list {
		r := results[hostwatch.Key(p)]
		res.Hosts = append(res.Hosts, control.RekeyHost{Name: stationquery.Name(p), StationID: p.ID, Fingerprint: p.HostKeyFingerprint,
			Swapped: r.Swapped, Reason: string(r.Reason), Code: r.Code, Detail: r.Detail, Direct: p.Address != ""})
		if p.Waiting() {
			res.Hosts[len(res.Hosts)-1].Reason = control.HostWaiting
		}
	}
	return res, nil
}
