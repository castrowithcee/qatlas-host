// Package stationquery is the side of a control station that asks a coupled host: it logs in over SSH with the
// permanent key of this instance, checks the host key against the pairing, asks the fixed questions of the
// forced command and returns what the host answered. The host is not trusted: every answer line is bounded,
// decoded strictly and checked, its texts are cleaned and its numbers limited before anything is shown. The
// station only sends questions, the proposals of a person and, to swap its key, the public half of its new key,
// never anything else about itself or another host.
package stationquery

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// Limit bounds one query of a host from the connection to the last answer.
const Limit = 20 * time.Second

// maxAnswer bounds one answer line, as the forced command bounds its own: a result of the host service and
// the frame around it.
const maxAnswer = control.MaxResponseBytes + 1<<10

// State is whether the host answered.
type State string

// The states of a host.
const (
	StateReachable   State = "reachable"
	StateUnreachable State = "unreachable"
)

// Reason says why a host is unreachable.
type Reason string

// The reasons of StateUnreachable.
const (
	// ReasonNoConnection: no TCP connection, or the SSH handshake failed.
	ReasonNoConnection Reason = "no-connection"
	// ReasonHostKey: the host presented another key than the pairing names; nothing was sent.
	ReasonHostKey Reason = "host-key"
	// ReasonRejected: the host did not accept the key of this instance, so the access was taken back or removed.
	ReasonRejected Reason = "rejected"
	// ReasonInvalidAnswer: the host answered with something that is no valid answer.
	ReasonInvalidAnswer Reason = "invalid-answer"
	// ReasonTimeout: the host did not answer within the limit.
	ReasonTimeout Reason = "timeout"
)

// Reading is one piece of information of a host. Available is false when the host does not give it: it
// refused or does not know the question, or this version has no question for it. That is a state of its own,
// not an empty value.
type Reading[T any] struct {
	Available bool
	Value     T
}

// Result is what one query learned about a host. Reason is set only when the host is unreachable, and then no
// reading is available.
type Result struct {
	State     State
	Reason    Reason
	CheckedAt time.Time

	Version Reading[string]
	// DisplayName is the display name the host gave itself: empty when it gave none, an older version does not know
	// the field or the name is not valid text. It is content of another host.
	DisplayName string
	Usage       Reading[control.HostUsageResult]
	Alerts      Reading[[]control.StationAlert]
	LastBackup  Reading[control.StationBackupResult]
	OpenUpdates Reading[control.HostUpdatesResult]
	// BackupKeys are encrypted to this station; nothing but their form is checked.
	BackupKeys Reading[control.StationBackupKeysResult]
}

// Name is how a host is called: its address, with the port when it is not 22.
func Name(p pairings.Pairing) string {
	if p.Port == 22 {
		return p.Address
	}
	return net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
}

// Query asks the host of p with signer, the permanent key of this instance, and returns what it learned. It
// never returns an error: a host that cannot be asked is a result.
func Query(ctx context.Context, p pairings.Pairing, signer ssh.Signer) Result {
	res := Result{CheckedAt: time.Now().UTC()}
	ctx, cancel := context.WithTimeout(ctx, Limit)
	defer cancel()
	if err := ask(ctx, p, signer, &res); err != nil {
		res = Result{State: StateUnreachable, Reason: reasonOf(ctx, err), CheckedAt: res.CheckedAt}
		return res
	}
	res.State = StateReachable
	return res
}

type reasonError Reason

func (e reasonError) Error() string { return string(e) }

func reasonOf(ctx context.Context, err error) Reason {
	var r reasonError
	dl, ok := ctx.Deadline()
	switch {
	// The deadline of the connection can fire a moment before ctx reports its end.
	case ctx.Err() != nil, ok && !time.Now().Before(dl):
		return ReasonTimeout
	case errors.As(err, &r):
		return Reason(r)
	}
	return ReasonNoConnection
}

func ask(ctx context.Context, p pairings.Pairing, signer ssh.Signer, res *Result) error {
	client, done, err := dial(ctx, p, signer)
	if err != nil {
		return err
	}
	defer done()
	return converse(client, res)
}

// dial logs in to the host of p with signer and accepts only the host key of the pairing, so nothing is sent to
// another host. The deadline and the end of ctx close the connection, so no step on it can wait longer; done
// closes it.
func dial(ctx context.Context, p pairings.Pairing, signer ssh.Signer) (client *ssh.Client, done func(), err error) {
	algs, ok := pairclient.HostKeyAlgorithms(p.HostKeyType)
	if !ok {
		return nil, nil, reasonError(ReasonHostKey)
	}
	var mismatch bool
	cfg := &ssh.ClientConfig{
		User:              control.StationLogin(p.Role),
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyAlgorithms: algs,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if k.Type() != p.HostKeyType || ssh.FingerprintSHA256(k) != p.HostKeyFingerprint {
				mismatch = true
				return errors.New("host key mismatch")
			}
			return nil
		},
	}
	addr := net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	sc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		stop()
		_ = conn.Close()
	}
	switch {
	case mismatch:
		return nil, nil, reasonError(ReasonHostKey)
	case err != nil && strings.Contains(err.Error(), "unable to authenticate"):
		return nil, nil, reasonError(ReasonRejected)
	case err != nil:
		return nil, nil, err
	}
	client = ssh.NewClient(sc, chans, reqs)
	return client, func() { stop(); _ = client.Close() }, nil
}

