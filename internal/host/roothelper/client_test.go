package roothelper

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"
)

// listen serves each connection on a socket with the helper of f, as systemd does with one process each.
func listen(t *testing.T, f *fixture) string {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "h.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			_ = f.helper.Serve(context.Background(), conn, conn)
			_ = conn.Close()
		}
	}()
	return socket
}

func TestClientRoundTrip(t *testing.T) {
	f := newFixture(t)
	f.lines = []string{journalLine(testNow.Add(-time.Minute), "Failed password for root from 192.0.2.1 port 1 ssh2")}
	c := Client{Socket: listen(t, f)}
	ctx := context.Background()
	keys, err := c.SSHKeys(ctx)
	if err != nil || len(keys.Keys) != 1 || keys.Keys[0].Fingerprint != f.keyFP {
		t.Errorf("ssh-keys = %+v, %v", keys, err)
	}
	events, err := c.AuthEvents(ctx, testNow.Add(-time.Hour))
	if err != nil || len(events.Events) != 1 || !events.Events[0].Root {
		t.Errorf("auth-events = %+v, %v", events, err)
	}
	oom, err := kernelClient(t)
	if err != nil || len(oom.Events) != 1 || oom.Events[0].Program != "demo-app" {
		t.Errorf("oom-events = %+v, %v", oom, err)
	}
	_, err = c.AuthEvents(ctx, testNow.Add(time.Hour))
	var refused *Error
	if !errors.As(err, &refused) || refused.Code != CodeInvalidRequest {
		t.Errorf("a time in the future = %v, want %s", err, CodeInvalidRequest)
	}
	if err := c.call(ctx, "demo-unknown", nil, &struct{}{}); !errors.As(err, &refused) || refused.Code != CodeUnknownTask {
		t.Errorf("unknown task = %v", err)
	}
}

func TestClientWithoutHelper(t *testing.T) {
	c := Client{Socket: filepath.Join(t.TempDir(), "missing.sock")}
	if _, err := c.SSHKeys(context.Background()); err == nil {
		t.Error("a missing socket must fail")
	}
}

func kernelClient(t *testing.T) (OOMEvents, error) {
	f := kernelFixture(t, journalLine(testNow.Add(-time.Minute), "Out of memory: Killed process 5 (demo-app) total-vm:1kB"))
	return Client{Socket: listen(t, f)}.OOMEvents(context.Background(), testNow.Add(-time.Hour))
}
