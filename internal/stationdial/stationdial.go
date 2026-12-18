// Package stationdial connects a control station to a host: it logs in over SSH and accepts only the host key the
// station expects, so nothing is sent to another host.
package stationdial

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Target is the host to connect to and the host key it has to present.
type Target struct {
	Address            string
	Port               int
	HostKeyType        string
	HostKeyFingerprint string
	// User is the account on the host to log in as.
	User string
}

// Conn is an open login. Close ends it.
type Conn struct {
	Client *ssh.Client
	stop   func() bool
}

// Close ends the connection.
func (c *Conn) Close() {
	c.stop()
	_ = c.Client.Close()
}

// Kind says why there is no login.
type Kind int

// The kinds of an Error. With each of them nothing was sent.
const (
	// NoConnection: no TCP connection.
	NoConnection Kind = iota + 1
	// NoLogin: the SSH handshake failed for another reason than the two below.
	NoLogin
	// HostKey: the host presented another key than the target names, or its type is not known here.
	HostKey
	// Rejected: the host did not accept the key of the login.
	Rejected
)

// Error is the only error of Dial.
type Error struct {
	Kind Kind
	// Presented is the fingerprint of the other key the host presented.
	Presented string
	err       error
}

func (e *Error) Error() string { return "no login on the host: " + e.err.Error() }
func (e *Error) Unwrap() error { return e.err }

// HostKeyAlgorithms returns the one algorithm family a station accepts for a host key type.
func HostKeyAlgorithms(keyType string) ([]string, bool) {
	switch {
	case keyType == ssh.KeyAlgoRSA:
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}, true
	case keyType == ssh.KeyAlgoED25519, strings.HasPrefix(keyType, "ecdsa-sha2-"):
		return []string{keyType}, true
	}
	return nil, false
}

var errHostKey = errors.New("another host key than expected")

// Dial logs in to t with signer. The deadline and the end of ctx close the connection, so no step on it can wait longer.
func Dial(ctx context.Context, t Target, signer ssh.Signer) (*Conn, error) {
	algs, ok := HostKeyAlgorithms(t.HostKeyType)
	if !ok {
		return nil, &Error{Kind: HostKey, err: errHostKey}
	}
	presented := ""
	cfg := &ssh.ClientConfig{
		User:              t.User,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyAlgorithms: algs,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if got := ssh.FingerprintSHA256(k); k.Type() != t.HostKeyType || got != t.HostKeyFingerprint {
				presented = got
				return errHostKey
			}
			return nil
		},
	}
	addr := net.JoinHostPort(t.Address, strconv.Itoa(t.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, &Error{Kind: NoConnection, err: err}
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	sc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		stop()
		_ = conn.Close()
		return nil, &Error{Kind: loginKind(presented, err), Presented: presented, err: err}
	}
	return &Conn{Client: ssh.NewClient(sc, chans, reqs), stop: stop}, nil
}

func loginKind(presented string, err error) Kind {
	switch {
	case presented != "":
		return HostKey
	case strings.Contains(err.Error(), "unable to authenticate"):
		return Rejected
	}
	return NoLogin
}
