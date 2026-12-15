package proposals

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxStationStored bounds the proposals of one control station the store keeps, the closed ones included, so a station
// that submits and withdraws without end cannot use up maxStored, which everybody shares.
const maxStationStored = 100

// Submitter is who submits, withdraws and lists proposals as their own: a user of the host, or one of the control
// stations that share the account with the user ID UID.
type Submitter struct {
	UID uint32
	// Station is the id of the control station, empty for a user of the host.
	Station string
}

// owns reports whether r is a proposal of by. A proposal of a control station whose coupling ended belongs to nobody.
func (by Submitter) owns(r record) bool {
	return r.SubmitterUID == by.UID && r.Station == by.Station && !r.StationEnded
}

// Owned is a proposal with its content and the time it was approved or rejected, which is zero before.
type Owned struct {
	control.ProposalShowResult
	Decided time.Time
}

func (s *Store) owned(r record) Owned {
	return Owned{control.ProposalShowResult{ProposalInfo: s.info(r), Content: r.Content}, r.Decided}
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
	if by.Station != "" {
		who = "control station"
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

// SubmitAs is Submit for the submitter by. The caller bounds the size of a.
func (s *Store) SubmitAs(ctx context.Context, by Submitter, a control.ProposalSubmitArgs) (Owned, error) {
	rec, err := s.newRecord(ctx, by, a)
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

func sortNewest(all []record) {
	slices.SortFunc(all, func(a, b record) int {
		if c := b.Submitted.Compare(a.Submitted); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
}

func errNoProposal() error { return control.NewError(control.CodeNotFound, "no such proposal") }
