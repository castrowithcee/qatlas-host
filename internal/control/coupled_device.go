package control

import "slices"

// The commands that bring a new device to the hosts of a control station, in the order a person runs them. The texts they
// pass on hold no secret. Only root may send them, and the command line refuses an agent.
const (
	// ControlDeviceRequestCommand makes the text of this control station as a new device, and its keys on first use. Its
	// arguments are DeviceRequestArgs, its answer is a DeviceRequestResult. It contacts no host.
	ControlDeviceRequestCommand = "control.device.request"
	// ControlDeviceProposeCommand proposes a new device to the coupled hosts, with StationDeviceCommand, and answers how it
	// stands on each. Its arguments are DeviceProposeArgs, its answer is a DeviceProposeResult.
	ControlDeviceProposeCommand = "control.device.propose"
	// ControlDeviceImportCommand takes the list of hosts on the new device. Its arguments are DeviceImportArgs, its answer
	// is a DeviceImportResult.
	ControlDeviceImportCommand = "control.device.import"
)

// ControlDeviceTimeout is how long a client should wait for a command above, as RekeyTimeout.
const ControlDeviceTimeout = RekeyTimeout

// The states of a new device on a host, besides the states of the proposal for it, ProposalOpen to ProposalUnknown.
const (
	// DeviceNotProposed: the host has no proposal for the device yet; Code says why, or is empty for one that is still to be
	// sent.
	DeviceNotProposed = "not-proposed"
	// DeviceNotRead: the host did not answer, so how the device stands there is not known now. Code says why. A list with it
	// leaves the state an earlier list named.
	DeviceNotRead = "not-read"
	// DeviceUnclear: the proposal was sent and no valid answer came. The next run shows whether it arrived.
	DeviceUnclear = "unclear"
	// DeviceTokenOnly: the host takes the device with a token only, since this station has the role read there or the host
	// has an earlier release.
	DeviceTokenOnly = "token-only"
	// DeviceAdmitted: the host accepted a login of this station. Only the device itself learns that, so no list holds it.
	DeviceAdmitted = "admitted"
)

// ValidDeviceState reports whether a list of hosts may name state.
func ValidDeviceState(state string) bool {
	return slices.Contains([]string{ProposalOpen, ProposalApproving, ProposalApplied, ProposalRejected, ProposalFailed, ProposalWithdrawn,
		ProposalExpired, ProposalUnknown, DeviceNotProposed, DeviceNotRead, DeviceUnclear, DeviceTokenOnly}, state)
}

// DeviceRequestArgs is the name this control station shall have on the hosts, in the form of ValidStationID.
type DeviceRequestArgs struct {
	Name string `json:"name"`
}

// DeviceRequestResult is the text of a new device and the SHA256 fingerprint of its key, for a person to compare.
type DeviceRequestResult struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Text        string `json:"text"`
}

// DeviceProposeArgs is the text of the new device and the role it shall get, at most that of this station. Without
// Confirm nothing is proposed: the hosts are only asked how the device stands. With it each host without a proposal for
// the device gets one, and the answer holds the list for the device.
type DeviceProposeArgs struct {
	Text string `json:"text"`
	Role string `json:"role"`
	// Group limits the hosts to one group, the empty name to those without one.
	Group *string `json:"group,omitempty"`
	// Reason is optional text of at most ProposalMaxReasonChars characters.
	Reason  string `json:"reason,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

// DeviceProposeResult is the device and how it stands on each host. Text is the list for it.
type DeviceProposeResult struct {
	Name        string       `json:"name"`
	Fingerprint string       `json:"fingerprint"`
	Hosts       []DeviceHost `json:"hosts"`
	Text        string       `json:"text,omitempty"`
}

// DeviceHost is how a new device stands on a coupled host, as the host just answered. StationID and Role are those of the
// proposal the host has, else of the one it would get.
type DeviceHost struct {
	Name      string `json:"name"`
	Group     string `json:"group,omitempty"`
	StationID string `json:"station_id"`
	Role      string `json:"role"`
	State     string `json:"state"`
	// Submitted says that this command sent the proposal.
	Submitted bool `json:"submitted,omitempty"`
	// KeepsBackupKeys says that the host will encrypt its backup keys for the device.
	KeepsBackupKeys bool `json:"keeps_backup_keys,omitempty"`
	// Code and Message say why there is no proposal, with a code of the commands about the proposals on a coupled host.
	// For a rejected proposal Message is the reason the administrator gave. Both are cleaned.
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// DeviceImportArgs is the list of hosts. Without Confirm nothing is kept and no host is asked.
type DeviceImportArgs struct {
	Text    string `json:"text"`
	Confirm bool   `json:"confirm,omitempty"`
}

// The outcomes of the import of one host.
const (
	// DeviceHostNew: the host is added and waits for its admission.
	DeviceHostNew = "new"
	// DeviceHostUpdated: the host waits already, and the list knows a newer state, id, role or key of this station there.
	DeviceHostUpdated = "updated"
	// DeviceHostKept: the host is coupled, or waits just so; nothing changes.
	DeviceHostKept = "kept"
	// DeviceHostConflict: another host is coupled over the same way with another host key; nothing changes.
	DeviceHostConflict = "conflict"
	// DeviceHostSkipped: the host rejected the device or takes it with a token only, so it is not added.
	DeviceHostSkipped = "skipped"
)

// DeviceImportResult is each host of the list. AreaOn is false when the purpose area control is off, so no host was asked.
type DeviceImportResult struct {
	Fingerprint string             `json:"fingerprint"`
	AreaOn      bool               `json:"area_on"`
	Hosts       []DeviceImportHost `json:"hosts"`
}

// DeviceImportHost is one host of a list and what the import did, or with Confirm unset would do. State is that of the
// list or, once the host accepted a login, DeviceAdmitted. Reason and ReasonDetail are those of HostEntry for a host that
// was asked and not reached.
type DeviceImportHost struct {
	Name         string `json:"name"`
	Address      string `json:"address,omitempty"`
	Port         int    `json:"port,omitempty"`
	Relay        *Relay `json:"relay,omitempty"`
	KeyType      string `json:"host_key_type"`
	Fingerprint  string `json:"host_key_fingerprint"`
	Group        string `json:"group,omitempty"`
	StationID    string `json:"station_id"`
	Role         string `json:"role"`
	Outcome      string `json:"outcome"`
	State        string `json:"state"`
	Reason       string `json:"reason,omitempty"`
	ReasonDetail string `json:"reason_detail,omitempty"`
}

// The codes of the commands above, besides those of the proposals on a coupled host.
const (
	// CodeDeviceText: the text is none this program reads, or it holds something unusable.
	CodeDeviceText = "device-text-invalid"
	// CodeDeviceOwn: the text of the new device holds a key of this control station itself.
	CodeDeviceOwn = "device-own-key"
	// CodeDeviceOther: the list is for a key this control station does not hold, or not any more.
	CodeDeviceOther = "device-other-key"
	// CodeCoupledWaiting: the coupled host has not admitted this control station yet.
	CodeCoupledWaiting = "coupled-waiting"
)
