package proposals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxStationStored bounds the proposals of one control station the store keeps, the closed ones included, so a station
// that submits and withdraws without end cannot use up maxStored, which everybody shares. Of qhost itself the store
// keeps as many, and drops its oldest closed ones for a new one.
const maxStationStored = 100

// Submitter is who submits, withdraws and lists proposals as their own: a user of the host, one of the control
// stations that share the account with the user ID UID, or qhost itself.
type Submitter struct {
	UID uint32
	// Station is the id of the control station, empty for a user of the host.
	Station string
	// Qhost says that the service itself submits, which no handler of a request may set. Suspicion is the suspicion of a
	// break-in that its proposal answers.
	Qhost     bool
	Suspicion int64
}

// Qhost is the service itself as the submitter of an answer to a suspicion.
func Qhost(suspicion int64) Submitter {
	return Submitter{UID: uint32(os.Getuid()), Qhost: true, Suspicion: suspicion}
}

type submitterKey struct{}

// WithSubmitter returns ctx carrying by, which a Normalizer reads with SubmitterOf for a kind whose rules depend on who
// submits.
func WithSubmitter(ctx context.Context, by Submitter) context.Context {
	return context.WithValue(ctx, submitterKey{}, by)
}

// SubmitterOf returns the submitter of the request ctx belongs to; the zero Submitter when it carries none.
func SubmitterOf(ctx context.Context) Submitter {
	by, _ := ctx.Value(submitterKey{}).(Submitter)
	return by
}

// owns reports whether r is a proposal of by. A proposal of a control station whose coupling ended belongs to nobody.
func (by Submitter) owns(r record) bool {
	if by.Qhost || r.Origin != "" {
		return by.Qhost && r.Origin == control.ProposalOriginQhost
	}
	return r.SubmitterUID == by.UID && r.Station == by.Station && !r.StationEnded
}

// Owned is a proposal with its content and the time it was approved or rejected, which is zero before.
type Owned struct {
	control.ProposalShowResult
	Decided time.Time
	Outcome *control.ProposalProfileOutcome
}

func (s *Store) owned(r record) Owned {
	return Owned{control.ProposalShowResult{ProposalInfo: s.info(r), Content: r.Content}, r.Decided, r.Outcome}
}

// room refuses another proposal of by when all holds as many of by as one submitter may have.
func (s *Store) room(all []record, by Submitter) error {
	open, kept := 0, 0
	for _, r := range all {
		if !by.owns(r) {
			continue
		}
		kept++
		if s.stateOf(r) == control.ProposalOpen {
			open++
		}
	}
	who := "user"
	switch {
	case by.Station != "":
		who = "control station"
	case by.Qhost:
		who = "host service"
	}
	switch {
	case open >= control.ProposalMaxOpen:
		return control.NewError(control.CodeProposalLimit,
			fmt.Sprintf("at most %d proposals may be open per %s; withdraw one first", control.ProposalMaxOpen, who))
	case by.Station != "" && kept >= maxStationStored:
		return control.NewError(control.CodeProposalLimit,
			fmt.Sprintf("the host keeps at most %d proposals of one control station, closed ones for %d days; try again later",
				maxStationStored, int(keep.Hours()/24)))
	}
	return nil
}

// Submission is a proposal the store kept, as far as a notice of it may tell: never its reason or its content, apart
// from the stack the content names.
type Submission struct {
	Kind string
	// Sender is the user name of the submitter, Station the id of the control station when one submitted.
	Sender, Station string
	// Stack is the stack the proposal names, empty when it names none.
	Stack   string
	Expires time.Time
}

// OnSubmitted makes the store call f, in the goroutine of the submission and after the proposal is stored and the
// store is unlocked, for every proposal it kept: not for one it refused. A failure of f, a panic included, never fails
// the submission.
func OnSubmitted(f func(Submission)) Option { return func(s *Store) { s.onSubmitted = f } }

// SubmitAs is Submit for the submitter by. The caller bounds the size of a.
func (s *Store) SubmitAs(ctx context.Context, by Submitter, a control.ProposalSubmitArgs) (Owned, error) {
	o, err := s.store(ctx, by, a)
	// qhost names its own proposals in the message on what they answer.
	if err == nil && s.onSubmitted != nil && !by.Qhost {
		s.announce(o)
	}
	return o, err
}

// announce tells onSubmitted of the stored proposal o.
func (s *Store) announce(o Owned) {
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("proposals: the notice of a new proposal failed", "panic", fmt.Sprint(p))
		}
	}()
	var c struct {
		Stack string `json:"stack"`
	}
	_ = json.Unmarshal(o.Content, &c)
	s.onSubmitted(Submission{Kind: o.Kind, Sender: o.SubmitterName, Station: o.Station, Stack: c.Stack, Expires: o.Expires})
}

