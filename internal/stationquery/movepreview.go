package stationquery

import (
	"context"
	"encoding/json"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// MoveLimit bounds the questions of one side of a preview: a host checks each stack in turn.
const MoveLimit = 7 * time.Minute

// MoveAnswers is what a host answered for a preview. Version is its release, empty when it gave none. Old says that it
// does not know the question. Answers and Codes go with the questions: an answer, or nil with the code of the refusal.
type MoveAnswers struct {
	Version string
	Old     bool
	Usage   *control.HostUsageResult
	// Stacks are those the host lists, nil when it did not or was not asked.
	Stacks  *control.StationStacksResult
	Answers []*control.StationMovePreview
	Codes   []string
}

// MovePreview asks the host of p the questions calls in one session, after its release and, with target, its load and
// before its stacks. It only reads. The error is a *ProposalError; an answer that is no valid one ends the session with it.
func MovePreview(ctx context.Context, p pairings.Pairing, keys pairings.Keys, calls []control.StationMovePreviewArgs, target bool) (MoveAnswers, error) {
	var out MoveAnswers
	ctx, cancel := context.WithTimeout(ctx, MoveLimit)
	defer cancel()
	conn, _, err := login(ctx, p, keys)
	if err != nil {
		reason, detail := failed(ctx, err)
		return out, &ProposalError{Reason: reason, Message: detail}
	}
	defer conn.Close()
	sh, err := openShell(conn.Client)
	if err != nil {
		return out, &ProposalError{Reason: reasonOf(ctx, err)}
	}
	defer sh.close()
	if err := askMove(sh, calls, target, &out); err != nil {
		return MoveAnswers{}, &ProposalError{Reason: reasonOf(ctx, err)}
	}
	return out, nil
}

func askMove(sh *shell, calls []control.StationMovePreviewArgs, target bool, out *MoveAnswers) error {
	status, err := roundTrip(sh.in, sh.br, control.StatusCommand)
	if err != nil {
		return err
	}
	var s struct {
		Version string `json:"version"`
	}
	if status != nil && json.Unmarshal(status, &s) != nil {
		return reasonError(ReasonInvalidAnswer)
	}
	out.Version = pairclient.Clean(s.Version)
	if target {
		raw, err := roundTrip(sh.in, sh.br, control.HostUsageCommand)
		if err != nil {
			return err
		}
		var u control.HostUsageResult
		if raw != nil {
			if json.Unmarshal(raw, &u) != nil {
				return reasonError(ReasonInvalidAnswer)
			}
			u = plausible(u)
			out.Usage = &u
		}
	}
	for _, call := range calls {
		if err := askMoveOne(sh, call, out); err != nil || out.Old {
			return err
		}
	}
	if target {
		var res Result
		askStacks(sh.in, sh.br, &res)
		if res.Stacks.Available {
			out.Stacks = &res.Stacks.Value
		}
		return nil
	}
	if sh.br.Buffered() > 0 {
		return reasonError(ReasonInvalidAnswer)
	}
	return nil
}

func askMoveOne(sh *shell, call control.StationMovePreviewArgs, out *MoveAnswers) error {
	args, err := json.Marshal(call)
	if err != nil {
		return err
	}
	resp, err := exchange(sh.in, sh.br, controlserve.Request{V: control.Version, Question: control.StationMovePreviewCommand, Args: args})
	if err != nil {
		return err
	}
	if !resp.OK && resp.Error != nil && len(resp.Result) == 0 {
		switch resp.Error.Code {
		// An older release does not know the question or its arguments.
		case control.CodeNotAllowed, control.CodeBadRequest, control.CodeVersion:
			out.Old = true
		}
		out.Answers, out.Codes = append(out.Answers, nil), append(out.Codes, pairclient.Clean(resp.Error.Code))
		return nil
	}
	var got control.StationMovePreview
	ok := resp.OK && resp.Error == nil && json.Unmarshal(resp.Result, &got) == nil
	if ok {
		got, ok = got.Checked(call)
	}
	if !ok {
		return reasonError(ReasonInvalidAnswer)
	}
	out.Answers, out.Codes = append(out.Answers, &got), append(out.Codes, "")
	return nil
}
