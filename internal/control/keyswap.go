package control

import "time"

// ControlRekeyCommand swaps the key of this host as a control station: the host service makes a new key, keeps it
// with every older key a coupled host still holds, and has each coupled host that does not hold the new key take
// it in place of its old one over the forced command of the station. Only root may send it. It takes no arguments.
const ControlRekeyCommand = "control.rekey"

// RekeyResult answers ControlRekeyCommand with the fingerprint of the new key and the outcome on each coupled host,
// in the order of the pairings.
type RekeyResult struct {
	Fingerprint string      `json:"fingerprint"`
	Hosts       []RekeyHost `json:"hosts"`
}

// RekeyHost is the outcome of the swap on one coupled host. Swapped is true when the host holds the new key. Else
// the swap stays open and Reason is a fixed word: one of the reasons of an unreachable host (no-connection,
// host-key, rejected, invalid-answer, timeout or a CodeRelay constant, with what qrelay said in Detail), refused with the code of the host in Code, unclear when the key was
// sent without a clear answer, not-saved when nothing was sent because this host could not keep its state, or HostWaiting
// for a host that has not admitted this one yet: it was not asked, keeps the older key and is moved after its admission.
type RekeyHost struct {
	Name        string `json:"name"`
	StationID   string `json:"station_id"`
	Fingerprint string `json:"host_key_fingerprint"`
	Swapped     bool   `json:"swapped"`
	Reason      string `json:"reason,omitempty"`
	Code        string `json:"code,omitempty"`
	Detail      string `json:"detail,omitempty"`
	// Direct says that the host has a direct way, which with a reason of qrelay failed as well.
	Direct bool `json:"direct,omitempty"`
}

// RekeyTimeout is how long a client should wait for ControlRekeyCommand: a round that holds the keys may finish
// first, and a host that hangs takes up to its full limit.
const RekeyTimeout = 15 * time.Minute
