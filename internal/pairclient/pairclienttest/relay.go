package pairclienttest

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The environment of the stand-in for qrelay: the folder it writes its calls to, and what it does.
const (
	relayDirEnv  = "QHOST_TEST_RELAY_DIR"
	relayModeEnv = "QHOST_TEST_RELAY_MODE"
)

// The stand-in is the test program itself, started under the name qrelay.
func init() {
	if filepath.Base(os.Args[0]) == "qrelay" && os.Getenv(relayDirEnv) != "" {
		os.Exit(runRelay(os.Getenv(relayDirEnv), os.Getenv(relayModeEnv), os.Args[1:]))
	}
}

// RelayCall is one start of the stand-in for qrelay.
type RelayCall struct {
	PID  int
	Args []string
}

// Relay is a stand-in for the program qrelay, the only one on the search path.
type Relay struct {
	dir  string
	mu   sync.Mutex
	open []net.Conn
}

// StartRelay puts the stand-in on the search path until the test ends. It connects to address, host and port, through
// this process, so that Cut ends the connections.
func StartRelay(t *testing.T, address string) *Relay {
	t.Helper()
	r := &Relay{dir: t.TempDir()}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close(); r.Cut() })
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", address)
			if err != nil {
				_ = in.Close()
				continue
			}
			r.mu.Lock()
			r.open = append(r.open, in, out)
			r.mu.Unlock()
			go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
			go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
		}
	}()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(r.dir, "qrelay")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", r.dir)
	t.Setenv(relayDirEnv, r.dir)
	t.Setenv(relayModeEnv, "connect "+l.Addr().String())
	return r
}

// Fail makes each later call end with the diagnostic qrelay writes for code.
func (r *Relay) Fail(t *testing.T, code, message, next string) {
	t.Helper()
	t.Setenv(relayModeEnv, "say qrelay: "+code+": "+message+"\n"+next+"\n")
}

// Hang makes each later call do nothing until it is ended.
func (r *Relay) Hang(t *testing.T) {
	t.Helper()
	t.Setenv(relayModeEnv, "hang")
}

// Cut ends every connection.
func (r *Relay) Cut() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.open {
		_ = c.Close()
	}
	r.open = nil
}

// Calls returns the calls so far.
func (r *Relay) Calls(t *testing.T) []RelayCall {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.dir, "calls"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var calls []RelayCall
	for line := range strings.Lines(string(raw)) {
		var c RelayCall
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, c)
	}
	return calls
}

// HostPort is the address of h with its port.
func (h *Host) HostPort() string { return net.JoinHostPort(h.Address, strconv.Itoa(h.Port)) }

func runRelay(dir, mode string, args []string) int {
	line, _ := json.Marshal(RelayCall{PID: os.Getpid(), Args: args})
	f, err := os.OpenFile(filepath.Join(dir, "calls"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 3
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()
	what, rest, _ := strings.Cut(mode, " ")
	switch what {
	case "hang":
		time.Sleep(time.Hour)
	case "say":
		fmt.Fprint(os.Stderr, rest)
		return 1
	}
	conn, err := net.Dial("tcp", rest)
	if err != nil {
		return 3
	}
	go func() { _, _ = io.Copy(conn, os.Stdin); _ = conn.(*net.TCPConn).CloseWrite() }()
	_, _ = io.Copy(os.Stdout, conn)
	return 0
}
