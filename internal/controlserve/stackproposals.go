package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The text of the refusals that tell nothing of an engine: a deploy service that is off, unknown or has no such stack
// answers alike.
const (
	noSuchStackText = "this host has no such stack"
	noSuchProposal  = "no such proposal"
)

// ErrNotConnected is wrapped by the error of StackSource.Call when the service could not be reached, so nothing was sent.
var ErrNotConnected = errors.New("the deploy service cannot be reached")

// StackProposals answers a question of control.StationStackProposalQuestion, with its arguments as decoded for the
// question, from the deploy services in sources: propose and withdraw go to the one of the engine they name, the list
// asks all of them. The engine is told by nothing but the answer to a stack: an engine that is unknown, off or has no
// such stack is answered alike, with a refusal that is a *control.Error. Every answer of a service is checked.
func StackProposals(ctx context.Context, question string, args any, sources []StackSource) (json.RawMessage, error) {
	switch a := args.(type) {
	case control.StationStackProposeArgs:
		if err := checkPropose(a); err != nil {
			return nil, err
		}
		var p control.StationStackProposal
		if err := callEngine(ctx, question, a.Engine, a, control.CodeNoSuchStack, noSuchStackText, sources, &p); err != nil {
			return nil, err
		}
		return checkedProposal(p, a.Engine)
	case control.StationStackWithdrawArgs:
		if !control.ValidStationProposalID(a.ID) {
			return nil, control.NewError(control.CodeNotFound, noSuchProposal)
		}
		var p control.StationStackProposal
		if err := callEngine(ctx, question, a.Engine, a, control.CodeNotFound, noSuchProposal, sources, &p); err != nil {
			return nil, err
		}
		return checkedProposal(p, a.Engine)
	}
	list, err := askAll(ctx, question, sources, control.StationStackProposalsResult{Proposals: []control.StationStackProposal{}},
		control.StationStackProposalsResult{Unanswered: true})
	if err != nil {
		return nil, err
	}
	return json.Marshal(list)
}

// checkPropose refuses what no deploy service accepts, before the engine is looked at, so the refusal tells nothing
// of it.
func checkPropose(a control.StationStackProposeArgs) error {
	switch {
	case !control.ValidStationStackName(a.Stack):
		return control.NewError(control.CodeInvalid, "the stack name is not valid")
	case !slices.Contains(control.StationStackActions, a.Action):
		return control.NewError(control.CodeInvalid, "the action must be one of "+strings.Join(control.StationStackActions, ", "))
	case utf8.RuneCountInString(a.Reason) > control.ProposalMaxReasonChars:
		return control.NewError(control.CodeInvalid, "the reason may hold at most 500 characters")
	}
	return nil
}

// callEngine sends question to the deploy service of engine and decodes its answer into into. A refusal of a service
// that is off, a Private one that cannot be reached, no service of that engine and a refusal with the code unknown are the refusal of that code and text; a
// refusal of an instance of a user who is no administrator, whose answer is not trusted, is the same, apart from what
// the check of a proposal says.
func callEngine(ctx context.Context, question, engine string, args any, unknown, text string, sources []StackSource, into any) error {
	i := slices.IndexFunc(sources, func(s StackSource) bool { return s.Engine == engine && s.Call != nil })
	if i < 0 {
		return control.NewError(unknown, text)
	}
	raw, err := sources[i].Call(ctx, question, args)
	var refused *control.Error
	switch {
	case errors.As(err, &refused) && refused.Code == control.CodeStationsOff, errors.As(err, &refused) && refused.Code == unknown,
		sources[i].Private && errors.Is(err, ErrNotConnected):
		return control.NewError(unknown, text)
	case err != nil:
		return err
	}
	return json.Unmarshal(raw, into)
}

// checkedProposal is p as the answer of the deploy service of engine; a proposal that is none is an answer that did
// not come.
func checkedProposal(p control.StationStackProposal, engine string) (json.RawMessage, error) {
	p, ok := p.Checked(engine)
	if !ok {
		return nil, errors.New("the answer of the deploy service is not a proposal")
	}
	return json.Marshal(p)
}

// stackList is an answer that every deploy service gives for its own stacks and that is joined for the host.
type stackList[T any] interface {
	Checked(engine string) T
	Join(other T) T
}

// askAll asks every source at the same time and joins what they answer to none. A source that does not answer in
// time counts as unanswered; one that does not answer control stations leaves no trace.
func askAll[T stackList[T]](ctx context.Context, question string, sources []StackSource, none, unanswered T) (T, error) {
	ctx, ended := context.WithCancelCause(ctx)
	defer ended(nil)
	ctx, cancel := context.WithTimeout(ctx, StacksTimeout)
	defer cancel()
	answers := make(chan T, len(sources))
	for _, s := range sources {
		go func() { answers <- askOne(ctx, question, s, none, unanswered, ended) }()
	}
	out := none
	for range sources {
		out = out.Join(<-answers)
	}
	return out, refusedStation(ctx)
}

func askOne[T stackList[T]](ctx context.Context, question string, s StackSource, none, unanswered T, ended context.CancelCauseFunc) T {
	if s.Call == nil {
		return none
	}
	raw, err := s.Call(ctx, question, nil)
	notCoupled(s, err, ended)
	var res T
	if err == nil {
		err = json.Unmarshal(raw, &res)
	}
	var refused *control.Error
	switch {
	case err == nil:
		return res.Checked(s.Engine)
	case s.Private, errors.As(err, &refused) && refused.Code == control.CodeStationsOff:
		return none
	}
	return unanswered
}
