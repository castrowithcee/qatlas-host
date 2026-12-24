package stationquery

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// ReasonUnsupported: the host does not know the question, as an older version. The other reasons of a question about
// proposals are those of Query, ReasonRefused with the code and text of the host, and ReasonUnclear when a proposal or
// a withdrawal was sent without a valid answer.
const ReasonUnsupported Reason = "unsupported"

// ProposalError says why a question about proposals has no result. Code and Message are the cleaned ones of the host
// for ReasonRefused; with a reason of the way over qrelay Message is what qrelay said, cleaned. With every reason but ReasonUnclear the host stored and withdrew nothing.
type ProposalError struct {
	Reason        Reason
	Code, Message string
}

func (e *ProposalError) Error() string { return string(e.Reason) }

// The bounds of what a host may claim about its proposals. A host keeps at most 100 of one station.
const (
	maxProposals    = 100
	maxProposalArgs = 64
)

// proposalID is the form of the id of a proposal of a host.
var proposalID = regexp.MustCompile(`^` + control.HostProposalIDPrefix + `[0-9a-z]{1,64}$`)

// ValidProposalID reports whether id has the form of the id of a proposal of a host.
func ValidProposalID(id string) bool { return proposalID.MatchString(id) }

// Propose submits a proposal to the host of p, logged in with the key of keys the host holds. The error is a
// *ProposalError. It sends the proposal at most once.
func Propose(ctx context.Context, p pairings.Pairing, keys pairings.Keys, args control.StationProposeArgs) (control.StationProposal, error) {
	raw, err := askProposals(ctx, p, keys, control.StationProposeCommand, args)
	if err != nil {
		return control.StationProposal{}, err
	}
	got, ok := readProposal(raw)
	if !ok || got.State != control.ProposalOpen || got.Action != args.Action || !slices.Equal(got.Args, args.Args) {
		return control.StationProposal{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}

// Withdraw withdraws the open proposal id of this station on the host of p, as Propose submits one.
func Withdraw(ctx context.Context, p pairings.Pairing, keys pairings.Keys, id string) (control.StationProposal, error) {
	raw, err := askProposals(ctx, p, keys, control.StationWithdrawCommand, control.ProposalIDArgs{ID: id})
	if err != nil {
		return control.StationProposal{}, err
	}
	got, ok := readProposal(raw)
	if !ok || got.ID != id || got.State != control.ProposalWithdrawn {
		return control.StationProposal{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}

// Proposals lists the proposals of this station on the host of p. The error is a *ProposalError.
func Proposals(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (control.StationProposalsResult, error) {
	res := control.StationProposalsResult{Proposals: []control.StationProposal{}}
	raw, err := askProposals(ctx, p, keys, control.StationProposalsCommand, nil)
	if err != nil {
		return res, err
	}
	var got struct {
		Proposals     []json.RawMessage `json:"proposals"`
		More          bool              `json:"more"`
		Devices       bool              `json:"devices"`
		ProfileFormat int               `json:"profile_format"`
	}
	if json.Unmarshal(raw, &got) != nil {
		return res, &ProposalError{Reason: ReasonInvalidAnswer}
	}
	res.Devices = got.Devices
	if got.ProfileFormat > 0 && got.ProfileFormat <= maxProfileFormat {
		res.ProfileFormat = got.ProfileFormat
	}
	res.More = got.More || len(got.Proposals) > maxProposals
	for _, r := range got.Proposals[:min(len(got.Proposals), maxProposals)] {
		one, ok := readProposal(r)
		if !ok {
			return control.StationProposalsResult{}, &ProposalError{Reason: ReasonInvalidAnswer}
		}
		res.Proposals = append(res.Proposals, one)
	}
	return res, nil
}

// askProposals is askOnce for a question about proposals: one with arguments changes something on the host.
func askProposals(ctx context.Context, p pairings.Pairing, keys pairings.Keys, question string, args any) (json.RawMessage, error) {
	return askOnce(ctx, p, keys, question, args, args != nil)
}

// askOnce asks one question in a session of its own. With changes it changes something on the host, so whatever goes
// wrong once it may have been sent is ReasonUnclear.
func askOnce(ctx context.Context, p pairings.Pairing, keys pairings.Keys, question string, args any, changes bool) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, Limit)
	defer cancel()
	req := controlserve.Request{V: control.Version, Question: question}
	if args != nil {
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		req.Args = raw
	}
	conn, _, err := login(ctx, p, keys)
	if err != nil {
		reason, detail := failed(ctx, err)
		return nil, &ProposalError{Reason: reason, Message: detail}
	}
	defer conn.Close()
	sh, err := openShell(conn.Client)
	if err != nil {
		return nil, &ProposalError{Reason: reasonOf(ctx, err)}
	}
	defer sh.close()
	resp, err := exchange(sh.in, sh.br, req)
	if err == nil && sh.br.Buffered() > 0 {
		err = reasonError(ReasonInvalidAnswer)
	}
	switch {
	case err != nil:
	case resp.OK && resp.Error == nil && len(resp.Result) > 0:
		return resp.Result, nil
	case !resp.OK && resp.Error != nil && len(resp.Result) == 0:
		return nil, refusedProposal(resp.Error, changes)
	default:
		err = reasonError(ReasonInvalidAnswer)
	}
	if changes {
		return nil, &ProposalError{Reason: ReasonUnclear}
	}
	return nil, &ProposalError{Reason: reasonOf(ctx, err)}
}

// refusedProposal is the error for the refusal e of the host; changes says the question was to change something.
func refusedProposal(e *control.Error, changes bool) error {
	switch e.Code {
	// An older version does not know the question, its arguments or the version of the protocol.
	case control.CodeNotAllowed, control.CodeBadRequest, control.CodeVersion:
		return &ProposalError{Reason: ReasonUnsupported}
	// The forced command gives these as well when the host service took the question and its answer was lost.
	case controlserve.CodeUnavailable, control.CodeInternal:
		if changes {
			return &ProposalError{Reason: ReasonUnclear}
		}
	}
	return &ProposalError{Reason: ReasonRefused, Code: pairclient.Clean(e.Code), Message: cleanText(e.Message)}
}

// readProposal decodes one proposal of a host, cleans its texts and drops times that are not plausible. It is false
// for a proposal without a valid id.
func readProposal(raw json.RawMessage) (control.StationProposal, bool) {
	var in control.StationProposal
	if json.Unmarshal(raw, &in) != nil || !ValidProposalID(in.ID) {
		return control.StationProposal{}, false
	}
	out := control.StationProposal{ID: in.ID, State: proposalState(in.State), Action: cleanText(in.Action), Args: []string{},
		Reason: cleanText(in.Reason), Submitted: plausibleTime(in.Submitted), Expires: plausibleTime(in.Expires),
		Decided: plausibleTime(in.Decided), Message: cleanText(in.Message), Device: readDevice(in.Device), Profile: readStationProfile(in.Profile)}
	for _, a := range in.Args[:min(len(in.Args), maxProposalArgs)] {
		out.Args = append(out.Args, cleanText(a))
	}
	return out, true
}

// readStationProfile returns the profile a host claims, nil for one without a known layer; numbers that cannot be
// those of a run are dropped.
func readStationProfile(p *control.StationProfile) *control.StationProfile {
	// The layers are named here, since a station builds without the profile format.
	if p == nil || !slices.Contains([]string{"base", "role", "deviation"}, p.Layer) {
		return nil
	}
	out := &control.StationProfile{Layer: p.Layer, Rest: p.Rest}
	if p.Result != nil && p.Result.Plausible() {
		out.Result = p.Result
	}
	return out
}

// cleanText is pairclient.Clean for a text that is as long as the reason of a proposal at most.
func cleanText(s string) string { return pairclient.CleanTo(s, control.ProposalMaxReasonChars) }

func proposalState(s string) string {
	switch s {
	case control.ProposalOpen, control.ProposalWithdrawn, control.ProposalRejected, control.ProposalApproving,
		control.ProposalApplied, control.ProposalFailed, control.ProposalExpired:
		return s
	}
	return control.ProposalUnknown
}

func plausibleTime(t time.Time) time.Time {
	if t = t.UTC(); t.Year() < 2000 || t.Year() > 2200 {
		return time.Time{}
	}
	return t
}
