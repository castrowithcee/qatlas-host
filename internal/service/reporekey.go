package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostkey"
)

// changedProbe answers a probe of a host that is pinned with another key, for the caller that asked for it.
func (s *repoService) changedProbe(host, port string, key hostkey.Key) (any, error) {
	s.hostMu.Lock()
	pinned, err := hostkey.PinnedFingerprints(s.knownHosts(), host, port)
	s.hostMu.Unlock()
	if err != nil {
		return nil, err
	}
	if len(pinned) == 0 {
		return nil, changedKeyError(host, port)
	}
	return control.RepoProbeResult{
		Host: host, Port: port, KeyType: key.Type, PublicKey: key.Authorized, Fingerprint: key.Fingerprint,
		Changed: true, PinnedFingerprint: pinned[0],
	}, nil
}

// boundRemote reports whether a remote source of the instance has exactly this address. Rekey only ever
// touches the host of a source that is entered already.
func (s *repoService) boundRemote(url string) bool {
	for _, src := range s.set.sources() {
		if src.conf.Kind != kindLocal && src.conf.URL == url {
			return true
		}
	}
	return false
}

func (s *repoService) handleRekey(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.RepoRekeyArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	host, port, err := targetOf(a.URL)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(checkFingerprint(a.From), checkFingerprint(a.To)); err != nil {
		return nil, control.NewError(control.CodeInvalid, "both fingerprints must be SHA256:... values")
	}
	if a.From == a.To {
		return nil, control.NewError(control.CodeInvalid, "the old and the new fingerprint are the same")
	}
	if !s.boundRemote(a.URL) {
		return nil, control.NewError(control.CodeNoSuchSource, "no bound source has this address")
	}
	// The server is asked again and the file is read again under the lock: only keys that match the state now
	// are exchanged.
	key, err := s.probeHost(ctx, host, port)
	if err != nil {
		return nil, err
	}
	if key.Fingerprint != a.To {
		return nil, control.NewError(control.CodeHostKey,
			"the host key presented now is not the confirmed new one; nothing was replaced")
	}
	s.hostMu.Lock()
	backup, err := hostkey.Replace(s.knownHosts(), host, port, a.From, key)
	s.hostMu.Unlock()
	if errors.Is(err, hostkey.ErrNotPinned) {
		return nil, control.NewError(control.CodeHostKey,
			"the pinned host key is not the given old one; nothing was replaced")
	}
	if err != nil {
		return nil, err
	}
	return control.RepoRekeyResult{Host: host, Port: port, From: a.From, To: a.To, Backup: backup}, nil
}
