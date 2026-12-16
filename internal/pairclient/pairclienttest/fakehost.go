// Package pairclienttest is an in-process SSH server on the loopback address that plays the host which made a
// token: it accepts one single-use key as an account of the control stations, reads the request line of the
// forced command and answers as the test says.
package pairclienttest

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Options say how the fake host behaves.
type Options struct {
	// Invite is the one public key that may log in. Nil accepts no key.
	Invite ssh.PublicKey
	// Accepts, when set, decides instead of Invite which key may log in.
	Accepts func(ssh.PublicKey) bool
	// Down, when set and true, makes the host close each connection before the handshake.
	Down func() bool
	// Answer returns the bytes the forced command writes for the request line. Nil from it makes the host stay
	// silent until the test ends.
	Answer func(line string) []byte
	// Role is the role whose account the key may log in as; empty means control.StationRoleRead.
	Role string
	// HostKey is the key the server presents; nil makes a new ed25519 key.
	HostKey ssh.Signer
	// MaxLines is the number of request lines one session answers before it ends; 0 means one.
	MaxLines int
}

// Host is a running fake host.
type Host struct {
	Address     string
	Port        int
	Fingerprint string
	KeyType     string
	// Lines receives each request line the host read, without its end of line.
	Lines chan string
}

// NewKey returns a new ed25519 signer and the private key in OpenSSH PEM form.
func NewKey(t testing.TB) (ssh.Signer, []byte) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	return signer, pem.EncodeToMemory(block)
}

// Start runs the fake host until the test ends.
func Start(t testing.TB, o Options) *Host {
	t.Helper()
	hostKey := o.HostKey
	if hostKey == nil {
		hostKey, _ = NewKey(t)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().(*net.TCPAddr)
	h := &Host{Address: addr.IP.String(), Port: addr.Port, Fingerprint: ssh.FingerprintSHA256(hostKey.PublicKey()),
		KeyType: hostKey.PublicKey().Type(), Lines: make(chan string, 64)}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		accepted := o.Invite != nil && string(k.Marshal()) == string(o.Invite.Marshal())
		if o.Accepts != nil {
			accepted = o.Accepts(k)
		}
		if accepted && c.User() == control.StationLogin(o.Role) {
			return &ssh.Permissions{}, nil
		}
		return nil, ssh.ErrNoAuth
	}}
	cfg.AddHostKey(hostKey)
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			if o.Down != nil && o.Down() {
				_ = conn.Close()
				continue
			}
			go serve(conn, cfg, o, h, done)
		}
	}()
	return h
}

func serve(conn net.Conn, cfg *ssh.ServerConfig, o Options, h *Host, done chan struct{}) {
	defer func() { _ = conn.Close() }()
	go func() { <-done; _ = conn.Close() }()
	sc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "no")
			continue
		}
		ch, creqs, err := nc.Accept()
		if err != nil {
			return
		}
		go session(ch, creqs, o, h, done)
	}
	_ = sc.Close()
}

func session(ch ssh.Channel, reqs <-chan *ssh.Request, o Options, h *Host, done chan struct{}) {
	for r := range reqs {
		if r.Type != "shell" && r.Type != "exec" {
			_ = r.Reply(false, nil)
			continue
		}
		_ = r.Reply(true, nil)
		br := bufio.NewReaderSize(ch, 4096)
		for range max(o.MaxLines, 1) {
			line, _ := br.ReadString('\n')
			line = strings.TrimSuffix(line, "\n")
			h.Lines <- line
			out := o.Answer(line)
			if out == nil {
				<-done
				return
			}
			_, _ = ch.Write(out)
		}
		_, _ = ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
		_ = ch.Close()
		return
	}
}
