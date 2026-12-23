package controlcli

import (
	"cmp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// deviceToken is the way to a host that takes no proposal of a device.
const deviceToken = "An administrator of that host makes a token for the device with 'sudo qhost control invite', and you redeem it on the device with " +
	"'qhost control redeem', with sudo where its host service is the control station."

// deviceAgain ends a next step after which the same command goes on.
const deviceAgain = " Then run this command again: it sends only what is missing."

// deviceSteps are the next steps of a device by its state on a host.
var deviceSteps = map[string]string{
	control.ProposalOpen: "An administrator of that host compares the key and applies the proposal: 'qhost proposal list' there shows it, or Overview > Proposals.",
	control.ProposalRejected: "An administrator of that host refused the device, and the proposal is not sent again. " +
		"If that was a mistake: " + deviceToken,
	control.ProposalFailed:    "Applying the proposal failed on that host; its action log names the cause. Then run 'qhost control device propose' again.",
	control.ProposalWithdrawn: "Run 'qhost control device propose' again on the coupled control station to propose the device once more.",
	control.ProposalExpired:   "Run 'qhost control device propose' again on the coupled control station to propose the device once more.",
	control.DeviceUnclear:     "The proposal may have arrived. Run 'qhost control device propose' again on the coupled control station: it looks first and sends nothing twice.",
	control.DeviceTokenOnly:   deviceToken,
}

// deviceHostStep is the next step for a device on a coupled host, empty when there is none.
func deviceHostStep(b Backend, h control.DeviceHost) string {
	switch h.Code {
	case control.CodeCoupledReadOnly:
		return "That host gave this control station the role read, which cannot propose a device. " + deviceToken
	case control.CodeCoupledUnsupported:
		return "That host has an earlier release, which takes no device this way. Update qhost there and run this command again, or: " + deviceToken
	case control.CodeCoupledRefused:
		return "Correct what the reason names. For a name that is taken, make a new text on the device with another name." + deviceAgain
	case control.CodeCoupledWaiting:
		return "That host has to admit this control station first." + deviceAgain
	case "", control.CodeCoupledUnclear:
		return deviceSteps[h.State]
	}
	r, ok := coupledRefusals[h.Code]
	if !ok {
		r = relaySteps[h.Code]
	}
	return strings.TrimSpace(onThisHost(b, r.next) + deviceAgain)
}

// deviceHosts are the hosts of a coupled control station with how a new device stands there. The structured formats also hold the
// code behind the reason.
func deviceHosts(b Backend, format output.Format, hosts []control.DeviceHost) output.Collection {
	out := output.Collection{Columns: []string{"name", "group", "id", "role", "state", "submitted", "keeps_backup_keys", "reason", "next_step"}}
	for _, h := range hosts {
		out.Rows = append(out.Rows, output.Row{"name": clitext.Text(format, h.Name), "group": clitext.Text(format, h.Group), "id": h.StationID, "role": h.Role, "state": h.State,
			"submitted": h.Submitted, "keeps_backup_keys": h.KeepsBackupKeys, "code": h.Code, "reason": clitext.Text(format, h.Message), "next_step": deviceHostStep(b, h)})
	}
	return out
}

// importedStep is the next step for a host of a list on the new device.
func importedStep(b Backend, h control.DeviceImportHost) string {
	switch {
	case h.Outcome == control.DeviceHostConflict:
		return "Another host is coupled at this address with another host key, and it stays. Find out which of both is right before you use either: something else may answer there."
	case h.Reason == "host-key":
		return "The host presented another host key than the list names, so nothing was sent. Compare it on that host with 'ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub' before you go on."
	case h.State == control.DeviceAdmitted:
		return ""
	case relaySteps[h.Reason].next != "":
		return onThisHost(b, relaySteps[h.Reason].next)
	case h.State == control.ProposalApplied:
		return "The host applied the proposal. If it does not let this device in after the import, the access was removed there since: " + deviceToken
	case h.State == control.DeviceNotRead:
		return "The coupled control station did not reach that host, so it does not know whether the device is proposed there. Run 'qhost control device propose' again on it."
	case h.State == control.DeviceNotProposed:
		return "The coupled control station had not proposed this device there. Run 'qhost control device propose' again on it."
	}
	return deviceSteps[h.State]
}

// importedHosts are the hosts of a list on the new device.
func importedHosts(b Backend, format output.Format, hosts []control.DeviceImportHost) output.Collection {
	out := output.Collection{Columns: []string{"name", "relay", "group", "id", "role", "host_key_fingerprint", "outcome", "state", "reason", "next_step"}}
	for _, h := range hosts {
		out.Rows = append(out.Rows, output.Row{"name": clitext.Text(format, h.Name), "relay": clitext.Text(format, relayCell(h.Relay)), "group": clitext.Text(format, h.Group),
			"id": h.StationID, "role": h.Role, "host_key_fingerprint": h.Fingerprint, "outcome": h.Outcome, "state": h.State, "code": h.Reason,
			"reason":    clitext.Text(format, cmp.Or(unreachableReasons[h.Reason], control.RelayText(h.Reason, h.ReasonDetail, h.Address != ""))),
			"next_step": importedStep(b, h)})
	}
	return out
}

// waitingReason says in the list of the hosts why a host waits, from the state the other control station last read.
func waitingReason(admission string) string {
	return "this host has not admitted this control station yet (last known state of the proposal: " + admission + ")"
}
