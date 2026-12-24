package station

import (
	"cmp"
	"encoding/base64"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// deviceParallel bounds the hosts asked at once about a new device.
const deviceParallel = 8

// RequestDevice makes the text with which another control station proposes this one to its hosts. It makes the keys of the
// instance on first use and contacts no host.
func (s *Station) RequestDevice(a control.DeviceRequestArgs) (control.DeviceRequestResult, error) {
	var none control.DeviceRequestResult
	if !control.ValidStationID(a.Name) {
		return none, control.NewError(control.CodeInvalid, "the name of a device has 1 to 32 lowercase letters, digits and dashes and starts with a letter or digit")
	}
	s.Hosts.KeyMu.Lock()
	defer s.Hosts.KeyMu.Unlock()
	signer, err := pairings.LoadOrCreateKey(s.Hosts.Files)
	if err != nil {
		return none, s.Internal("the key of this instance cannot be used", err)
	}
	escrow, err := pairings.LoadOrCreateEscrowKey(s.Hosts.Files)
	if err != nil {
		return none, s.Internal("the key for the backup keys of other hosts cannot be used", err)
	}
	text, err := devicetext.EncodeRequest(devicetext.Request{Name: a.Name, Key: keyBlob(signer), Escrow: escrow.Recipient()})
	if err != nil {
		return none, s.Internal("the text of this device cannot be made", err)
	}
	return control.DeviceRequestResult{Name: a.Name, Fingerprint: pairings.Fingerprint(signer), Text: text}, nil
}

// keyBlob is the public half of k as base64 text.
func keyBlob(k ssh.Signer) string { return base64.StdEncoding.EncodeToString(k.PublicKey().Marshal()) }

func deviceTextError(err error) error { return control.NewError(control.CodeDeviceText, err.Error()) }

// newDevice is the device of a request with what it is proposed as.
type newDevice struct {
	args        control.StationDeviceArgs
	fingerprint string
	confirm     bool
}

// ProposeDevice asks each coupled host how the new device of a stands there and, with a.Confirm, proposes it to every host
// that has no proposal for it. The answer then holds the list for the device. A host that is not reached, or takes no
// proposal, is named with the reason. Nothing is kept here, so a second run reads the states again and sends only what is
// missing.
func (s *Station) ProposeDevice(a control.DeviceProposeArgs) (control.DeviceProposeResult, error) {
	var none control.DeviceProposeResult
	req, err := devicetext.DecodeRequest(a.Text)
	if err != nil {
		return none, deviceTextError(err)
	}
	if _, ok := control.StationAccountOf(a.Role); !ok {
		return none, control.NewError(control.CodeInvalid, "the role of a device is read or propose")
	}
	if utf8.RuneCountInString(a.Reason) > control.ProposalMaxReasonChars {
		return none, control.NewError(control.CodeInvalid, "the reason is too long")
	}
	if a.Confirm {
		// Two runs at once could both find a host without a proposal.
		s.Hosts.KeyMu.Lock()
		defer s.Hosts.KeyMu.Unlock()
	}
	list, err := s.deviceHosts(req, a.Group)
	if err != nil {
		return none, err
	}
	d := newDevice{fingerprint: req.Fingerprint(), confirm: a.Confirm,
		args: control.StationDeviceArgs{Name: req.Name, Key: req.Key, Role: a.Role, Escrow: req.Escrow, Reason: a.Reason}}
	res := control.DeviceProposeResult{Name: req.Name, Fingerprint: d.fingerprint, Hosts: make([]control.DeviceHost, len(list))}
	// The list has to fit before anything is sent, also with the longest id a host may answer.
	for i, p := range list {
		res.Hosts[i] = d.on(p)
		res.Hosts[i].StationID, res.Hosts[i].Role = strings.Repeat("x", 32), control.StationRolePropose
	}
	if _, err := deviceList(d.fingerprint, list, res.Hosts); err != nil {
		return none, control.NewError(control.CodeTooLarge, "the list for the device cannot be made: "+err.Error())
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, deviceParallel)
	for i, p := range list {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			res.Hosts[i] = s.deviceAt(p, d)
		})
	}
	wg.Wait()
	if a.Confirm {
		if res.Text, err = deviceList(d.fingerprint, list, res.Hosts); err != nil {
			return none, s.Internal("the list for the device cannot be made, but the proposals were sent; run the command again", err)
		}
	}
	return res, nil
}

