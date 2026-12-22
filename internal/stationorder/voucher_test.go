package stationorder

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func newInvitation(t *testing.T) (key ssh.Signer, blob string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if key, err = ssh.NewSignerFromKey(priv); err != nil {
		t.Fatal(err)
	}
	return key, base64.StdEncoding.EncodeToString(key.PublicKey().Marshal())
}

func TestAVoucherHoldsForItsInvitationHostStationAndKeyOnly(t *testing.T) {
	invitation, public := newInvitation(t)
	_, own := newInvitation(t)
	_, other := newInvitation(t)
	host, otherHost := "SHA256:"+strings.Repeat("A", 43), "SHA256:"+strings.Repeat("B", 43)
	voucher, err := Vouch(invitation, host, "desk", own)
	if err != nil {
		t.Fatal(err)
	}
	if !Vouched(public, host, "desk", own, voucher) {
		t.Fatal("the voucher does not hold")
	}
	// The same key signs the same content for another purpose.
	bare, err := invitation.Sign(rand.Reader, voucherMessage(host, "desk", own)[len(voucherPurpose):])
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][5]string{
		"another invitation": {other, host, "desk", own, voucher},
		"another host":       {public, otherHost, "desk", own, voucher},
		"another station":    {public, host, "lab", own, voucher},
		"another key":        {public, host, "desk", other, voucher},
		"no voucher":         {public, host, "desk", own, ""},
		"no signature":       {public, host, "desk", own, strings.Repeat("A", 86) + "=="},
		"another purpose":    {public, host, "desk", own, base64.StdEncoding.EncodeToString(bare.Blob)},
		"no invitation":      {"", host, "desk", own, voucher},
		"no host":            {public, "", "desk", own, voucher},
	} {
		if Vouched(c[0], c[1], c[2], c[3], c[4]) {
			t.Errorf("%s: the voucher holds", name)
		}
	}
	for name, c := range map[string][3]string{"host": {"SHA256:x", "desk", own}, "station": {host, "Desk\x00", own}, "key": {host, "desk", own[4:]}} {
		if _, err := Vouch(invitation, c[0], c[1], c[2]); err == nil {
			t.Errorf("vouched for a bad %s", name)
		}
	}
}
