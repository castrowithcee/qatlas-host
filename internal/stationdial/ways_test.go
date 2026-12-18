package stationdial

import (
	"context"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// relayed is a host that qrelay reaches, with the stand-in for it. Its direct way leads to the host as well.
func relayed(t *testing.T) (*pairclienttest.Relay, Target, ssh.Signer) {
	t.Helper()
	old := directLimit
	directLimit = testwait.Scale(old)
	t.Cleanup(func() { directLimit = old })
	host, target, signer := newTarget(t)
	target.Relay = &pairings.Relay{Service: "ssh", Person: "Ada Example", Machine: "tower"}
	return pairclienttest.StartRelay(t, host.HostPort()), target, signer
}

func overRelayOnly(t Target) Target { t.Address, t.Port = "", 0; return t }

// ended waits until no process of a call is left, not even one that nobody waited for.
func ended(t *testing.T, r *pairclienttest.Relay) {
	t.Helper()
	for _, c := range r.Calls(t) {
		testwait.Until(t, 10*time.Second, "the end of qrelay", func() bool { return syscall.Kill(c.PID, 0) != nil })
	}
}

func wantRoute(t *testing.T, conn *Conn, err error, route string) {
	t.Helper()
	if err != nil || conn.Route != route {
		t.Fatalf("conn = %+v, %v, want the way %s", conn, err, route)
	}
}

func TestAHostWithoutAnAddressIsReachedOverQrelayWithSingleArguments(t *testing.T) {
	relay, target, signer := relayed(t)
	before := runtime.NumGoroutine()
	conn, err := dial(t, overRelayOnly(target), signer)
	wantRoute(t, conn, err, control.RouteRelay)
	calls := relay.Calls(t)
	if len(calls) != 1 || !slices.Equal(calls[0].Args, []string{"--output", "json", "connect", "ssh", "Ada Example", "tower"}) {
		t.Fatalf("calls = %+v", calls)
	}
	if err := syscall.Kill(calls[0].PID, 0); err != nil {
		t.Fatalf("qrelay does not run during the connection: %v", err)
	}
	conn.Close()
	if err := syscall.Kill(calls[0].PID, 0); err == nil {
		t.Fatal("qrelay is left behind after Close")
	}
	// The goroutines of the fake host end a moment later.
	testwait.Until(t, 10*time.Second, "the goroutines of the connection", func() bool { return runtime.NumGoroutine() <= before+2 })
}

func TestTheDirectWayComesFirstAndAFailedOneIsLeftOutForAWhile(t *testing.T) {
	relay, target, signer := relayed(t)
	conn, err := dial(t, target, signer)
	wantRoute(t, conn, err, control.RouteDirect)
	if len(relay.Calls(t)) != 0 {
		t.Fatal("qrelay was asked although the direct way works")
	}

	down := target
	down.Port = 1
	conn, err = dial(t, down, signer)
	wantRoute(t, conn, err, control.RouteRelay)
	if !failedDirect.recent(down.key()) || failedDirect.recent(target.key()) {
		t.Fatal("the failed way is not remembered, or another one is")
	}

	// While it is remembered qrelay comes first, even when the direct way works again.
	failedDirect.set(target.key(), true)
	conn, err = dial(t, target, signer)
	wantRoute(t, conn, err, control.RouteRelay)
	// When qrelay fails, the direct way is tried in the same attempt, and what works is not left out any more.
	relay.Fail(t, "unreachable", "no client runs on this machine", "Start it.")
	conn, err = dial(t, target, signer)
	wantRoute(t, conn, err, control.RouteDirect)
	if failedDirect.recent(target.key()) {
		t.Fatal("a way that works is left out")
	}
	// After its time the direct way comes first again.
	failedDirect.at[target.key()] = time.Now().Add(-failedFor)
	calls := len(relay.Calls(t))
	conn, err = dial(t, target, signer)
	wantRoute(t, conn, err, control.RouteDirect)
	if len(relay.Calls(t)) != calls {
		t.Fatal("qrelay was asked first after the time of the failed way")
	}
}

// silent returns the address of a server that takes a connection and says nothing.
func silent(t *testing.T) (string, int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return "127.0.0.1", l.Addr().(*net.TCPAddr).Port
}

func TestAHostThatHangsDirectlyIsReachedOverQrelayAfterTheShortLimit(t *testing.T) {
	_, target, signer := relayed(t)
	directLimit = 200 * time.Millisecond
	target.Address, target.Port = silent(t)
	conn, err := dial(t, target, signer)
	wantRoute(t, conn, err, control.RouteRelay)
	time.Sleep(directLimit) // the limit of the try must not end the connection of the other way
	if _, _, err := conn.Client.SendRequest("keepalive", true, nil); err != nil {
		t.Fatalf("the connection ended: %v", err)
	}
}

func TestAWrongHostKeyOrARefusedLoginNeverLeadsToTheOtherWay(t *testing.T) {
	relay, target, signer := relayed(t)
	other, _ := pairclienttest.NewKey(t)
	wrong := target
	wrong.HostKeyFingerprint = ssh.FingerprintSHA256(other.PublicKey())
	_, err := dial(t, wrong, signer)
	wantKind(t, err, HostKey)
	_, err = dial(t, target, other)
	wantKind(t, err, Rejected)
	// A host without a key of the expected type is not the right one either.
	typed := target
	typed.HostKeyType = ssh.KeyAlgoECDSA256
	_, err = dial(t, typed, signer)
	wantKind(t, err, NoLogin)
	if calls := relay.Calls(t); len(calls) != 0 {
		t.Fatalf("a wrong host led to qrelay: %+v", calls)
	}

	// The same over qrelay: the direct way, left out as a failed one, is not tried after it.
	for _, c := range []struct {
		target Target
		signer ssh.Signer
		kind   Kind
	}{{wrong, signer, HostKey}, {target, other, Rejected}} {
		direct := pairclienttest.Start(t, pairclienttest.Options{Accepts: func(ssh.PublicKey) bool {
			t.Error("the direct way was tried")
			return false
		}})
		way := c.target
		way.Address, way.Port = direct.Address, direct.Port
		failedDirect.set(way.key(), true)
		_, err = dial(t, way, c.signer)
		wantKind(t, err, c.kind)
		if !failedDirect.recent(way.key()) {
			t.Error("the direct way was tried and forgotten")
		}
		_, err = dial(t, overRelayOnly(c.target), c.signer)
		wantKind(t, err, c.kind)
	}
	ended(t, relay)
}

func wantCode(t *testing.T, err error, code, said string) {
	t.Helper()
	if e := wantKind(t, err, RelayFailed); e.Code != code || !strings.Contains(e.Said, said) {
		t.Fatalf("err = %+v, want %s with %q", e, code, said)
	}
}

func TestWhatQrelayAnswersDecidesTheCode(t *testing.T) {
	relay, target, signer := relayed(t)
	target = overRelayOnly(target)
	for qrelay, code := range map[string]string{"unreachable": control.CodeRelayUnreachable, "permission": control.CodeRelayDenied,
		"not-found": control.CodeRelayNotFound, "runtime": control.CodeRelayUnreachable} {
		relay.Fail(t, qrelay, "the cause of "+qrelay, "The next step.")
		_, err := dial(t, target, signer)
		wantCode(t, err, code, "the cause of "+qrelay+". The next step.")
	}
	relay.Fail(t, "permission", strings.Repeat("x", 100<<10), "y")
	_, err := dial(t, target, signer)
	if e := wantKind(t, err, RelayFailed); e.Code != control.CodeRelayDenied || len(e.Said) > maxSaid {
		t.Fatalf("code %s, %d bytes kept", e.Code, len(e.Said))
	}
	t.Setenv("PATH", t.TempDir())
	_, err = dial(t, target, signer)
	wantCode(t, err, control.CodeRelayMissing, "")
	ended(t, relay)
}

func TestNamesThatAreNoPlainArgumentNeverReachAProcess(t *testing.T) {
	relay, target, signer := relayed(t)
	for _, name := range []string{"", " ", "-o", "--help", "a\nb", "a\x1b[31m", "a\x00b", strings.Repeat("x", pairings.MaxRelayName+1), "\xff"} {
		for _, r := range []pairings.Relay{{Service: name, Person: "Ada", Machine: "tower"}, {Service: "ssh", Person: name, Machine: "tower"}, {Service: "ssh", Person: "Ada", Machine: name}} {
			bad := overRelayOnly(target)
			bad.Relay = &r
			if _, err := dial(t, bad, signer); err == nil {
				t.Errorf("%q was taken", name)
			}
		}
	}
	if calls := relay.Calls(t); len(calls) != 0 {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestAQrelayThatHangsEndsWithTheContext(t *testing.T) {
	relay, target, signer := relayed(t)
	relay.Hang(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := Dial(ctx, overRelayOnly(target), signer); done <- err }()
	testwait.Until(t, 10*time.Second, "the start of qrelay", func() bool { return len(relay.Calls(t)) == 1 })
	cancel()
	select {
	case err := <-done:
		wantKind(t, err, RelayFailed)
	case <-time.After(testwait.Scale(10 * time.Second)):
		t.Fatal("Dial does not end with its context")
	}
	ended(t, relay)
}

func TestTheEndOfTheContextEndsAnOpenConnection(t *testing.T) {
	relay, target, signer := relayed(t)
	ctx, cancel := context.WithCancel(t.Context())
	conn, err := Dial(ctx, overRelayOnly(target), signer)
	wantRoute(t, conn, err, control.RouteRelay)
	cancel()
	ended(t, relay)
	conn.Close()
}

func TestAProgramThatDoesNotStartIsNamed(t *testing.T) {
	relay, target, signer := relayed(t)
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/qrelay", []byte("no program"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := dial(t, overRelayOnly(target), signer)
	wantCode(t, err, control.CodeRelayUnreachable, "does not start")
	if len(relay.Calls(t)) != 0 {
		t.Fatal("another qrelay was started")
	}
}