// deviceHosts returns the pairings the device of req is proposed to, those of group unless it is nil.
func (s *Station) deviceHosts(req devicetext.Request, group *string) ([]pairings.Pairing, error) {
	list, err := s.Hosts.Pairings()
	if err != nil {
		return nil, err
	}
	keys, err := pairings.LoadKeys(s.Hosts.Files)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, s.Internal("the key of this instance cannot be used", err)
	}
	if keys.Find(req.Fingerprint()) != nil {
		return nil, control.NewError(control.CodeDeviceOwn, "this is the text of this control station itself; it belongs on the control station that is coupled to the hosts already")
	}
	if group != nil {
		list = slices.DeleteFunc(list, func(p pairings.Pairing) bool { return p.Group != *group })
		if len(list) == 0 {
			return nil, control.NewError(control.CodeNoSuchGroup, pairings.ErrNoGroup.Error())
		}
	}
	if len(list) == 0 {
		return nil, control.NewError(control.CodeNotCoupled, "this control station is not coupled to a host")
	}
	return list, nil
}

// on is the device on the host of p before the host was asked.
func (d newDevice) on(p pairings.Pairing) control.DeviceHost {
	return control.DeviceHost{Name: stationquery.Name(p), Group: p.Group, StationID: d.args.Name, Role: d.args.Role, State: control.DeviceNotProposed}
}

// deviceAt asks the host of p how d stands there and, when it has no proposal for d and d is confirmed, sends one.
func (s *Station) deviceAt(p pairings.Pairing, d newDevice) control.DeviceHost {
	h := d.on(p)
	if p.Role != control.StationRolePropose {
		h.State, h.Code = control.DeviceTokenOnly, control.CodeCoupledReadOnly
		return h
	}
	list, err := s.Hosts.Proposals(p)
	if err != nil {
		h.State = control.DeviceNotRead
		return failedDevice(h, err)
	}
	found, settled := proposedDevice(list.Proposals, d.fingerprint, d.args.Role)
	switch {
	case settled:
		return takenDevice(h, found)
	case !list.Devices:
		h.State, h.Code = control.DeviceTokenOnly, control.CodeCoupledUnsupported
		return h
	case !d.confirm:
		return h
	}
	sent, err := s.Hosts.ProposeDevice(p, d.args)
	if err != nil {
		return failedDevice(h, err)
	}
	h = takenDevice(h, sent)
	h.Submitted = true
	return h
}

// proposedDevice returns the proposal that decides how the device with the key fingerprint stands. settled is false when
// none was sent, or the last one ended without a decision against the device, so another one may follow. A rejected one
// settles it for its role, which an administrator there refused.
func proposedDevice(list []control.StationProposal, fingerprint, role string) (found control.StationProposal, settled bool) {
	list = slices.DeleteFunc(slices.Clone(list), func(p control.StationProposal) bool { return p.Device == nil || p.Device.Fingerprint != fingerprint })
	slices.SortStableFunc(list, func(a, b control.StationProposal) int { return b.Submitted.Compare(a.Submitted) })
	for _, p := range list {
		if slices.Contains([]string{control.ProposalOpen, control.ProposalApproving, control.ProposalApplied, control.ProposalUnknown}, p.State) {
			return p, true
		}
	}
	i := slices.IndexFunc(list, func(p control.StationProposal) bool {
		return p.State == control.ProposalRejected && p.Device.Role == role
	})
	if i < 0 {
		return control.StationProposal{}, false
	}
	return list[i], true
}

// takenDevice is h with the proposal p of the host.
func takenDevice(h control.DeviceHost, p control.StationProposal) control.DeviceHost {
	h.StationID, h.Role, h.State, h.KeepsBackupKeys, h.Message = p.Device.Name, p.Device.Role, p.State, p.Device.KeepsBackupKeys, p.Message
	return h
}

// failedDevice is h with what err says about the question or the proposal.
func failedDevice(h control.DeviceHost, err error) control.DeviceHost {
	var ce *control.Error
	if !errors.As(err, &ce) {
		ce = control.NewError(control.CodeInternal, "the proposal could not be sent")
	}
	h.Code, h.Message = ce.Code, ce.Message
	switch ce.Code {
	case control.CodeCoupledUnclear:
		h.State = control.DeviceUnclear
	case control.CodeCoupledUnsupported:
		h.State = control.DeviceTokenOnly
	}
	return h
}

