// Package pairclient is the side of a control station in the pairing: it connects to the host that made a token
// with the single-use key of the token, checks the host key against the token, hands over its own public key and
// reads the answer. The other host is not trusted: its answer is bounded, decoded strictly and cleaned before any
// text of it is shown.
package pairclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// Limit bounds the whole exchange: the limit of the other host for a pairing and a little more, so that its answer
// still arrives.
const Limit = controlserve.PairTimeout + 15*time.Second

// maxAnswer bounds the answer line of the other host.
const maxAnswer = 4 << 10

// maxShown bounds the text of the other host that reaches a message.
const maxShown = 200

// Redeem pairs key, the permanent public key of this instance, with the host of tok and returns the id the host
// registered it under. limit bounds the whole exchange. The error is a *control.Error: a failure before anything
// was sent is certain, one after it (CodePairUnclear) leaves the other host possibly paired.
func Redeem(ctx context.Context, tok pairtoken.Token, key ssh.PublicKey, limit time.Duration) (string, error) {
	signer, err := ssh.ParsePrivateKey([]byte(tok.Key))
	algs, known := HostKeyAlgorithms(tok.HostKeyType)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || !known {
		return "", control.NewError(control.CodeTokenInvalid, "the token holds a key or a host key type this program cannot use")
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	client, err := connect(ctx, tok, signer, algs)
	if err != nil {
		return "", err
	}
	defer func() { _ = client.Close() }()
	return exchange(client, tok, key)
}

// HostKeyAlgorithms returns the one algorithm family the station accepts for the host key type of the token.
func HostKeyAlgorithms(keyType string) ([]string, bool) {
	switch {
	case keyType == ssh.KeyAlgoRSA:
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}, true
	case keyType == ssh.KeyAlgoED25519, strings.HasPrefix(keyType, "ecdsa-sha2-"):
		return []string{keyType}, true
	}
	return nil, false
}

func connect(ctx context.Context, tok pairtoken.Token, signer ssh.Signer, algs []string) (*ssh.Client, error) {
	var mismatch error
	cfg := &ssh.ClientConfig{
		User:              control.StationLogin(tok.Role),
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyAlgorithms: algs,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if got := ssh.FingerprintSHA256(k); k.Type() != tok.HostKeyType || got != tok.HostKeyFingerprint {
				mismatch = control.NewError(control.CodeHostKeyMismatch, fmt.Sprintf(
					"the host presented the host key %s, but the token names %s; nothing was sent", got, tok.HostKeyFingerprint))
				return mismatch
			}
			return nil
		},
	}
	addr := net.JoinHostPort(tok.Address, strconv.Itoa(tok.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, unreachable("no connection to " + addr)
	}
	// The deadline and the end of ctx close the connection, so no step below can wait longer than the limit.
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	context.AfterFunc(ctx, func() { _ = conn.Close() })
	sc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		if mismatch != nil {
			return nil, mismatch
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, unreachable("the host did not accept the single-use key of the token: it was used already, it expired or it was taken back")
		}
		return nil, unreachable("the SSH login to " + addr + " failed")
	}
	return ssh.NewClient(sc, chans, reqs), nil
}

func unreachable(msg string) *control.Error {
	return control.NewError(control.CodePairUnreachable, msg)
}

var errUnclear = control.NewError(control.CodePairUnclear,
	"the key was sent, but no valid answer came back; the other host may be paired already")

// exchange sends the request line and reads the one answer line.
func exchange(client *ssh.Client, tok pairtoken.Token, key ssh.PublicKey) (string, error) {
	line, err := json.Marshal(controlserve.PairRequest{V: control.Version, Key: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))})
	if err != nil {
		return "", err
	}
	sess, err := client.NewSession()
	if err != nil {
		return "", unreachable("the host did not open a session")
	}
	defer func() { _ = sess.Close() }()
	sess.Stdin = strings.NewReader(string(line) + "\n")
	out, err := sess.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := sess.Shell(); err != nil {
		return "", unreachable("the host did not start the pairing")
	}
	raw, err := io.ReadAll(io.LimitReader(out, maxAnswer+1))
	if err != nil || len(raw) > maxAnswer {
		return "", errUnclear
	}
	return parseAnswer(raw, tok.ID)
}

type answer struct {
	V      int  `json:"v"`
	OK     bool `json:"ok"`
	Result *struct {
		ID string `json:"id"`
	} `json:"result"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// parseAnswer reads exactly one line. Only a complete, well-formed answer decides; anything else is unclear.
func parseAnswer(raw []byte, id string) (string, error) {
	text, ok := strings.CutSuffix(string(raw), "\n")
	var a answer
	if !ok || strings.Contains(text, "\n") || control.DecodeStrict([]byte(text), &a) != nil || a.V != control.Version {
		return "", errUnclear
	}
	switch {
	case a.OK && a.Result != nil && a.Error == nil && a.Result.ID == id:
		return id, nil
	case !a.OK && a.Error != nil && a.Result == nil:
		return "", refusal(a.Error.Code, a.Error.Message)
	}
	return "", errUnclear
}

func refusal(code, message string) error {
	if code == control.CodeNoInvitation {
		return control.NewError(control.CodeNoInvitation,
			"the host has no valid invitation for this token: it was used already, it expired or it was taken back")
	}
	return control.NewError(control.CodePairRefused, fmt.Sprintf("the host refused the pairing (%s): %s", Clean(code), Clean(message)))
}

// Clean makes text of the other host safe to show: no control or unprintable character, at most maxShown.
func Clean(s string) string { return CleanTo(s, maxShown) }

// CleanTo is Clean with a limit of limit characters.
func CleanTo(s string, limit int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == limit {
			b.WriteString("...")
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
			n++
		}
	}
	return b.String()
}
