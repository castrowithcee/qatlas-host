package hostservice

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// deviceHost is a host whose station office of the role propose proposes devices.
type deviceHost struct {
	proposing
	readFile, proposeFile string
}

func recipient(t *testing.T) string {
	t.Helper()
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k.Recipient()
}

func startDevices(t *testing.T, read, propose string) deviceHost {
	t.Helper()
	peer := &atomic.Uint32{}
	peer.Store(proposeUID)
	h := deviceHost{proposing: proposing{peer: peer}}
	h.env = startCfg(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(_ string, c *Config) {
		c.inviteTicker = func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} }
		h.readFile, h.proposeFile = writeStationKeys(t, c.stationHomes[control.StationRoleRead]), writeStationKeys(t, c.stationHomes[control.StationRolePropose])
	})
	h.write(t, h.readFile, read)
	h.write(t, h.proposeFile, propose)
	return h
}

func (h deviceHost) write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (h deviceHost) device(id string, args any) (control.StationProposal, error) {
	var out control.StationProposal
	err := ask(context.Background(), h.endpoint, id, control.StationDeviceCommand, args, &out)
	return out, err
}

// shown is the proposal id as root reads it.
func (h deviceHost) shown(t *testing.T, id string) control.ProposalShowResult {
	t.Helper()
	var out control.ProposalShowResult
	if err := h.as(0, func() error { return h.do(control.ProposalShowCommand, control.ProposalIDArgs{ID: id}, &out) }); err != nil {
		t.Fatal(err)
	}
	return out
}

func (h deviceHost) approve(p control.ProposalShowResult) error {
	return h.as(0, func() error {
		return h.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: p.ID, Fingerprint: p.Fingerprint}, nil)
	})
}

func office(t *testing.T, comment string) string {
	return stationkeys.Key{ID: "office", Type: "ssh-ed25519", Key: newBlob(t), Comment: "role=propose" + comment}.Line() + "\n"
}

func TestAStationProposesAnotherDeviceAndNothingButTheProposalChanges(t *testing.T) {
	line := office(t, " escrow="+recipient(t))
	h := startDevices(t, "", line)
	a := control.StationDeviceArgs{Name: "laptop", Key: newBlob(t), Role: control.StationRolePropose, Escrow: recipient(t), Reason: "second\ndevice"}
	sent, err := h.device("office", a)
	want := control.StationDevice{Name: "laptop", Fingerprint: stationkeys.Key{Key: a.Key}.Fingerprint(), Role: a.Role, KeepsBackupKeys: true}
	if err != nil || sent.State != control.ProposalOpen || sent.Action != hostproposal.DeviceAction || !slices.Equal(sent.Args, []string{"laptop", "propose"}) ||
		sent.Device == nil || *sent.Device != want || sent.Reason != "second device" {
		t.Fatalf("proposed %+v (%+v), %v", sent, sent.Device, err)
	}
	wantAdmission(t, h.shown(t, sent.ID), a)
	for path, content := range map[string]string{h.readFile: "", h.proposeFile: line} {
		if got, err := os.ReadFile(path); err != nil || string(got) != content {
			t.Fatalf("%s changed: %s, %v", path, got, err)
		}
	}
	var list control.StationProposalsResult
	if err := ask(context.Background(), h.endpoint, "office", control.StationProposalsCommand, nil, &list); err != nil || !list.Devices || len(list.Proposals) != 1 || *list.Proposals[0].Device != want {
		t.Fatalf("list %+v, %v", list, err)
	}
	h.wantSubmissionLogged(t)
}

// wantAdmission checks that root sees exactly the device a, bound to the fingerprint of the proposal.
func wantAdmission(t *testing.T, shown control.ProposalShowResult, a control.StationDeviceArgs) {
	t.Helper()
	var change control.ProposalHostChange
	if err := json.Unmarshal(shown.Content, &change); err != nil {
		t.Fatal(err)
	}
	if shown.Kind != control.ProposalKindStationDevice || shown.Station != "office" || !proposals.Bound(shown) ||
		change.Action != hostproposal.DeviceAction || !slices.Equal(change.Args, []string{"laptop", "propose", a.Key, "office", a.Escrow}) {
		t.Fatalf("root sees %+v with %+v", shown, change)
	}
	forged := shown
	forged.Content = json.RawMessage(strings.Replace(string(shown.Content), a.Key, newBlob(t), 1))
	if proposals.Bound(forged) {
		t.Error("another key passes for the one that was shown")
	}
}

// wantSubmissionLogged checks that the action log names the station that proposed.
func (h deviceHost) wantSubmissionLogged(t *testing.T) {
	t.Helper()
	if !slices.ContainsFunc(h.entries(t), func(r auditlog.Record) bool {
		return r.Entry.Action == auditlog.OperationProposalSubmit && r.Entry.Station == "office" && r.Entry.Result == auditlog.ResultSuccess
	}) {
		t.Fatal("the log lacks the proposal of the station")
	}
}

func TestADeviceKeepsBackupKeysOnlyWhenTheAskingStationDoes(t *testing.T) {
	h := startDevices(t, "", office(t, ""))
	sent, err := h.device("office", control.StationDeviceArgs{Name: "laptop", Key: newBlob(t), Role: "read", Escrow: recipient(t)})
	if err != nil || sent.Device.KeepsBackupKeys || strings.Contains(string(h.shown(t, sent.ID).Content), "age1") {
		t.Fatalf("proposed %+v, %v", sent.Device, err)
	}
}

