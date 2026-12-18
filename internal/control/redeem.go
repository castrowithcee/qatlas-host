package control

import "time"

// ControlRedeemCommand couples this host, as a control station, to the host that made the token: it connects with
// the single-use key of the token, hands over the permanent public key of this instance and keeps the pairing.
// Only root may send it. Its arguments are RedeemArgs.
const ControlRedeemCommand = "control.redeem"

// RedeemArgs carries the token, a secret that is used once and kept nowhere, and the way over qrelay to the host.
// RelayOnly leaves out the address of the token, for the pairing and later.
type RedeemArgs struct {
	Token     string `json:"token"`
	Relay     *Relay `json:"relay,omitempty"`
	RelayOnly bool   `json:"relay_only,omitempty"`
}

// RedeemResult answers ControlRedeemCommand with what the pairing names; it holds no secret.
type RedeemResult struct {
	// Name is what HostEntry calls the host. Address and Port are empty for one that is reached over qrelay only.
	Name        string `json:"name"`
	Address     string `json:"address"`
	Port        int    `json:"port"`
	Relay       *Relay `json:"relay,omitempty"`
	ID          string `json:"id"`
	Role        string `json:"role"`
	KeyType     string `json:"host_key_type"`
	Fingerprint string `json:"host_key_fingerprint"`
	// KeepsBackupKeys says that this host keeps the keys of the backup targets of the other host.
	KeepsBackupKeys bool `json:"keeps_backup_keys,omitempty"`
}

// RedeemTimeout is how long a client should wait for ControlRedeemCommand: the whole exchange with the other host
// and a little more.
const RedeemTimeout = 4 * time.Minute

// The codes of a refused redemption, with CodeRouteInvalid and the CodeRelay constants. A refusal of the other host that is none of these is CodePairRefused; an
// answer that never came is CodePairUnclear.
const (
	// CodeTokenInvalid: the text is no token this program reads, or it holds something unusable.
	CodeTokenInvalid = "token-invalid"
	// CodeTokenExpired: the invitation ended by the clock of this host.
	CodeTokenExpired = "token-expired"
	// CodeHostKeyMismatch: the host key of the other host is not the one of the token; nothing was sent.
	CodeHostKeyMismatch = "host-key-mismatch"
	// CodePairUnreachable: no connection or login before anything was sent.
	CodePairUnreachable = "pair-unreachable"
	// CodePairRefused: the other host answered with a refusal other than CodeNoInvitation.
	CodePairRefused = "pair-refused"
	// CodePairUnclear: the key was sent, but no valid answer came, or the answer came and the pairing could not be
	// kept. The other host may be paired.
	CodePairUnclear = "pair-unclear"
)
