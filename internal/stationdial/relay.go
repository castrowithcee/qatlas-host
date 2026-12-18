package stationdial

import (
	"errors"
	"io"
	"net"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

const (
	relayProgram = "qrelay"
	// maxSaid bounds what is kept of the standard error of qrelay.
	maxSaid = 4 << 10
	// relayEnd is how long a qrelay that closed its side may take to say why and end by itself.
	relayEnd = time.Second
)

// relayConn is the standard input and output of a running qrelay as a connection. Close ends the process and waits for it,
// so none is left behind.
type relayConn struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  io.ReadCloser
	said firstBytes
	// gone says that qrelay closed its side.
	gone atomic.Bool
	once sync.Once
}

// openRelay starts qrelay, each name one argument and no shell between. Whether the connection comes about shows with the
// first bytes of the host.
func openRelay(r pairings.Relay) (net.Conn, error) {
	if err := r.Check(); err != nil {
		return nil, &Error{Kind: RelayFailed, Code: control.CodeRelayNotFound, Said: err.Error(), err: err}
	}
	path, err := exec.LookPath(relayProgram)
	if err != nil {
		return nil, &Error{Kind: RelayFailed, Code: control.CodeRelayMissing, err: err}
	}
	c := &relayConn{cmd: exec.Command(path, "--output", "json", "connect", r.Service, r.Person, r.Machine)}
	c.cmd.Stderr, c.cmd.WaitDelay = &c.said, relayEnd
	if c.in, err = c.cmd.StdinPipe(); err == nil {
		c.out, err = c.cmd.StdoutPipe()
	}
	if err == nil {
		err = c.cmd.Start()
	}
	if err != nil {
		return nil, &Error{Kind: RelayFailed, Code: control.CodeRelayUnreachable, Said: "the program does not start", err: err}
	}
	return c, nil
}

func (c *relayConn) Read(p []byte) (int, error) {
	n, err := c.out.Read(p)
	if err != nil {
		c.gone.Store(true)
	}
	return n, err
}

func (c *relayConn) Write(p []byte) (int, error) {
	n, err := c.in.Write(p)
	if err != nil {
		c.gone.Store(true)
	}
	return n, err
}

// Close ends the process at once, or after relayEnd when it ends by itself and may still say why.
func (c *relayConn) Close() error {
	c.once.Do(func() {
		_ = c.in.Close()
		var wait time.Duration
		if c.gone.Load() {
			wait = relayEnd
		}
		kill := time.AfterFunc(wait, func() { _ = c.cmd.Process.Kill() })
		defer kill.Stop()
		_ = c.cmd.Wait()
	})
	return nil
}

// failure is the error for a login that did not come about with err, once c is closed.
func (c *relayConn) failure(err error) error {
	code, said := relayAnswer(c.said.String())
	e := &Error{Kind: RelayFailed, Code: control.CodeRelayUnreachable, Said: said, err: err}
	switch code {
	case output.CodePermission, output.CodeAuth, output.CodeAdminRequired:
		e.Code = control.CodeRelayDenied
	case output.CodeNotFound:
		e.Code = control.CodeRelayNotFound
	}
	return e
}

// relayAnswer reads the diagnostic of a Qatlas program, "name: code: message" and the next step on the line after it. It
// is empty without one.
func relayAnswer(text string) (code output.Code, said string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		rest, named := strings.CutPrefix(line, relayProgram+": ")
		word, message, ok := strings.Cut(rest, ": ")
		if !named || !ok || !output.ValidCode(output.Code(word)) {
			continue
		}
		if i+1 < len(lines) && lines[i+1] != "" {
			message += ". " + lines[i+1]
		}
		return output.Code(word), message
	}
	return "", ""
}

func (c *relayConn) LocalAddr() net.Addr              { return relayAddr{} }
func (c *relayConn) RemoteAddr() net.Addr             { return relayAddr{} }
func (c *relayConn) SetDeadline(time.Time) error      { return errors.ErrUnsupported }
func (c *relayConn) SetReadDeadline(time.Time) error  { return errors.ErrUnsupported }
func (c *relayConn) SetWriteDeadline(time.Time) error { return errors.ErrUnsupported }

type relayAddr struct{}

func (relayAddr) Network() string { return relayProgram }
func (relayAddr) String() string  { return relayProgram }

// firstBytes keeps the first maxSaid bytes and takes the rest without keeping it. It is read after the process ended.
type firstBytes struct{ kept []byte }

func (b *firstBytes) Write(p []byte) (int, error) {
	b.kept = append(b.kept, p[:min(len(p), maxSaid-len(b.kept))]...)
	return len(p), nil
}

func (b *firstBytes) String() string { return string(b.kept) }
