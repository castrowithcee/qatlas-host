package stationquery

import (
	"context"
	"regexp"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

var fingerprintPattern = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// ProposeDevice proposes to the host of p to give another device access, as Propose submits a proposal: at most once. The
// answer is a proposal with Device, whose KeepsBackupKeys may be false although args name a recipient. The host decides;
// whether it did shows Proposals on this station and the login of the device itself. ReasonUnsupported is a host of an
// earlier release, which kept nothing and takes the device with a token only; StationProposalsResult.Devices tells before.
func ProposeDevice(ctx context.Context, p pairings.Pairing, keys pairings.Keys, args control.StationDeviceArgs) (control.StationProposal, error) {
	raw, err := askProposals(ctx, p, keys, control.StationDeviceCommand, args)
	if err != nil {
		return control.StationProposal{}, err
	}
	got, ok := readProposal(raw)
	if d := got.Device; !ok || got.State != control.ProposalOpen || d == nil || d.Name != args.Name || d.Role != args.Role ||
		d.Fingerprint == "" || d.Fingerprint != (stationkeys.Key{Key: args.Key}).Fingerprint() || d.KeepsBackupKeys && args.Escrow == "" {
		return control.StationProposal{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}

// readDevice returns the device a host claims, nil for one without a valid name, key or role.
func readDevice(d *control.StationDevice) *control.StationDevice {
	if d == nil || !control.ValidStationID(d.Name) || !fingerprintPattern.MatchString(d.Fingerprint) {
		return nil
	}
	if _, ok := control.StationAccountOf(d.Role); !ok {
		return nil
	}
	return &control.StationDevice{Name: d.Name, Fingerprint: d.Fingerprint, Role: d.Role, KeepsBackupKeys: d.KeepsBackupKeys}
}
