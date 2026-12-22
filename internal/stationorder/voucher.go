package stationorder

import (
	"crypto/rand"
	"encoding/base64"
	"errors"

	"golang.org/x/crypto/ssh"
)

// voucherPurpose is to a voucher what purpose is to an order.
const voucherPurpose = "qhost control station key\x00"

// Vouch returns the voucher of an invitation for the permanent key of the station that redeems it: invitation, the
// single-use key of the token, signs that station has the key with the base64 blob key on the host with the host key
// fingerprint host. Whoever only passes the pairing on, such as the host service, cannot make one for another key.
func Vouch(invitation ssh.Signer, host, station, key string) (string, error) {
	if invitation == nil || invitation.PublicKey().Type() != ssh.KeyAlgoED25519 || !hostPattern.MatchString(host) ||
		!stationPattern.MatchString(station) || ed25519Key(key) == nil {
		return "", errors.New("the invitation cannot vouch for the key of the control station")
	}
	sig, err := invitation.Sign(rand.Reader, voucherMessage(host, station, key))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig.Blob), nil
}

// Vouched reports whether voucher is that of the invitation with the public key blob invitation for station with the
// key blob key on host.
func Vouched(invitation, host, station, key, voucher string) bool {
	pub := ed25519Key(invitation)
	sig, err := base64.StdEncoding.Strict().DecodeString(voucher)
	return err == nil && pub != nil && hostPattern.MatchString(host) && stationPattern.MatchString(station) && ed25519Key(key) != nil &&
		pub.Verify(voucherMessage(host, station, key), &ssh.Signature{Format: ssh.KeyAlgoED25519, Blob: sig}) == nil
}

// voucherMessage is unambiguous because no part can hold the zero byte between them.
func voucherMessage(host, station, key string) []byte {
	return []byte(voucherPurpose + host + "\x00" + station + "\x00" + key)
}

// ed25519Key reads the base64 blob of an ssh-ed25519 public key in its canonical form, nil for anything else.
func ed25519Key(blob string) ssh.PublicKey {
	raw, err := base64.StdEncoding.Strict().DecodeString(blob)
	if err != nil {
		return nil
	}
	pub, err := ssh.ParsePublicKey(raw)
	if err != nil || pub.Type() != ssh.KeyAlgoED25519 || base64.StdEncoding.EncodeToString(pub.Marshal()) != blob {
		return nil
	}
	return pub
}
