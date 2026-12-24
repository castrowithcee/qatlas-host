package control

// ProposalKindStationProfile proposes a profile for one layer of this host. Its content is a ProposalStationProfile.
// Only a control station of StationRolePropose submits it, with StationProfileCommand; the host service keeps it, and
// a person approves it on its own, never together with others.
const ProposalKindStationProfile = "station-profile"

// StationProfileCommand submits a proposal of ProposalKindStationProfile. Its arguments are StationProfileArgs, its
// answer a StationProposal with Profile. A host of an earlier release answers CodeNotAllowed or CodeBadRequest and
// keeps nothing; StationProposalsResult.ProfileFormat tells before.
const StationProfileCommand = "station.propose-profile"

// StationProfileSince is the first release of a host that takes StationProfileCommand.
const StationProfileSince = "v0.13.0-rc.1"

// StationProfileArgs is the profile a control station proposes for a layer.
type StationProfileArgs struct {
	Layer   string `json:"layer"`
	Profile string `json:"profile"`
	// Reason is optional text of at most ProposalMaxReasonChars characters.
	Reason string `json:"reason,omitempty"`
}

// ProposalStationProfile is the content of a proposal of ProposalKindStationProfile.
type ProposalStationProfile struct {
	Layer   string `json:"layer"`
	Profile string `json:"profile"`
	// Order is the number of the order that assigned the profile and left changes waiting for an approval. With it, the
	// proposal is the rest of that profile: its approval runs those changes and assigns nothing. Only the host service
	// sets it; StationProfileCommand has no field for it.
	Order string `json:"order,omitempty"`
}

// ProfileOutcomeMax bounds the numbers of a ProposalProfileOutcome.
const ProfileOutcomeMax = 1000

// ProposalProfileOutcome is what the run of an approved profile did: Aligned changes were made, Open ones were not
// (deselected, failed, not reached or only shown). It holds nothing else about the host.
type ProposalProfileOutcome struct {
	Aligned int `json:"aligned"`
	Open    int `json:"open"`
}

// Plausible reports whether the numbers can be those of a run.
func (o ProposalProfileOutcome) Plausible() bool {
	return o.Aligned >= 0 && o.Open >= 0 && o.Aligned <= ProfileOutcomeMax && o.Open <= ProfileOutcomeMax-o.Aligned
}

// StationProfile is the profile of a proposal as the station that proposed it sees it. Result is nil while no run
// reported one, also when an approved run never did.
type StationProfile struct {
	Layer string `json:"layer"`
	// Rest marks the changes an order for this profile left waiting for an approval.
	Rest   bool                    `json:"rest,omitempty"`
	Result *ProposalProfileOutcome `json:"result,omitempty"`
}
