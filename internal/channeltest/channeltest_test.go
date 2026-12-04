package channeltest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A channel that starts listening only after a delay is waited for, not failed.
func TestWaitReadyWaitsForALateListener(t *testing.T) {
	ep := Endpoint(t)
	ready := make(chan struct{})
	go func() {
		time.Sleep(150 * time.Millisecond)
		l, err := ep.Listen()
		if err != nil {
			t.Error(err)
			close(ready)
			return
		}
		t.Cleanup(func() { _ = l.Close() })
		close(ready)
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	waitReady(t, ep, 5*time.Second)
	<-ready
}

// An absent channel fails a dial with ENOENT, and its socket path is the plain directory plus the socket name, with
// nothing appended to the directory.
func TestAbsentIsNotRunningAndAddsNothing(t *testing.T) {
	ep := Absent(t)
	if _, err := ep.Dial(context.Background()); !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("dial error = %v, want ENOENT", err)
	}
	if filepath.Dir(ep.Dir) != filepath.Clean(os.TempDir()) {
		t.Fatalf("directory %q is not directly in the temporary directory", ep.Dir)
	}
	got, err := ep.Path()
	if want := filepath.Join(ep.Dir, ep.SocketBase+".sock"); err != nil || got != want {
		t.Fatalf("path %q (%v), want %q", got, err, want)
	}
}
