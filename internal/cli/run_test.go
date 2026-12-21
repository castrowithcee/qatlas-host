package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// syncBuffer lets the test read the log while the service still writes it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestRunEndsCleanlyOnSignal(t *testing.T) {
	// An absent socket keeps the engine of the machine out of the test.
	absentSocket := filepath.Join(t.TempDir(), "docker.sock")
	for _, svc := range []struct {
		name string
		args []string
		use  func(*testing.T)
	}{
		{"host", []string{"run"}, func(t *testing.T) {
			old, oldDir, oldDrops, oldProtect := hostEndpoint, hostStateDir, hostEventDrops, protectMemory
			ep, dir := channeltest.Endpoint(t), filepath.Join(t.TempDir(), "state")
			hostEndpoint = func() localipc.ServiceEndpoint { return ep }
			hostStateDir = func() string { return dir }
			hostEventDrops = func() string { return filepath.Join(dir, "no-drops") }
			protectMemory = func() error { return nil }
			t.Cleanup(func() { hostEndpoint, hostStateDir, hostEventDrops, protectMemory = old, oldDir, oldDrops, oldProtect })
		}},
		{"deploy", []string{"deploy-service", "run", "--docker-socket", absentSocket}, func(t *testing.T) {
			useEndpoint(t, channeltest.Endpoint(t))
			useStateDir(t)
		}},
	} {
		for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
			t.Run(svc.name+"/"+sig.String(), func(t *testing.T) { runEndsOnSignal(t, svc.use, svc.args, sig) })
		}
	}
}

func runEndsOnSignal(t *testing.T, use func(*testing.T), args []string, sig syscall.Signal) {
	use(t)
	var stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- Run(args, io.Discard, &stderr) }()

	// The handler is installed before the service logs its start, so the signal is safe afterwards.
	deadline := testwait.Deadline(10 * time.Second)
	for !strings.Contains(stderr.String(), "service started") {
		select {
		case code := <-done:
			t.Fatalf("run ended early with %d: %s", code, stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("service did not start: %s", stderr.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := syscall.Kill(os.Getpid(), sig); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit code %d: %s", code, stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("service did not end after the signal")
	}
}
