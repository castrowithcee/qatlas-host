package hostservice

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

// What an order for a profile could not do without an approval stays on this host as a proposal of the station, which
// decides nothing and runs nothing.

// orderNumberForm is the form of the number of an order.
var orderNumberForm = regexp.MustCompile(`^[0-9a-f]{32}$`)

// restProposal is a proposal that is the rest of a profile, with its content.
type restProposal struct {
	proposals.Owned
	content control.ProposalStationProfile
}

// rests are all proposals that are the rest of a profile.
func (o *stationOrders) rests() ([]restProposal, error) {
	all, err := o.s.proposals.OfKind(control.ProposalKindStationProfile)
	if err != nil {
		return nil, err
	}
	var out []restProposal
	for _, p := range all {
		r := restProposal{Owned: p}
		if json.Unmarshal(p.Content, &r.content) == nil && r.content.Order != "" {
			out = append(out, r)
		}
	}
	return out, nil
}

// leaveRest stores the changes of out that wait for an approval as a proposal of its station, once for each order. An
// open rest of the same station and layer is withdrawn. An error means that it is to be tried again; what will not work
// later either is only logged.
func (o *stationOrders) leaveRest(out stationrun.Outcome) error {
	if out.Action != hostproposal.ProfileAction || out.Profile == nil || out.Profile.Waiting == 0 || len(out.Args) == 0 {
		return nil
	}
	rests, err := o.rests()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(rests, func(r restProposal) bool { return r.Station == out.Station && r.content.Order == out.Number }) {
		return nil
	}
	text, err := o.assignedProfile(out)
	if err != nil {
		o.noRest(out, err)
		return nil
	}
	for _, r := range rests {
		if r.Station == out.Station && r.content.Layer == out.Args[0] && r.State == control.ProposalOpen {
			if err := o.s.proposals.Close(r.ID); err != nil {
				return err
			}
		}
	}
	return o.submitRest(out, control.ProposalStationProfile{Layer: out.Args[0], Profile: text, Order: out.Number})
}

// submitRest stores rest as a proposal of the station of out, as its account would.
func (o *stationOrders) submitRest(out stationrun.Outcome, rest control.ProposalStationProfile) error {
	account, _ := control.StationAccountOf(control.StationRolePropose)
	uid, known, err := o.s.db.UID(account.User)
	if err != nil || !known {
		return cmp.Or(err, fmt.Errorf("the account %s does not exist", account.User))
	}
	content, err := json.Marshal(rest)
	if err != nil {
		return err
	}
	_, err = o.s.proposals.SubmitAs(control.WithPeer(context.Background(), uid), proposals.Submitter{UID: uid, Station: out.Station},
		control.ProposalSubmitArgs{Kind: control.ProposalKindStationProfile, Content: content})
	var refused *control.Error
	if errors.As(err, &refused) && refused.Code != control.CodeInternal {
		o.noRest(out, err)
		return nil
	}
	return err
}

func (o *stationOrders) noRest(out stationrun.Outcome, why error) {
	o.s.log.Warn("the waiting changes of a profile have no proposal", "station", out.Station, "error", why.Error())
}

// assignedProfile is the text of the layer of the order out, when the layer still has what the order assigned.
func (o *stationOrders) assignedProfile(out stationrun.Outcome) (string, error) {
	changed := errors.New("the layer has another profile by now")
	layer, err := profile.ParseLayer(out.Args[0])
	if err != nil {
		return "", err
	}
	text, err := os.ReadFile(filepath.Join(o.profileDir, layer.File()))
	if errors.Is(err, fs.ErrNotExist) {
		return "", changed
	}
	if err != nil {
		return "", err
	}
	from, _, err := profile.ReadOrigin(o.profileDir, layer)
	if err != nil {
		return "", err
	}
	if from.Station != out.Station || !slices.Equal(out.Args, control.StationProfileOrderArgs(out.Args[0], string(text))) {
		return "", changed
	}
	return string(text), nil
}

// addProposals names in each run of runs, by the number of its order, the proposal of its waiting changes, where the
// station of c still has it. It is for display, so a store that cannot be read names none.
func (o *stationOrders) addProposals(c *call, runs map[string]*control.StationProfileRun) {
	waiting := false
	for _, run := range runs {
		waiting = waiting || run != nil && run.Waiting > 0
	}
	if !waiting {
		return
	}
	rests, err := o.rests()
	if err != nil {
		o.s.log.Warn("the proposals of the control stations cannot be read", "error", err.Error())
		return
	}
	for _, r := range rests {
		if run := runs[r.content.Order]; run != nil && r.Station == c.station {
			run.Proposal = r.ID
		}
	}
}
