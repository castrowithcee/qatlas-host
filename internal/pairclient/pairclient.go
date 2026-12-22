// Package pairclient is the side of a control station in the pairing: it connects to the host that made a token
// with the single-use key of the token, checks the host key against the token, hands over its own public key and
// reads the answer. The other host is not trusted: its answer is bounded, decoded strictly and cleaned before any
// text of it is shown.
package pairclient

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/stationdial"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
)

// Limit bounds the whole exchange: the limit of the other host for a pairing and a little more, so that its answer
// still arrives.
const Limit = controlserve.PairTimeout + 15*time.Second

// maxAnswer bounds the answer line of the other host.
const maxAnswer = 4 << 10

// maxShown bounds the text of the other host that reaches a message.
const maxShown = 200

// Result is what the host answered to a pairing.
type Result struct {
	// ID is the id the host registered the station under.
	ID string
	// KeepsBackupKeys says that the host took the recipient and will encrypt its backup keys to it.
	KeepsBackupKeys bool
}

// errFieldUnknown is the answer of a host of an earlier release to a recipient; it kept the invitation.
var errFieldUnknown = errors.New("the host does not know the recipient of the backup keys")

// Redeem pairs key, the permanent public key of this instance, with the host of tok: at its address, unless that is empty,
// and over relay, unless that is nil. recipient is what the host shall
// encrypt its backup keys to; a host of an earlier release refuses the request with it and is asked once more without
// it. limit bounds the whole exchange. The error is a *control.Error: a failure before anything
// was sent is certain, one after it (CodePairUnclear) leaves the other host possibly paired.
func Redeem(ctx context.Context, tok pairtoken.Token, relay *pairings.Relay, key ssh.PublicKey, recipient string, limit time.Duration) (Result, error) {
	signer, err := ssh.ParsePrivateKey([]byte(tok.Key))
	_, known := stationdial.HostKeyAlgorithms(tok.HostKeyType)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || !known {
		return Result{}, control.NewError(control.CodeTokenInvalid, "the token holds a key or a host key type this program cannot use")
	}
	req := controlserve.PairRequest{V: control.Version, Key: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))}
	// Only the host of such a token knows the field; every other one refuses it.
	if tok.OwnServer {
		if req.Voucher, err = stationorder.Vouch(signer, tok.HostKeyFingerprint, tok.ID, strings.TrimPrefix(req.Key, ssh.KeyAlgoED25519+" ")); err != nil {
			return Result{}, control.NewError(control.CodeTokenInvalid, "the single-use key of the token cannot vouch for the key of this program")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	attempt := func(recipient string) (Result, error) {
		conn, err := connect(ctx, tok, relay, signer)
		if err != nil {
			return Result{}, err
		}
		defer conn.Close()
		req.Escrow = recipient
		return exchange(conn.Client, tok.ID, req)
	}
	res, err := attempt(recipient)
	if errors.Is(err, errFieldUnknown) {
		return attempt("")
	}
	return res, err
}

func connect(ctx context.Context, tok pairtoken.Token, relay *pairings.Relay, signer ssh.Signer) (*stationdial.Conn, error) {
	conn, err := stationdial.Dial(ctx, stationdial.Target{Address: tok.Address, Port: tok.Port, Relay: relay, HostKeyType: tok.HostKeyType,
		HostKeyFingerprint: tok.HostKeyFingerprint, User: control.StationLogin(tok.Role)}, signer)
	if err == nil {
		return conn, nil
	}
	addr := net.JoinHostPort(tok.Address, strconv.Itoa(tok.Port))
	var d *stationdial.Error
	switch {
	case !errors.As(err, &d) || d.Kind == stationdial.NoConnection:
		return nil, unreachable("no connection to " + addr)
	case d.Kind == stationdial.RelayFailed:
		return nil, control.NewError(d.Code, control.RelayText(d.Code, CleanTo(d.Said, 2*maxShown), tok.Address != ""))
	case d.Kind == stationdial.HostKey:
		return nil, control.NewError(control.CodeHostKeyMismatch, fmt.Sprintf(
			"the host presented the host key %s, but the token names %s; nothing was sent", d.Presented, tok.HostKeyFingerprint))
	case d.Kind == stationdial.Rejected:
		return nil, unreachable("the host did not accept the single-use key of the token: it was used already, it expired or it was taken back")
	}
	return nil, unreachable("the SSH login to " + addr + " failed")
}

func unreachable(msg string) *control.Error {
	return control.NewError(control.CodePairUnreachable, msg)
}

var errUnclear = control.NewError(control.CodePairUnclear,
	"the key was sent, but no valid answer came back; the other host may be paired already")

// exchange sends the request line and reads the one answer line.
func exchange(client *ssh.Client, id string, req controlserve.PairRequest) (Result, error) {
	line, err := json.Marshal(req)
	if err != nil {
		return Result{}, err
	}
	sess, err := client.NewSession()
	if err != nil {
		return Result{}, unreachable("the host did not open a session")
	}
	defer func() { _ = sess.Close() }()
	sess.Stdin = strings.NewReader(string(line) + "\n")
	out, err := sess.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	if err := sess.Shell(); err != nil {
		return Result{}, unreachable("the host did not start the pairing")
	}
	raw, err := io.ReadAll(io.LimitReader(out, maxAnswer+1))
	if err != nil || len(raw) > maxAnswer {
		return Result{}, errUnclear
	}
	return parseAnswer(raw, id, req.Escrow != "")
}

type answer struct {
	V      int  `json:"v"`
	OK     bool `json:"ok"`
	Result *struct {
		ID     string `json:"id"`
		Escrow bool   `json:"escrow"`
	} `json:"result"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// parseAnswer reads exactly one line. Only a complete, well-formed answer decides; anything else is unclear. asked
// says that the request held a recipient.
func parseAnswer(raw []byte, id string, asked bool) (Result, error) {
	text, ok := strings.CutSuffix(string(raw), "\n")
	var a answer
	if !ok || strings.Contains(text, "\n") || control.DecodeStrict([]byte(text), &a) != nil || a.V != control.Version {
		return Result{}, errUnclear
	}
	switch {
	case a.OK && a.Result != nil && a.Error == nil && a.Result.ID == id && (asked || !a.Result.Escrow):
		return Result{ID: id, KeepsBackupKeys: a.Result.Escrow}, nil
	case !a.OK && a.Error != nil && a.Result == nil:
		return Result{}, refusal(a.Error.Code, a.Error.Message, asked)
	}
	return Result{}, errUnclear
}

// refusal is the error for a refusal of the host; asked is that of parseAnswer.
func refusal(code, message string, asked bool) error {
	if asked && code == control.CodeBadRequest {
		return errFieldUnknown
	}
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