// deviceList is the text of the hosts of list, with the states in hosts, for the device whose key has the fingerprint
// device.
func deviceList(device string, list []pairings.Pairing, hosts []control.DeviceHost) (string, error) {
	l := devicetext.List{Device: device}
	for i, p := range list {
		h := hosts[i]
		l.Hosts = append(l.Hosts, devicetext.Host{Address: p.Address, Port: p.Port, Relay: p.Relay, HostKeyType: p.HostKeyType,
			HostKeyFingerprint: p.HostKeyFingerprint, Group: p.Group, ID: h.StationID, Role: h.Role, State: h.State})
	}
	return devicetext.EncodeList(l)
}

// ImportDevice takes the list another control station made for this one. With a.Confirm it keeps the hosts that are new, as
// waiting for their admission, and asks every host now, which checks its host key and shows whether it lets this station
// in. A pairing that stands is never changed.
func (s *Station) ImportDevice(a control.DeviceImportArgs) (control.DeviceImportResult, error) {
	l, err := devicetext.DecodeList(a.Text)
	if err != nil {
		return control.DeviceImportResult{}, deviceTextError(err)
	}
	res, err := s.takeList(l, a.Confirm)
	if err != nil || !a.Confirm {
		return res, err
	}
	now, err := s.Hosts.Hosts(true)
	// A round that ran already did not know the new hosts.
	if err == nil && slices.ContainsFunc(now.Hosts, func(e control.HostEntry) bool { return e.CheckedAt == nil }) {
		now, err = s.Hosts.Hosts(true)
	}
	if err != nil {
		return res, s.Internal("the hosts are kept, but their state cannot be read", err)
	}
	res.AreaOn = now.AreaOn
	for i := range res.Hosts {
		h := &res.Hosts[i]
		at := slices.IndexFunc(now.Hosts, func(e control.HostEntry) bool { return e.Fingerprint == h.Fingerprint })
		if at < 0 {
			continue
		}
		e := now.Hosts[at]
		h.State, h.Reason, h.ReasonDetail = cmp.Or(e.Admission, control.DeviceAdmitted), e.Reason, e.ReasonDetail
	}
	return res, nil
}

// takeList is ImportDevice up to the questions to the hosts.
func (s *Station) takeList(l devicetext.List, save bool) (control.DeviceImportResult, error) {
	var none control.DeviceImportResult
	s.Hosts.KeyMu.Lock()
	defer s.Hosts.KeyMu.Unlock()
	keys, err := pairings.LoadKeys(s.Hosts.Files)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return none, s.Internal("the key of this instance cannot be used", err)
	}
	if keys.Find(l.Device) == nil {
		return none, control.NewError(control.CodeDeviceOther, "the list is for the key "+l.Device+", which this control station does not hold: it was made for another device, or this one swapped its key since")
	}
	list := make([]pairings.Pairing, len(l.Hosts))
	for i, h := range l.Hosts {
		list[i] = h.Pairing(l.Device)
		list[i].PairedAt = s.Now().UTC()
	}
	may := func(p pairings.Pairing) bool {
		return p.Admission != control.DeviceTokenOnly && p.Admission != control.ProposalRejected
	}
	store := pairings.Open(s.Hosts.Files)
	outcomes, err := store.Import(list, may, save)
	if err != nil {
		return none, s.Internal("the hosts cannot be kept", err)
	}
	standing, err := store.List()
	if err != nil {
		return none, s.Internal("the list of pairings cannot be used", err)
	}
	res := control.DeviceImportResult{Fingerprint: l.Device, Hosts: make([]control.DeviceImportHost, len(list))}
	for i, p := range list {
		// A host that is kept shows as it stands here, not as the list says.
		if at := slices.IndexFunc(standing, func(o pairings.Pairing) bool { return o.HostKeyFingerprint == p.HostKeyFingerprint }); at >= 0 && outcomes[i] == control.DeviceHostKept {
			p = standing[at]
		}
		res.Hosts[i] = control.DeviceImportHost{Name: stationquery.Name(p), Address: p.Address, Port: p.Port, Relay: (*control.Relay)(p.Relay),
			KeyType: p.HostKeyType, Fingerprint: p.HostKeyFingerprint, Group: p.Group, StationID: p.ID, Role: p.Role, Outcome: outcomes[i],
			State: cmp.Or(p.Admission, control.DeviceAdmitted)}
	}
	return res, nil
}
