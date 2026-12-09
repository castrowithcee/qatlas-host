// Package controlserve is the forced command of the control station account: it reads the questions of a control
// station as JSON lines from standard input, asks the host service for those of the fixed list, or to swap the key
// of the station, and writes each answer as one JSON line to standard output. The control station is not trusted:
// a request is decoded strictly and bounded in size, a session in questions and time, and no answer carries a path,
// an error text of this host or anything about another control station or host.
package controlserve

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Request is one question of a control station, such as {"v":1,"question":"status"}. Key is the new public key of
// the question control.StationRekeyCommand, in the form of PairRequest.Key, and refuses any other question.
type Request struct {
	V        int     `json:"v"`
	Question string  `json:"question"`
	Key      *string `json:"key,omitempty"`
}

// The limits of one session.
const (
	// MaxLineBytes bounds one request line.
	MaxLineBytes = 1 << 10
	// MaxQuestions bounds the questions of one session; the session ends after the answer to the last one.
	MaxQuestions = 64
	// IdleTimeout bounds the wait for the next question.
	IdleTimeout = time.Minute
	// SessionTimeout bounds a whole session.
	SessionTimeout = 10 * time.Minute
	// AskTimeout bounds one question to the host service.
	AskTimeout = 30 * time.Second
)

// The codes of an answer besides those the host service gives.
const (
	// CodeUnavailable answers a question the host service could not be asked.
	CodeUnavailable = "unavailable"
	// CodeLimit ends a session that reached a limit.
	CodeLimit = "limit"
)

// maxAnswerBytes bounds one answer line: an answer of the host service with the frame around it.
const maxAnswerBytes = control.MaxResponseBytes + 1<<10

// Ask asks the host service one question, a command of control.StationQuestion, and returns its result. A refusal
// of the service is a *control.Error.
type Ask func(ctx context.Context, command string) (json.RawMessage, error)

type line struct {
	raw []byte
	err error
}

// Serve answers questions from in on out until in ends, a request cannot be read, a limit is reached, the key of the
// station was swapped through rekey or ctx ends. It returns only an error of writing out.
func Serve(ctx context.Context, in io.Reader, out io.Writer, ask Ask, rekey Register) error {
	ctx, cancel := context.WithTimeout(ctx, SessionTimeout)
	defer cancel()
	lines := make(chan line)
	go read(ctx, in, lines)
	for n := 1; ; n++ {
		idle := time.NewTimer(IdleTimeout)
		var l line
		select {
		case <-ctx.Done():
			idle.Stop()
			return write(out, failure(CodeLimit, "the session reached its time limit"))
		case <-idle.C:
			return write(out, failure(CodeLimit, "no question arrived in time"))
		case l = <-lines:
			idle.Stop()
		}
		switch {
		case errors.Is(l.err, io.EOF):
			return nil
		case errors.Is(l.err, control.ErrTooLarge):
			return write(out, failure(control.CodeTooLarge, "the request is too large"))
		case l.err != nil:
			return write(out, failure(control.CodeBadRequest, "the request is incomplete"))
		}
		resp, last := answer(ctx, l.raw, ask, rekey)
		if err := write(out, resp); err != nil || last || n >= MaxQuestions {
			return err
		}
	}
}

// read sends every line of in to lines until it fails or ctx ends.
func read(ctx context.Context, in io.Reader, lines chan<- line) {
	br := bufio.NewReaderSize(in, 4096)
	for {
		raw, err := control.ReadFrame(br, MaxLineBytes)
		select {
		case lines <- line{raw: raw, err: err}:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

// answer answers one request line and reports whether it ends the session.
func answer(ctx context.Context, raw []byte, ask Ask, rekey Register) (resp control.Response, last bool) {
	var req Request
	if control.DecodeStrict(raw, &req) != nil || (req.Key != nil && req.Question != control.StationRekeyCommand) {
		return failure(control.CodeBadRequest, "the request is not a valid question"), false
	}
	if req.V != control.Version {
		return failure(control.CodeVersion, fmt.Sprintf("the protocol version is not supported; this host speaks version %d", control.Version)), false
	}
	if req.Question == control.StationRekeyCommand {
		return rekeyAnswer(ctx, req.Key, rekey), true
	}
	if !control.StationQuestion(req.Question) {
		return failure(control.CodeNotAllowed, control.ErrNotAllowed().Message), false
	}
	ctx, cancel := context.WithTimeout(ctx, AskTimeout)
	defer cancel()
	result, err := ask(ctx, req.Question)
	var refused *control.Error
	switch {
	case errors.As(err, &refused):
		// Only the fixed code passes; the message is ours.
		return failure(codeOf(refused.Code), "the host service did not answer the question"), false
	case err != nil:
		return failure(CodeUnavailable, "the host service is not available"), false
	}
	return control.Response{V: control.Version, OK: true, Result: result}, false
}

// codePattern is the form of an error code of the host service.
var codePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func codeOf(code string) string {
	if codePattern.MatchString(code) {
		return code
	}
	return control.CodeInternal
}

func failure(code, message string) control.Response {
	return control.Response{V: control.Version, Error: control.NewError(code, message)}
}

func write(out io.Writer, resp control.Response) error {
	return control.WriteFrame(out, resp, maxAnswerBytes)
}
