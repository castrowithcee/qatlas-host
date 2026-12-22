package controlserve

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// fakeRegistry records the keys it was given and answers with err or the id of the station.
type fakeRegistry struct {
	keys       []string
	recipients []string
	vouchers   []string
	err        error
}

func (r *fakeRegistry) register(_ context.Context, key, recipient, voucher string) (json.RawMessage, error) {
	r.keys = append(r.keys, key)
	r.recipients, r.vouchers = append(r.recipients, recipient), append(r.vouchers, voucher)
	return json.RawMessage(`{"id":"office"}`), r.err
}

func pairOnce(t *testing.T, r *fakeRegistry, input string) (control.Response, string) {
	t.Helper()
	var out bytes.Buffer
	if err := Pair(context.Background(), strings.NewReader(input), &out, r.register); err != nil {
		t.Fatal(err)
	}
	var resp control.Response
	if strings.Count(out.String(), "\n") != 1 || json.Unmarshal(out.Bytes(), &resp) != nil {
		t.Fatalf("answer %q", out.String())
	}
	return resp, out.String()
}

func authorizedKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(k)), "\n")
}

func TestPairingRegistersTheKeyOfOneLineAndAnswersOnce(t *testing.T) {
	r := &fakeRegistry{}
	key := authorizedKey(t)
	resp, out := pairOnce(t, r, `{"v":1,"key":"`+key+`"}`+"\n"+`{"v":1,"key":"`+authorizedKey(t)+`"}`+"\n")
	if !resp.OK || string(resp.Result) != `{"id":"office"}` || out != `{"v":1,"ok":true,"result":{"id":"office"}}`+"\n" {
		t.Fatalf("answer = %s", out)
	}
	if len(r.keys) != 1 || "ssh-ed25519 "+r.keys[0] != key {
		t.Fatalf("registered %v", r.keys)
	}
}

func TestPairingRefusesEveryOtherLine(t *testing.T) {
	key := authorizedKey(t)
	for name, c := range map[string]struct{ input, code string }{
		"empty":         {"", control.CodeBadRequest},
		"not JSON":      {key + "\n", control.CodeBadRequest},
		"unknown field": {`{"v":1,"key":"` + key + `","id":"other"}` + "\n", control.CodeBadRequest},
		"version":       {`{"v":2,"key":"` + key + `"}` + "\n", control.CodeVersion},
		"comment":       {`{"v":1,"key":"` + key + ` someone"}` + "\n", control.CodeBadKey},
		"no type":       {`{"v":1,"key":"` + strings.TrimPrefix(key, "ssh-ed25519 ") + `"}` + "\n", control.CodeBadKey},
		"rsa type":      {`{"v":1,"key":"ssh-rsa ` + strings.TrimPrefix(key, "ssh-ed25519 ") + `"}` + "\n", control.CodeBadKey},
		"too large":     {`{"v":1,"key":"` + strings.Repeat("A", MaxPairLineBytes) + `"}` + "\n", control.CodeTooLarge},
	} {
		r := &fakeRegistry{}
		resp, _ := pairOnce(t, r, c.input)
		if resp.OK || resp.Error == nil || resp.Error.Code != c.code || len(r.keys) != 0 {
			t.Errorf("%s: answer %+v, registered %v", name, resp.Error, r.keys)
		}
	}
}

func TestPairingHandsOverTheRecipientOfTheBackupKeysOnlyInItsForm(t *testing.T) {
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	to := k.Recipient()
	line := func(escrow string) string {
		return `{"v":1,"key":"` + authorizedKey(t) + `","escrow":"` + escrow + `"}` + "\n"
	}
	r := &fakeRegistry{}
	if resp, out := pairOnce(t, r, line(to)); !resp.OK || len(r.recipients) != 1 || r.recipients[0] != to {
		t.Fatalf("answer %s, recipients %v", out, r.recipients)
	}
	if len(line(to)) > MaxPairLineBytes/2 {
		t.Fatalf("the line of %d bytes comes near the limit of an earlier release", len(line(to)))
	}
	for _, bad := range []string{"yes", strings.ToUpper(to), to + " x"} {
		if resp, _ := pairOnce(t, r, line(bad)); resp.Error == nil || resp.Error.Code != control.CodeBadRequest || len(r.recipients) != 1 {
			t.Errorf("%q: %+v", bad, resp)
		}
	}
}

func TestPairingHandsOverTheVoucherOnlyInItsForm(t *testing.T) {
	voucher := strings.Repeat("A", 86) + "=="
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	line := func(voucher string) string {
		return `{"v":1,"key":"` + authorizedKey(t) + `","escrow":"` + k.Recipient() + `","voucher":"` + voucher + `"}` + "\n"
	}
	r := &fakeRegistry{}
	if resp, out := pairOnce(t, r, line(voucher)); !resp.OK || len(r.vouchers) != 1 || r.vouchers[0] != voucher {
		t.Fatalf("answer %s, vouchers %v", out, r.vouchers)
	}
	for _, bad := range []string{"x", voucher[1:], voucher + " x"} {
		if resp, _ := pairOnce(t, r, line(bad)); resp.Error == nil || resp.Error.Code != control.CodeBadRequest || len(r.vouchers) != 1 {
			t.Errorf("%q: %+v", bad, resp)
		}
	}
}

func TestPairingPassesTheCodeOfTheHostServiceWithItsOwnMessage(t *testing.T) {
	line := `{"v":1,"key":"` + authorizedKey(t) + `"}` + "\n"
	for err, want := range map[error]*control.Error{
		control.NewError(control.CodeNoInvitation, "/var/lib/secret"): control.ErrNoInvitation(),
		control.NewError("helper-failed", "/var/lib/secret"):          control.NewError("helper-failed", "the host could not register the key"),
		control.NewError("Bad Code", "x"):                             control.NewError(control.CodeInternal, "the host could not register the key"),
		errors.New("dial /run/qhost-control/control.sock"):            control.NewError(CodeUnavailable, "the host service is not available"),
	} {
		resp, out := pairOnce(t, &fakeRegistry{err: err}, line)
		if resp.Error == nil || *resp.Error != *want || strings.Contains(out, "/var/lib") || strings.Contains(out, "/run") {
			t.Errorf("%v: answer %s", err, out)
		}
	}
}