func TestOnlyAStationOfTheRoleProposeProposesADevice(t *testing.T) {
	a := control.StationDeviceArgs{Name: "laptop", Key: newBlob(t), Role: "read"}
	h := startDevices(t, readKey("reader", newBlob(t)).Line()+"\n", office(t, ""))
	content, _ := json.Marshal(control.ProposalHostChange{Action: hostproposal.DeviceAction,
		Args: hostproposal.Device{ID: a.Name, Role: a.Role, Key: a.Key, By: "office"}.Args()})
	for _, uid := range []uint32{0, 4100} {
		_ = h.as(uid, func() error {
			wantCode(t, h.do(control.StationDeviceCommand, a, nil), control.CodeUnknownCommand)
			for _, kind := range []string{control.ProposalKindStationDevice, control.ProposalKindHostChange} {
				wantCode(t, h.do(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: kind, Content: content}, nil), control.CodeInvalid)
			}
			return nil
		})
	}
	_ = h.as(stationUID, func() error {
		_, err := h.device("reader", a)
		wantCode(t, err, control.CodeNotAllowed)
		return nil
	})
	_, err := h.propose("office", control.StationProposeArgs{Action: hostproposal.DeviceAction, Args: []string{"laptop", "read", a.Key, "office"}})
	wantCode(t, err, control.CodeInvalid)
	if files, _ := filepath.Glob(filepath.Join(h.stateDir, "proposals", "*")); len(files) != 0 {
		t.Fatalf("stored %v", files)
	}
}

func TestADeviceProposalIsCheckedStrictly(t *testing.T) {
	taken, invited := newBlob(t), newBlob(t)
	invitation := stationkeys.Invitation{ID: "tablet", Expires: serviceNow, Key: invited}.Line() + "\n"
	h := startDevices(t, readKey("reader", taken).Line()+"\n"+invitation, office(t, ""))
	good := control.StationDeviceArgs{Name: "laptop", Key: newBlob(t), Role: "read"}
	for name, change := range map[string]func(*control.StationDeviceArgs){
		"no name": func(a *control.StationDeviceArgs) { a.Name = "" }, "control characters": func(a *control.StationDeviceArgs) { a.Name = "lap\x1b[31m" },
		"long name": func(a *control.StationDeviceArgs) { a.Name = strings.Repeat("a", 33) }, "own name": func(a *control.StationDeviceArgs) { a.Name = "office" },
		"name of a station": func(a *control.StationDeviceArgs) { a.Name = "reader" }, "name of an invitation": func(a *control.StationDeviceArgs) { a.Name = "tablet" },
		"higher role": func(a *control.StationDeviceArgs) { a.Role = "admin" }, "no role": func(a *control.StationDeviceArgs) { a.Role = "" },
		"no key": func(a *control.StationDeviceArgs) { a.Key = "AAAA" }, "key with a line": func(a *control.StationDeviceArgs) { a.Key += "\nssh-ed25519 " + a.Key },
		"key of a station": func(a *control.StationDeviceArgs) { a.Key = taken }, "key of an invitation": func(a *control.StationDeviceArgs) { a.Key = invited },
		"recipient": func(a *control.StationDeviceArgs) { a.Escrow = "age1x" },
		"reason":    func(a *control.StationDeviceArgs) { a.Reason = strings.Repeat("a", control.ProposalMaxReasonChars+1) },
	} {
		t.Run(name, func(t *testing.T) {
			a := good
			change(&a)
			_, err := h.device("office", a)
			wantCode(t, err, control.CodeInvalid)
			if strings.Contains(err.Error(), "\x1b") {
				t.Error("the refusal repeats what was sent")
			}
		})
	}
	_, err := h.device("office", json.RawMessage(`{"name":"laptop","key":"AAAA","role":"read","own_server":true}`))
	wantCode(t, err, control.CodeBadRequest)
}

func TestTheApprovalOfADeviceNeedsTheCouplingThatProposedIt(t *testing.T) {
	h := startDevices(t, "", office(t, ""))
	sent, err := h.device("office", control.StationDeviceArgs{Name: "laptop", Key: newBlob(t), Role: "read"})
	if err != nil {
		t.Fatal(err)
	}
	shown := h.shown(t, sent.ID)
	h.write(t, h.readFile, readKey("laptop", newBlob(t)).Line()+"\n")
	wantCode(t, h.approve(shown), control.CodeInvalid)
	h.write(t, h.readFile, "")
	// Another station got the id of the removed one, which ends what the first one proposed.
	invite := newBlob(t)
	h.write(t, h.proposeFile, stationkeys.Invitation{ID: "office", Expires: time.Now().Add(100 * 365 * 24 * time.Hour), Key: invite, Role: "propose"}.Line()+"\n")
	_ = ask(context.Background(), h.endpoint, "office", control.StationPairCommand, control.StationPairArgs{Key: newBlob(t)}, nil)
	h.write(t, h.proposeFile, office(t, ""))
	wantCode(t, h.approve(shown), control.CodeInvalid)
	if got := h.shown(t, sent.ID); got.State != control.ProposalOpen {
		t.Fatalf("state %s", got.State)
	}
}

func TestAnAdmittedDeviceDoesNotGetTheProposalsOfAnEarlierStationOfItsName(t *testing.T) {
	laptop := stationkeys.Key{ID: "laptop", Type: "ssh-ed25519", Key: newBlob(t), Comment: "role=propose"}.Line() + "\n"
	line := office(t, "")
	h := startDevices(t, "", line+laptop)
	if _, err := h.propose("laptop", lock); err != nil {
		t.Fatal(err)
	}
	h.write(t, h.proposeFile, line)
	sent, err := h.device("office", control.StationDeviceArgs{Name: "laptop", Key: newBlob(t), Role: "propose"})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.approve(h.shown(t, sent.ID)); err != nil {
		t.Fatal(err)
	}
	h.write(t, h.proposeFile, line+laptop)
	if got := h.list(t, "laptop"); len(got) != 0 {
		t.Fatalf("the new device sees %+v", got)
	}
}