// shell is one session of the forced command, with its input and a reader of its output.
type shell struct {
	sess *ssh.Session
	in   io.WriteCloser
	br   *bufio.Reader
}

func openShell(client *ssh.Client) (*shell, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	sh := &shell{sess: sess}
	out, err := sess.StdoutPipe()
	if err == nil {
		sh.in, err = sess.StdinPipe()
	}
	if err == nil {
		err = sess.Shell()
	}
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	sh.br = bufio.NewReaderSize(out, 4096)
	return sh, nil
}

func (sh *shell) close() {
	_ = sh.in.Close()
	_ = sh.sess.Close()
}

// converse asks the questions one after the other in one session. An answer that is no valid answer ends the
// session: after it nothing the host says can be tied to a question.
func converse(client *ssh.Client, res *Result) error {
	sh, err := openShell(client)
	if err != nil {
		return err
	}
	defer sh.close()
	in, br := sh.in, sh.br

	status, err := roundTrip(in, br, control.StatusCommand)
	if err != nil {
		return err
	}
	if status != nil {
		var s struct {
			Version     string `json:"version"`
			DisplayName string `json:"display_name"`
		}
		if json.Unmarshal(status, &s) != nil {
			return reasonError(ReasonInvalidAnswer)
		}
		res.Version = Reading[string]{Available: true, Value: pairclient.Clean(s.Version)}
		// An invalid name is no name, never a cleaned one.
		res.DisplayName, _ = displayname.Parse(s.DisplayName)
	}
	usage, err := roundTrip(in, br, control.HostUsageCommand)
	if err != nil {
		return err
	}
	if usage != nil {
		var u control.HostUsageResult
		if json.Unmarshal(usage, &u) != nil {
			return reasonError(ReasonInvalidAnswer)
		}
		res.Usage = Reading[control.HostUsageResult]{Available: true, Value: plausible(u)}
	}
	alerts, err := roundTrip(in, br, control.HostAlertsCommand)
	if err != nil {
		return err
	}
	if alerts != nil {
		var a control.StationAlertsResult
		if json.Unmarshal(alerts, &a) != nil {
			return reasonError(ReasonInvalidAnswer)
		}
		res.Alerts = Reading[[]control.StationAlert]{Available: true, Value: cleanAlerts(a.OOM)}
	}
	if err := askReadings(in, br, res); err != nil {
		return err
	}
	if br.Buffered() > 0 {
		return reasonError(ReasonInvalidAnswer)
	}
	askBackupKeys(in, br, res)
	return nil
}

// maxAlerts bounds the alerts taken from a host; the newest are kept.
const maxAlerts = 50

func cleanAlerts(in []control.StationAlert) []control.StationAlert {
	in = in[max(len(in)-maxAlerts, 0):]
	out := make([]control.StationAlert, len(in))
	for i, a := range in {
		out[i] = control.StationAlert{Time: a.Time.UTC(), Program: pairclient.Clean(a.Program), Service: pairclient.Clean(a.Service)}
	}
	return out
}

// roundTrip sends one question and reads its answer line. A nil result with no error is a refusal of the host.
func roundTrip(in io.Writer, br *bufio.Reader, question string) (json.RawMessage, error) {
	resp, err := exchange(in, br, struct {
		V        int    `json:"v"`
		Question string `json:"question"`
	}{control.Version, question})
	if err != nil {
		return nil, err
	}
	switch {
	case resp.OK && resp.Error == nil && len(resp.Result) > 0:
		return resp.Result, nil
	case !resp.OK && resp.Error != nil && len(resp.Result) == 0:
		return nil, nil
	}
	return nil, reasonError(ReasonInvalidAnswer)
}

// exchange sends the request line req and reads one answer line, bounded and strictly decoded.
func exchange(in io.Writer, br *bufio.Reader, req any) (control.Response, error) {
	var resp control.Response
	if br.Buffered() > 0 {
		return resp, reasonError(ReasonInvalidAnswer)
	}
	line, err := json.Marshal(req)
	if err != nil {
		return resp, err
	}
	if _, err := in.Write(append(line, '\n')); err != nil {
		return resp, err
	}
	raw, err := control.ReadFrame(br, maxAnswer)
	if err != nil {
		return resp, reasonError(ReasonInvalidAnswer)
	}
	if control.DecodeStrict(raw, &resp) != nil || resp.V != control.Version {
		return resp, reasonError(ReasonInvalidAnswer)
	}
	return resp, nil
}
