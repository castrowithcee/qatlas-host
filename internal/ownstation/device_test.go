package ownstation

import (
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// devices are a control station that is coupled to hosts and a new one that shall get them.
type devices struct {
	t        *testing.T
	old, new *Station
	request  string
}

func newDevices(t *testing.T, hosts ...*pairclienttest.Invited) *devices {
	t.Helper()
	d := &devices{t: t}
	d.old, _, _ = created(t)
	d.new, _, _ = created(t)
	for _, h := range hosts {
		redeem(t, d.old, h)
	}
	res, err := core(t, d.new).RequestDevice(control.DeviceRequestArgs{Name: "laptop"})
	ok(t, err)
	d.request = res.Text
	return d
}

func (d *devices) propose(confirm bool) control.DeviceProposeResult {
	d.t.Helper()
	res, err := core(d.t, d.old).ProposeDevice(control.DeviceProposeArgs{Text: d.request, Role: control.StationRolePropose, Confirm: confirm})
	ok(d.t, err)
	return res
}

func (d *devices) importText(text string, confirm bool) []control.DeviceImportHost {
	d.t.Helper()
	res, err := core(d.t, d.new).ImportDevice(control.DeviceImportArgs{Text: text, Confirm: confirm})
	ok(d.t, err)
	return res.Hosts
}

func wantDevice(t *testing.T, h control.DeviceHost, state, code string) {
	t.Helper()
	if h.State != state || h.Code != code {
		t.Fatalf("host = %+v, want the state %s and the code %q", h, state, code)
	}
}

func TestALookProposesAndKeepsNothingAndTheTextsHoldNoPrivateKey(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	look := d.propose(false)
	if wantDevice(t, look.Hosts[0], control.DeviceNotProposed, ""); look.Text != "" || h.DeviceRequests() != 0 || look.Name != "laptop" {
		t.Fatalf("a look proposed: %+v", look)
	}
	sent := d.propose(true)
	if wantDevice(t, sent.Hosts[0], control.ProposalOpen, ""); !sent.Hosts[0].Submitted || !sent.Hosts[0].KeepsBackupKeys || h.DeviceRequests() != 1 {
		t.Fatalf("propose = %+v", sent)
	}
	noPrivateKey(t, d, d.request, sent.Text)
	if got := d.importText(sent.Text, false); got[0].Outcome != control.DeviceHostNew || len(hosts(t, d.new, false)) != 0 {
		t.Fatalf("a look at the list = %+v", got)
	}
}

func TestANewDeviceGetsAHostOnceItsAdministratorAdmitsIt(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	ok(t, core(t, d.old).SetGroup(control.GroupSetArgs{Hosts: []string{hosts(t, d.old, false)[0].Name}, Group: "Family"}))
	if got := d.importText(d.propose(true).Text, true); got[0].State != control.ProposalOpen || got[0].Reason != "" {
		t.Fatalf("import = %+v", got)
	}
	e := hosts(t, d.new, true)[0]
	if e.State != control.HostWaiting || e.Reason != "" || e.Admission != control.ProposalOpen || e.Group != "Family" || e.StationID != "laptop" {
		t.Fatalf("host before the admission = %+v", e)
	}
	_, err := core(t, d.new).Propose(control.ControlProposeArgs{Host: e.Name, Updates: true}, func(string) {})
	wantCode(t, err, control.CodeCoupledWaiting)

	h.Decide(control.ProposalApplied, "")
	if e = hosts(t, d.new, true)[0]; e.State != control.HostReachable || e.Admission != "" {
		t.Fatalf("host after the admission = %+v", e)
	}
	if e = hosts(t, d.old, true)[0]; e.State != control.HostReachable {
		t.Fatalf("the first station = %+v", e)
	}
	d.bothAgain(h)
}

// bothAgain passes both texts on once more, which changes nothing.
func (d *devices) bothAgain(h *pairclienttest.Invited) {
	d.t.Helper()
	again := d.propose(true)
	if wantDevice(d.t, again.Hosts[0], control.ProposalApplied, ""); again.Hosts[0].Submitted || h.DeviceRequests() != 1 {
		d.t.Fatalf("the second run = %+v", again)
	}
	if got := d.importText(again.Text, true); got[0].Outcome != control.DeviceHostKept || got[0].State != control.DeviceAdmitted {
		d.t.Fatalf("the second import = %+v", got)
	}
}

func noPrivateKey(t *testing.T, d *devices, texts ...string) {
	t.Helper()
	for _, text := range texts {
		body := strings.TrimSuffix(text[strings.LastIndex(text[:14], "-")+1:], devicetext.End)
		raw, err := base64.RawURLEncoding.DecodeString(body)
		ok(t, err)
		for _, s := range []*Station{d.old, d.new} {
			for _, name := range []string{pairings.KeyFile, pairings.EscrowKeyFile} {
				doc, err := core(t, s).Hosts.Files.Read(name)
				ok(t, err)
				// The document as a whole and each line of the key in it.
				for _, part := range strings.FieldsFunc(string(doc), func(r rune) bool { return strings.ContainsRune(`"\{}:,`, r) }) {
					if len(part) > 40 && strings.Contains(string(raw), strings.TrimPrefix(part, "n")) {
						t.Fatalf("a text holds a part of %s", name)
					}
				}
			}
		}
		if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), backupKey) || strings.Contains(string(raw), "SECRET") {
			t.Fatal("a text holds a secret")
		}
	}
}

