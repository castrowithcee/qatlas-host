// Package controlserve is the forced command of the control station accounts: it reads the questions of a control
// station as JSON lines from standard input, asks the host service for those of the fixed lists, the deploy services for
// the stacks and their handovers, or the host service to swap the key of the station, and writes each answer as one JSON line to standard output. Whether the role of the station may
// ask a question about proposals is left to the host service, which takes the role from the account and logs a
// refusal. The control station is not trusted: a request is decoded strictly and bounded in size, a session in
// questions and time, and no answer carries a path, an error text of this host or anything about another control
// station or host.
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
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// Request is one question of a control station, such as {"v":1,"question":"status"}. Key is the new public key of
// the question control.StationRekeyCommand, in the form of PairRequest.Key, and refuses any other question. Args are
// the arguments of the questions about proposals that take some and refuse any other question.
type Request struct {
	V        int             `json:"v"`
	Question string          `json:"question"`
	Args     json.RawMessage `json:"args,omitempty"`
	Key      *string         `json:"key,omitempty"`
}

// The limits of one session.
const (
	// MaxPairLineBytes bounds the line of a pairing; control.StationMaxQuestion bounds that of a question.
	MaxPairLineBytes = 1 << 10
	// MaxQuestions bounds the questions of one session; the session ends after the answer to the last one. An answered
	// piece of an archive does not count, so only SessionTimeout bounds those.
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

// Ask asks the service that answers it one question, a command of control.StationQuestion or
// control.StationProposalQuestion, control.StationBackupKeysCommand or control.StationStacksCommand, with its
// arguments, nil for none, and returns its result. A refusal of the service is a *control.Error.
type Ask func(ctx context.Context, command string, args any) (json.RawMessage, error)

type line struct {
	raw []byte
	err error
}

// Serve answers questions from in on out until in ends, a request cannot be read, a limit is reached, the key of the
// station was swapped through rekey or ctx ends. role is that of the account this process runs as; it bounds the
// size of a request and refuses the role read the questions about proposals for stacks and handovers. It returns only an error of writing out.
func Serve(ctx context.Context, in io.Reader, out io.Writer, role string, ask Ask, rekey Register) error {
	ctx, cancel := context.WithTimeout(ctx, SessionTimeout)
	defer cancel()
	lines := make(chan line)
	go read(ctx, in, control.StationMaxFrame(role), lines)
	for n := 0; ; {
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
		resp, end := answer(ctx, l.raw, role, ask, rekey)
		if end != sessionPiece {
			n++
		}
		if err := write(out, resp); err != nil || end == sessionEnds || n >= MaxQuestions {
			return err
		}
	}
}

// read sends every line of in, of at most limit bytes, to lines until it fails or ctx ends.
func read(ctx context.Context, in io.Reader, limit int, lines chan<- line) {
	br := bufio.NewReaderSize(in, 4096)
	for {
		raw, err := control.ReadFrame(br, limit)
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

// What an answer means for the session: it goes on, it goes on and the question does not count, or it ends.
type sessionStep int

const (
	sessionGoesOn sessionStep = iota
	sessionPiece
	sessionEnds
)

// answer answers one request line of a station of role and says what that means for the session.
func answer(ctx context.Context, raw []byte, role string, ask Ask, rekey Register) (control.Response, sessionStep) {
	var req Request
	err := control.DecodeStrict(raw, &req)
	if len(raw) > control.StationMaxQuestion(role, req.Question) {
		return failure(control.CodeTooLarge, "the request is too large"), sessionEnds
	}
	if err != nil || (req.Key != nil && req.Question != control.StationRekeyCommand) {
		return failure(control.CodeBadRequest, "the request is not a valid question"), sessionGoesOn
	}
	if req.V != control.Version {
		return failure(control.CodeVersion, fmt.Sprintf("the protocol version is not supported; this host speaks version %d", control.Version)), sessionGoesOn
	}
	if req.Question == control.StationRekeyCommand {
		return rekeyAnswer(ctx, req.Key, rekey), sessionEnds
	}
	if !known(req.Question, role) {
		return failure(control.CodeNotAllowed, control.ErrNotAllowed().Message), sessionGoesOn
	}
	args, ok := arguments(req)
	if !ok {
		return failure(control.CodeBadRequest, "the request is not a valid question"), sessionGoesOn
	}
	ctx, cancel := context.WithTimeout(ctx, AskTimeout)
	defer cancel()
	result, err := ask(ctx, req.Question, args)
	var refused *control.Error
	switch {
	case errors.As(err, &refused):
		return refusal(req.Question, refused), sessionGoesOn
	case errors.Is(err, control.ErrTooLarge):
		return failure(control.CodeTooLarge, "the request is too large"), sessionGoesOn
	case err != nil:
		return failure(CodeUnavailable, "the host service is not available"), sessionGoesOn
	case control.StationHandoverTransfer(req.Question):
		return control.Response{V: control.Version, OK: true, Result: result}, sessionPiece
	}
	return control.Response{V: control.Version, OK: true, Result: result}, sessionGoesOn
}

// known reports whether question is one of the fixed lists. One about an order, a proposal for a stack
// or a handover is none for the role read, whatever engine
// it names, since the refusals of the deploy services would tell which engines there are.
func known(question, role string) bool {
	return control.StationQuestion(question) || control.StationProposalQuestion(question) ||
		role == control.StationRolePropose && (control.StationStackProposalQuestion(question) || control.StationHandoverQuestion(question) || question == control.StationMovePreviewCommand || control.StationOrderQuestion(question) || control.StationStackOrderQuestion(question)) ||
		question == control.StationBackupKeysCommand || question == control.StationStacksCommand
}

// arguments decodes the arguments of req strictly, so nothing but their fields reaches the host service.
func arguments(req Request) (args any, ok bool) {
	if control.StationHandoverQuestion(req.Question) {
		return control.DecodeStationHandover(req.Question, req.Args)
	}
	switch req.Question {
	case control.StationMovePreviewCommand:
		var a control.StationMovePreviewArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationProposeCommand:
		var a control.StationProposeArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationDeviceCommand:
		var a control.StationDeviceArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationProfileCommand:
		var a control.StationProfileArgs
		err := control.DecodeStrict(req.Args, &a)
		// Invalid UTF-8 is refused before it is replaced on the way to the host service.
		return a, err == nil && utf8.Valid(req.Args)
	case control.StationWithdrawCommand:
		var a control.ProposalIDArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationOrderCommand:
		var a control.StationOrderArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationOrderStatusCommand:
		var a control.StationOrderStatusArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationStackOrderCommand:
		var a control.StationStackOrderArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationStackOrderStatusCommand:
		var a control.StationStackOrderStatusArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationStackProposeCommand:
		var a control.StationStackProposeArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	case control.StationStackWithdrawCommand:
		var a control.StationStackWithdrawArgs
		err := control.DecodeStrict(req.Args, &a)
		return a, err == nil
	}
	return nil, len(req.Args) == 0
}

// refusal is the answer to question for the refusal e of the host service. Only the fixed code passes and the message
// is ours, but for what the check of a proposal says about it: that check reads nothing from the host.
func refusal(question string, e *control.Error) control.Response {
	code := codeOf(e.Code)
	if control.StationHandoverQuestion(question) {
		return handoverRefusal(question, code)
	}
	if question == control.StationMovePreviewCommand {
		return movePreviewRefusal(code)
	}
	if e, ok := control.ErrOrder(code); ok && (control.StationOrderQuestion(question) || control.StationStackOrderQuestion(question)) {
		return failure(e.Code, e.Message)
	}
	if control.StationStackProposalQuestion(question) {
		switch code {
		case control.CodeInvalid, control.CodeProposalLimit:
			return failure(code, proposals.Printable(e.Message))
		case control.CodeNoSuchStack:
			return failure(code, noSuchStackText)
		case control.CodeNotFound:
			return failure(code, noSuchProposal)
		case control.CodeNotAllowed:
			return failure(code, control.ErrNotAllowed().Message)
		}
	}
	if control.StationProposalQuestion(question) {
		switch code {
		case control.CodeInvalid, control.CodeProposalLimit:
			return failure(code, proposals.Printable(e.Message))
		case control.CodeNotFound:
			return failure(code, "no such proposal")
		case control.CodeNotAllowed:
			return failure(code, control.ErrNotAllowed().Message)
		}
	}
	return failure(code, "the host service did not answer the question")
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
