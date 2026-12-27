package asktest

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"

	"filippo.io/age"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
)

func newKey(t testing.TB) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// DeviceTexts are the texts that 'control device propose' and 'control device import' read, of an invented device laptop.
func DeviceTexts(t testing.TB) (request, list string) {
	t.Helper()
	escrow, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	key := newKey(t)
	request, err = devicetext.EncodeRequest(devicetext.Request{Format: devicetext.Format, Name: "laptop",
		Key: base64.StdEncoding.EncodeToString(key.Marshal()), Escrow: escrow.Recipient().String()})
	if err != nil {
		t.Fatal(err)
	}
	list, err = devicetext.EncodeList(devicetext.List{Format: devicetext.Format, Device: ssh.FingerprintSHA256(key), Hosts: []devicetext.Host{{
		Address: "web.example.org", Port: 22, HostKeyType: ssh.KeyAlgoED25519, HostKeyFingerprint: ssh.FingerprintSHA256(newKey(t)),
		ID: "laptop", Role: "read", State: control.ProposalOpen}}})
	if err != nil {
		t.Fatal(err)
	}
	return request, list
}