func TestARejectedDeviceShowsAfterTheListIsPassedOnAgain(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	d.importText(d.propose(true).Text, true)
	h.Decide(control.ProposalRejected, "not known here")

	// The device alone sees a login that is not accepted, as before the decision.
	if e := hosts(t, d.new, true)[0]; e.State != control.HostWaiting || e.Admission != control.ProposalOpen {
		t.Fatalf("host = %+v", e)
	}
	again := d.propose(true)
	if wantDevice(t, again.Hosts[0], control.ProposalRejected, ""); again.Hosts[0].Message != "not known here" || h.DeviceRequests() != 1 {
		t.Fatalf("propose = %+v", again)
	}
	if got := d.importText(again.Text, true); got[0].Outcome != control.DeviceHostUpdated || got[0].State != control.ProposalRejected {
		t.Fatalf("import = %+v", got)
	}
	if e := hosts(t, d.new, true)[0]; e.State != control.HostWaiting || e.Admission != control.ProposalRejected {
		t.Fatalf("host = %+v", e)
	}
}

func TestHostsThatTakeNoProposalAreNamedAndTheRestGoesOn(t *testing.T) {
	good, earlier, down, read := pairclienttest.StartInvited(t, "good", backupKey), pairclienttest.StartInvited(t, "earlier", backupKey),
		pairclienttest.StartInvited(t, "down", backupKey), pairclienttest.StartInvited(t, "read", backupKey)
	d := newDevices(t, good, earlier, down, read)
	earlier.Earlier.Store(true)
	down.Down.Store(true)
	files := core(t, d.old).Hosts.Files
	list, err := pairings.Open(files).List()
	ok(t, err)
	list[3].Role = control.StationRoleRead
	ok(t, pairings.Open(files).Add(list[3]))

	res := d.propose(true)
	wantDevice(t, res.Hosts[0], control.ProposalOpen, "")
	wantDevice(t, res.Hosts[1], control.DeviceTokenOnly, control.CodeCoupledUnsupported)
	wantDevice(t, res.Hosts[2], control.DeviceNotRead, control.CodeCoupledUnreachable)
	wantDevice(t, res.Hosts[3], control.DeviceTokenOnly, control.CodeCoupledReadOnly)
	got := d.importText(res.Text, true)
	for i, want := range []string{control.DeviceHostNew, control.DeviceHostSkipped, control.DeviceHostNew, control.DeviceHostSkipped} {
		if got[i].Outcome != want {
			t.Fatalf("host %d = %+v, want %s", i, got[i], want)
		}
	}
	if earlier.DeviceRequests() != 0 || read.DeviceRequests() != 0 || got[2].Reason != "no-connection" {
		t.Fatalf("proposals went out, or the host that is down = %+v", got[2])
	}

	// The next run sends only what is missing.
	down.Down.Store(false)
	res = d.propose(true)
	wantDevice(t, res.Hosts[2], control.ProposalOpen, "")
	if good.DeviceRequests() != 1 || down.DeviceRequests() != 1 || res.Hosts[0].Submitted || !res.Hosts[2].Submitted {
		t.Fatalf("second run = %+v", res.Hosts)
	}
	if got = d.importText(res.Text, true); got[2].Outcome != control.DeviceHostUpdated || got[2].State != control.ProposalOpen {
		t.Fatalf("second import = %+v", got[2])
	}
	// A list made while the host is down again does not take the state back.
	down.Down.Store(true)
	if got = d.importText(d.propose(true).Text, true); got[2].Outcome != control.DeviceHostKept || got[2].State != control.ProposalOpen {
		t.Fatalf("third import = %+v", got[2])
	}
}