// store checks, normalizes and stores the proposal of by.
func (s *Store) store(ctx context.Context, by Submitter, a control.ProposalSubmitArgs) (Owned, error) {
	rec, err := s.newRecord(WithSubmitter(ctx, by), by, a)
	if err != nil {
		return Owned{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, _, err := s.load()
	if err != nil {
		return Owned{}, s.internal("read the proposals", err)
	}
	all = s.prune(all)
	if by.Qhost {
		all = s.dropOldest(all, by)
	}
	if err := s.room(all, by); err != nil {
		return Owned{}, err
	}
	if len(all) >= maxStored {
		return Owned{}, control.NewError(control.CodeProposalLimit, "the store of proposals is full; try again later")
	}
	if rec.ID, err = s.newID(); err != nil {
		return Owned{}, s.internal("create an id", err)
	}
	if err := s.save(rec); err != nil {
		return Owned{}, s.internal("store the proposal", err)
	}
	return s.owned(rec), nil
}

// WithdrawOwn closes the open proposal id of by. A proposal of somebody else is answered like one that does not exist.
func (s *Store) WithdrawOwn(by Submitter, id string) (Owned, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(id)
	if err != nil {
		return Owned{}, err
	}
	if !by.owns(rec) {
		return Owned{}, errNoProposal()
	}
	if err := s.transition(rec, control.ProposalWithdrawn); err != nil {
		return Owned{}, err
	}
	rec.State = control.ProposalWithdrawn
	return s.owned(rec), nil
}

// dropOldest removes the oldest closed proposals of by until one more fits into maxStationStored, and returns the rest.
func (s *Store) dropOldest(all []record, by Submitter) []record {
	sortNewest(all)
	slices.Reverse(all)
	kept := 0
	for _, r := range all {
		if by.owns(r) {
			kept++
		}
	}
	return slices.DeleteFunc(all, func(r record) bool {
		st := s.stateOf(r)
		if kept < maxStationStored || !by.owns(r) || st == control.ProposalOpen || st == control.ProposalApproving || os.Remove(s.path(r.ID)) != nil {
			return false
		}
		kept--
		return true
	})
}

// Retire withdraws the open proposal id of qhost itself, with why as its note. It reports whether it was open.
func (s *Store) Retire(id, why string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(id)
	if err != nil || rec.Origin == "" || s.stateOf(rec) != control.ProposalOpen {
		return false, err
	}
	rec.Message = Printable(why)
	return true, s.transition(rec, control.ProposalWithdrawn)
}

// State returns the state of the proposal id as it is shown, empty when there is none.
func (s *Store) State(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(id)
	var ce *control.Error
	if errors.As(err, &ce) && ce.Code == control.CodeNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.stateOf(rec), nil
}

// Close withdraws the proposal id for the service that submitted it, whoever it belongs to. One that is no longer open or
// gone is no error.
func (s *Store) Close(id string) error {
	if st, err := s.State(id); err != nil || st != control.ProposalOpen {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(id)
	if err != nil || s.stateOf(rec) != control.ProposalOpen {
		return err
	}
	return s.transition(rec, control.ProposalWithdrawn)
}

// ListOwn returns the proposals of by, the newest first.
func (s *Store) ListOwn(by Submitter) ([]Owned, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, _, err := s.load()
	if err != nil {
		return nil, s.internal("read the proposals", err)
	}
	sortNewest(all)
	var out []Owned
	for _, r := range all {
		if by.owns(r) {
			out = append(out, s.owned(r))
		}
	}
	return out, nil
}

// OfKind returns every proposal of kind, whoever submitted it, the ones of an ended coupling included.
func (s *Store) OfKind(kind string) ([]Owned, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, _, err := s.load()
	if err != nil {
		return nil, s.internal("read the proposals", err)
	}
	var out []Owned
	for _, r := range all {
		if r.Kind == kind {
			out = append(out, s.owned(r))
		}
	}
	return out, nil
}

// EndStation takes the proposals of the control station id away from it, so a station that gets the same id later
// neither sees nor withdraws them. They stay as they are for the administrators of the host.
func (s *Store) EndStation(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, _, err := s.load()
	if err != nil {
		return err
	}
	for _, r := range all {
		if r.Station != id || r.StationEnded {
			continue
		}
		r.StationEnded = true
		if err := s.save(r); err != nil {
			return err
		}
	}
	return nil
}

// Stations returns the ids of the control stations that have proposals of their own, ended ones left out.
func (s *Store) Stations() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, _, err := s.load()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range all {
		if r.Station != "" && !r.StationEnded && !slices.Contains(ids, r.Station) {
			ids = append(ids, r.Station)
		}
	}
	return ids, nil
}

func sortNewest(all []record) {
	slices.SortFunc(all, func(a, b record) int {
		if c := b.Submitted.Compare(a.Submitted); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
}

func errNoProposal() error { return control.NewError(control.CodeNotFound, "no such proposal") }
