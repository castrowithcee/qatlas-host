package pairclienttest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// Invited is a fake host with an open invitation for the role propose. It registers the key of the station that redeems
// Token and from then on answers it: the questions of Station, its proposals and its backup key.
type Invited struct {
	*Station
	Token string
	// OnPair, when set, runs after the host registered a key and before it answers.
	OnPair func()
	// Earlier makes it a host of an earlier release, which takes no device and no profile.
	Earlier atomic.Bool
	// OnProfile, when set, answers a profile instead of the host, which then keeps none.
	OnProfile func() []byte

	mu        sync.Mutex
	keys      map[string]ssh.PublicKey
	asked     int
	recipient string
	backupKey string
	proposals []control.StationProposal
}

// StartInvited runs the host until the test ends. The invitation is for the station id; backupKey is the key of the
// backup target disk.
func StartInvited(t testing.TB, id, backupKey string) *Invited {
	t.Helper()
	invite, pem := NewKey(t)
	h := &Invited{Station: &Station{id: id, key: invite.PublicKey()}, backupKey: backupKey}
	h.run(t, control.StationRolePropose, h.answer)
	token, err := pairtoken.Encode(pairtoken.Token{Address: h.Address, Port: h.Port, HostKeyType: h.KeyType, HostKeyFingerprint: h.Fingerprint,
		ID: id, Role: control.StationRolePropose, Expires: time.Now().Add(time.Hour), Key: string(pem)})
	if err != nil {
		t.Fatal(err)
	}
	h.Token = token
	return h
}

// DeviceRequests is how often a control station asked the host to admit a device, refused ones included.
func (h *Invited) DeviceRequests() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.asked
}

// Decide gives every open proposal of a device state and message, as an administrator of the host would. With
// control.ProposalApplied the host accepts the key of the device from then on.
func (h *Invited) Decide(state, message string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.proposals {
		p := &h.proposals[i]
		if p.Device == nil || p.State != control.ProposalOpen {
			continue
		}
		p.State, p.Message = state, message
		if state == control.ProposalApplied {
			h.Station.mu.Lock()
			h.devices = append(h.devices, h.keys[p.ID])
			h.Station.mu.Unlock()
		}
	}
}

func (h *Invited) answer(line string) []byte {
	var req struct {
		Question string
		Key      string
		Escrow   string
		Args     json.RawMessage
	}
	switch _ = json.Unmarshal([]byte(line), &req); {
	case line == "":
		return []byte{}
	case req.Question == "" && req.Key != "":
		return h.pair(req.Key, req.Escrow)
	case req.Question == control.StationBackupKeysCommand:
		return h.sealed()
	case req.Question == control.StationProposeCommand, req.Question == control.StationDeviceCommand, req.Question == control.StationWithdrawCommand, req.Question == control.StationProposalsCommand:
		return h.propose(req.Question, req.Args)
	case req.Question == control.StationProfileCommand:
		return h.profile(req.Args)
	}
	return h.Station.answer(line)
}

func (h *Invited) pair(key, recipient string) []byte {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key))
	if err != nil {
		return refuse("bad-key")
	}
	h.mu.Lock()
	h.recipient = recipient
	h.mu.Unlock()
	h.Station.mu.Lock()
	h.key = k
	h.Station.mu.Unlock()
	if h.OnPair != nil {
		h.OnPair()
	}
	return result(map[string]any{"id": h.id, "escrow": recipient != ""})
}

func (h *Invited) sealed() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	text, err := keyescrow.Seal(h.recipient, "disk", h.backupKey)
	if err != nil {
		return refuse("internal")
	}
	return result(control.StationBackupKeysResult{Kept: true, Targets: []control.StationBackupKey{{Target: "disk", Sealed: text}}})
}

// profile keeps a profile a control station proposes.
func (h *Invited) profile(args json.RawMessage) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Earlier.Load() {
		return refuse(control.CodeNotAllowed)
	}
	if h.OnProfile != nil {
		return h.OnProfile()
	}
	var a control.StationProfileArgs
	_ = json.Unmarshal(args, &a)
	p := control.StationProposal{ID: fmt.Sprintf("%s%016d", control.HostProposalIDPrefix, len(h.proposals)), State: control.ProposalOpen,
		Action: "profile.receive", Args: []string{a.Layer}, Reason: a.Reason, Submitted: time.Now().UTC(), Expires: time.Now().Add(time.Hour).UTC(),
		Profile: &control.StationProfile{Layer: a.Layer}}
	h.proposals = append(h.proposals, p)
	return result(p)
}

// DecideProfiles gives every open proposal of a profile state and the numbers of its run, nil for none.
func (h *Invited) DecideProfiles(state string, numbers *control.ProposalProfileOutcome) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.proposals {
		if p := &h.proposals[i]; p.Profile != nil && p.State == control.ProposalOpen {
			p.State, p.Profile = state, &control.StationProfile{Layer: p.Profile.Layer, Result: numbers}
		}
	}
}

func (h *Invited) propose(question string, args json.RawMessage) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	if question == control.StationDeviceCommand {
		h.asked++
		if h.Earlier.Load() {
			return refuse(control.CodeNotAllowed)
		}
	}
	switch question {
	case control.StationProposeCommand:
		var a control.StationProposeArgs
		_ = json.Unmarshal(args, &a)
		p := control.StationProposal{ID: fmt.Sprintf("%s%016d", control.HostProposalIDPrefix, len(h.proposals)), State: control.ProposalOpen,
			Action: a.Action, Args: a.Args, Reason: a.Reason, Submitted: time.Now().UTC(), Expires: time.Now().Add(time.Hour).UTC()}
		h.proposals = append(h.proposals, p)
		return result(p)
	case control.StationDeviceCommand:
		var a control.StationDeviceArgs
		_ = json.Unmarshal(args, &a)
		raw, _ := base64.StdEncoding.DecodeString(a.Key)
		k, err := ssh.ParsePublicKey(raw)
		if err != nil {
			return refuse("invalid-argument")
		}
		p := control.StationProposal{ID: fmt.Sprintf("%s%016d", control.HostProposalIDPrefix, len(h.proposals)), State: control.ProposalOpen,
			Action: "control.admit", Args: []string{a.Name, a.Role}, Reason: a.Reason, Submitted: time.Now().UTC(), Expires: time.Now().Add(time.Hour).UTC(),
			Device: &control.StationDevice{Name: a.Name, Role: a.Role, Fingerprint: ssh.FingerprintSHA256(k), KeepsBackupKeys: a.Escrow != ""}}
		if h.keys == nil {
			h.keys = map[string]ssh.PublicKey{}
		}
		h.keys[p.ID] = k
		h.proposals = append(h.proposals, p)
		return result(p)
	case control.StationWithdrawCommand:
		var a control.ProposalIDArgs
		_ = json.Unmarshal(args, &a)
		for i := range h.proposals {
			if h.proposals[i].ID == a.ID {
				h.proposals[i].State = control.ProposalWithdrawn
				return result(h.proposals[i])
			}
		}
		return refuse("no-such-proposal")
	}
	list := control.StationProposalsResult{Proposals: h.proposals}
	if !h.Earlier.Load() {
		list.Devices, list.ProfileFormat = true, 1
	}
	return result(list)
}

func result(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		return refuse("internal")
	}
	return []byte(`{"v":1,"ok":true,"result":` + string(raw) + "}\n")
}

func refuse(code string) []byte {
	return []byte(strings.ReplaceAll(`{"v":1,"ok":false,"error":{"code":"CODE","message":"x"}}`+"\n", "CODE", code))
}
