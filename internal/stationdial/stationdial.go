// Package stationdial connects a control station to a host, directly or over qrelay: it logs in over SSH and accepts
// only the host key the station expects, on every way, so nothing is sent to another host. It sends no question, so the
// way changes only before the first one.
package stationdial

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"

	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// Target is the host to connect to, by its address, over qrelay or both, and the host key it has to present.
type Target struct {
	Address            string
	Port               int
	Relay              *pairings.Relay
	HostKeyType        string
	HostKeyFingerprint string
	// User is the account on the host to log in as.
	User string
}

// Conn is an open login. Close ends it.
type Conn struct {
	Client *ssh.Client
	// Route is the way it took: control.RouteDirect or control.RouteRelay.
	Route string
	stop  func() bool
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
	// RelayFailed: the way over qrelay did not come about, and neither did the direct one, where there is one.
	RelayFailed
)

// Error is the only error of Dial.
type Error struct {
	Kind Kind
	// Presented is the fingerprint of the other key the host presented.
	Presented string
	// Code is one of the control.CodeRelay constants and Said what qrelay said, which the caller cleans before it shows
	// it. Both belong to RelayFailed.
	Code, Said string
	err        error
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

// login logs in to t on one way with signer. limit bounds the login, 0 does not; the deadline and the end of ctx close the
// connection, so no step on it can wait longer.
func (t Target) login(ctx context.Context, route string, limit time.Duration, signer ssh.Signer) (*Conn, error) {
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
	attempt, cancel := ctx, context.CancelFunc(func() {})
	if limit > 0 {
		attempt, cancel = context.WithTimeout(ctx, limit)
	}
	defer cancel()
	conn, err := t.open(attempt, route)
	if err != nil {
		return nil, err
	}
	if dl, ok := attempt.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	release := context.AfterFunc(attempt, func() { _ = conn.Close() })
	sc, chans, reqs, err := ssh.NewClientConn(conn, "", cfg)
	if !release() && err == nil {
		err = attempt.Err()
	}
	if err != nil {
		_ = conn.Close()
		return nil, loginError(conn, presented, err)
	}
	dl, _ := ctx.Deadline()
	_ = conn.SetDeadline(dl)
	return &Conn{Client: ssh.NewClient(sc, chans, reqs), Route: route, stop: context.AfterFunc(ctx, func() { _ = conn.Close() })}, nil
}

func (t Target) open(ctx context.Context, route string) (net.Conn, error) {
	if route == control.RouteRelay {
		return openRelay(*t.Relay)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(t.Address, strconv.Itoa(t.Port)))
	if err != nil {
		return nil, &Error{Kind: NoConnection, err: err}
	}
	return conn, nil
}

// loginError is the error for a login on conn, which is closed, that failed with err.
func loginError(conn net.Conn, presented string, err error) error {
	switch {
	case presented != "":
		return &Error{Kind: HostKey, Presented: presented, err: err}
	case strings.Contains(err.Error(), "unable to authenticate"):
		return &Error{Kind: Rejected, err: err}
	}
	if r, ok := conn.(*relayConn); ok {
		return r.failure(err)
	}
	return &Error{Kind: NoLogin, err: err}
}