func TestAnExpiredProposalIsSentAgainAndARejectedOneNot(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	d.propose(true)
	h.Decide(control.ProposalExpired, "")
	if res := d.propose(true); !res.Hosts[0].Submitted || h.DeviceRequests() != 2 {
		t.Fatalf("after the end = %+v", res.Hosts)
	}
	h.Decide(control.ProposalRejected, "")
	if res := d.propose(true); res.Hosts[0].Submitted || h.DeviceRequests() != 2 {
		t.Fatalf("after the rejection = %+v", res.Hosts)
	}
}

func TestTheFirstContactChecksTheHostKeyOfTheList(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	l, err := devicetext.DecodeList(d.propose(true).Text)
	ok(t, err)
	h.Decide(control.ProposalApplied, "")
	other, _ := pairclienttest.NewKey(t)
	l.Hosts[0].HostKeyFingerprint = ssh.FingerprintSHA256(other.PublicKey())
	text, err := devicetext.EncodeList(l)
	ok(t, err)
	if got := d.importText(text, true); got[0].Reason != "host-key" || got[0].State != control.ProposalOpen {
		t.Fatalf("import = %+v", got)
	}
	if e := hosts(t, d.new, true)[0]; e.State != control.HostUnreachable || e.Admission != control.ProposalOpen {
		t.Fatalf("host = %+v", e)
	}
	if strings.Contains(strings.Join(h.Read(), ""), `"`+control.StatusCommand+`"`) {
		t.Fatal("the host was asked although its key is another one")
	}
	// The right list names another host at the same address, which stays apart from the one that waits.
	if got := d.importText(d.propose(true).Text, true); got[0].Outcome != control.DeviceHostConflict {
		t.Fatalf("the right list = %+v", got)
	}
}

func TestASwapOfTheKeyWhileAHostWaitsKeepsTheProposedKey(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	// The host answers a swap with the one id it knows.
	req, err := core(t, d.new).RequestDevice(control.DeviceRequestArgs{Name: "office"})
	ok(t, err)
	d.request = req.Text
	d.importText(d.propose(true).Text, true)
	res, err := core(t, d.new).Rekey()
	if err != nil || len(res.Hosts) != 1 || res.Hosts[0].Swapped || res.Hosts[0].Reason != control.HostWaiting {
		t.Fatalf("rekey = %+v, %v", res, err)
	}
	h.Decide(control.ProposalApplied, "")
	if e := hosts(t, d.new, true)[0]; e.State != control.HostReachable || !e.KeySwapOpen {
		t.Fatalf("host after the admission = %+v", e)
	}
	if e := hosts(t, d.new, true)[0]; e.State != control.HostReachable || e.KeySwapOpen || len(keys(t, d.new).Older) != 0 {
		t.Fatalf("host after the swap = %+v", e)
	}
}

func TestAListIsTakenByTheDeviceItNamesOnly(t *testing.T) {
	h := pairclienttest.StartInvited(t, "office", backupKey)
	d := newDevices(t, h)
	text := d.propose(true).Text
	_, err := core(t, d.old).ImportDevice(control.DeviceImportArgs{Text: text, Confirm: true})
	wantCode(t, err, control.CodeDeviceOther)
	// No pairing names the key of the request yet, so a swap drops it and the list is worth nothing here.
	_, err = core(t, d.new).Rekey()
	ok(t, err)
	_, err = core(t, d.new).ImportDevice(control.DeviceImportArgs{Text: text, Confirm: true})
	wantCode(t, err, control.CodeDeviceOther)

	own, err := core(t, d.old).RequestDevice(control.DeviceRequestArgs{Name: "desk"})
	ok(t, err)
	_, err = core(t, d.old).ProposeDevice(control.DeviceProposeArgs{Text: own.Text, Role: "read", Confirm: true})
	wantCode(t, err, control.CodeDeviceOwn)
	for _, a := range []control.DeviceProposeArgs{{Text: "x", Role: "read"}, {Text: text, Role: "read"}} {
		_, err = core(t, d.old).ProposeDevice(a)
		wantCode(t, err, control.CodeDeviceText)
	}
	_, err = core(t, d.old).ProposeDevice(control.DeviceProposeArgs{Text: d.request, Role: "admin"})
	wantCode(t, err, control.CodeInvalid)
	none := "Nobody"
	_, err = core(t, d.old).ProposeDevice(control.DeviceProposeArgs{Text: d.request, Role: "read", Group: &none})
	wantCode(t, err, control.CodeNoSuchGroup)
	_, err = core(t, d.new).ProposeDevice(control.DeviceProposeArgs{Text: own.Text, Role: "read"})
	wantCode(t, err, control.CodeNotCoupled)
}
