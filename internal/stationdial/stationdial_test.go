package stationdial

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// newTarget is a fake host and the way to it, with the key the host accepts.
func newTarget(t *testing.T) (*pairclienttest.Host, Target, ssh.Signer) {
	t.Helper()
	signer, _ := pairclienttest.NewKey(t)
	host := pairclienttest.Start(t, pairclienttest.Options{Invite: signer.PublicKey(), Answer: func(string) []byte { return []byte("ok\n") }})
	return host, Target{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint,
		User: control.StationLogin("")}, signer
}

func dial(t *testing.T, target Target, signer ssh.Signer) (*Conn, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Scale(20*time.Second))
	t.Cleanup(cancel)
	conn, err := Dial(ctx, target, signer)
	if err == nil {
		t.Cleanup(conn.Close)
	}
	return conn, err
}

func wantKind(t *testing.T, err error, kind Kind) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Kind != kind {
		t.Fatalf("err = %v, want kind %d", err, kind)
	}
	return e
}

func TestDialLogsInOnlyOnTheHostWithTheExpectedKey(t *testing.T) {
	host, target, signer := newTarget(t)
	if _, err := dial(t, target, signer); err != nil {
		t.Fatal(err)
	}
	other, _ := pairclienttest.NewKey(t)
	_, err := dial(t, target, other)
	wantKind(t, err, Rejected)

	wrong := target
	wrong.HostKeyFingerprint = ssh.FingerprintSHA256(other.PublicKey())
	_, err = dial(t, wrong, signer)
	if e := wantKind(t, err, HostKey); e.Presented != host.Fingerprint {
		t.Fatalf("presented = %q", e.Presented)
	}
	wrong = target
	wrong.HostKeyType = "ssh-dss"
	_, err = dial(t, wrong, signer)
	wantKind(t, err, HostKey)
	wrong.HostKeyType = ssh.KeyAlgoECDSA256
	_, err = dial(t, wrong, signer)
	wantKind(t, err, NoLogin)
	wrong = target
	wrong.Port = 1
	_, err = dial(t, wrong, signer)
	wantKind(t, err, NoConnection)
}
