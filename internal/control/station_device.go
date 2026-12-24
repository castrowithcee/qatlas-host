package control

// ProposalKindStationDevice proposes to give another device of a control station access to this host. Its content is a
// ProposalHostChange with the one action that does it. Only a control station of StationRolePropose submits it, with
// StationDeviceCommand; the host service keeps it, and a person approves it on its own, never together with others.
const ProposalKindStationDevice = "station-device"

// StationDeviceCommand submits a proposal of ProposalKindStationDevice. Its arguments are StationDeviceArgs, its answer is
// a StationProposal with Device. Nothing changes on the host until an administrator there approves it. A host of an
// earlier release answers CodeNotAllowed or CodeBadRequest and keeps nothing; StationProposalsResult.Devices tells before.
const StationDeviceCommand = "station.propose-device"

// StationDeviceArgs is the device a control station proposes. The host adds who proposes it; no permission of that
// station comes along.
type StationDeviceArgs struct {
	// Name becomes the id of the new control station on the host, in the form of ValidStationID.
	Name string `json:"name"`
	// Key is the base64 blob of the ssh-ed25519 public key of the new device.
	Key string `json:"key"`
	// Role is the role the new device gets, at most that of the station that proposes it.
	Role string `json:"role"`
	// Escrow is the recipient the new device wants the backup keys of the host encrypted to, empty for none. The host drops
	// it when the station that proposes keeps none itself.
	Escrow string `json:"escrow,omitempty"`
	// Reason is optional text of at most ProposalMaxReasonChars characters.
	Reason string `json:"reason,omitempty"`
}

// StationDevice is the device of a proposal as the station that proposed it sees it.
type StationDevice struct {
	Name string `json:"name"`
	// Fingerprint is the SHA256 fingerprint of the key of the device.
	Fingerprint string `json:"fingerprint"`
	Role        string `json:"role"`
	// KeepsBackupKeys says that the host will encrypt its backup keys for the device.
	KeepsBackupKeys bool `json:"keeps_backup_keys,omitempty"`
}
