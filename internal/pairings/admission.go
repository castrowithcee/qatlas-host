package pairings

import (
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Waiting reports whether the host has not accepted a login of this instance yet.
func (p Pairing) Waiting() bool { return p.Admission != "" }

// Admit records at which time the host of p first accepted a login of this instance. From then on p is a pairing like any
// other.
func (s *Store) Admit(p Pairing, at time.Time) error {
	return s.change(func(d doc, _ currentKey) (doc, error) {
		for i, o := range d.Pairings {
			if samePairing(o, p) && o.Waiting() {
				d.Pairings[i].Admission, d.Pairings[i].PairedAt = "", at
			}
		}
		return d, nil
	})
}

// Import takes the pairings of list, each waiting for its admission, and returns for each one of the outcomes of
// control.DeviceImportHost. A pairing that stands is never changed. One that waits takes the state, the id, the role and
// the key of the list, never another way. may says which hosts are added when they are new. Without save nothing is
// written.
func (s *Store) Import(list []Pairing, may func(Pairing) bool, save bool) ([]string, error) {
	var out []string
	err := s.change(func(d doc, _ currentKey) (doc, error) {
		out = make([]string, len(list))
		changed := false
		for i, p := range list {
			at := slices.IndexFunc(d.Pairings, func(o Pairing) bool { return o.HostKeyFingerprint == p.HostKeyFingerprint })
			switch {
			case at >= 0 && d.Pairings[at].Waiting() && newAdmission(d.Pairings[at], p):
				o := &d.Pairings[at]
				o.ID, o.Role, o.Admission, o.KeyFingerprint, o.TryingKeyFingerprint = p.ID, p.Role, p.Admission, p.KeyFingerprint, ""
				out[i], changed = control.DeviceHostUpdated, true
			case at >= 0:
				out[i] = control.DeviceHostKept
			case slices.ContainsFunc(d.Pairings, func(o Pairing) bool { return sharesRoute(o, p) }):
				out[i] = control.DeviceHostConflict
			case !may(p):
				out[i] = control.DeviceHostSkipped
			default:
				d.Pairings = append(d.Pairings, p)
				out[i], changed = control.DeviceHostNew, true
			}
		}
		if !save || !changed {
			return d, ErrUnchanged
		}
		return d, nil
	})
	return out, err
}

// newAdmission reports whether the list knows with p something new of o, which waits. When the other control station did not
// reach the host, only another key is new.
func newAdmission(o, p Pairing) bool {
	if p.Admission == control.DeviceNotRead {
		return o.KeyFingerprint != p.KeyFingerprint
	}
	return o.ID != p.ID || o.Role != p.Role || o.Admission != p.Admission || o.KeyFingerprint != p.KeyFingerprint
}

// sharesRoute reports whether a way of a leads where a way of b does.
func sharesRoute(a, b Pairing) bool {
	return a.Address != "" && a.Address == b.Address && a.Port == b.Port || a.Relay != nil && b.Relay != nil && *a.Relay == *b.Relay
}
