package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// demoDevice are the text of an invented device and the list of one host for it.
func demoDevice(t *testing.T) (req devicetext.Request, request, list string) {
	t.Helper()
	escrow, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	req = devicetext.Request{Name: "laptop", Key: strings.Fields(demoKey(t, 9))[1], Escrow: escrow.Recipient()}
	if request, err = devicetext.EncodeRequest(req); err != nil {
		t.Fatal(err)
	}
	if list, err = devicetext.EncodeList(devicetext.List{Device: req.Fingerprint(), Hosts: []devicetext.Host{{Address: "web.example.org", Port: 22,
		HostKeyType: "ssh-ed25519", HostKeyFingerprint: req.Fingerprint(), ID: "laptop", Role: control.StationRoleRead, State: control.ProposalOpen}}}); err != nil {
		t.Fatal(err)
	}
	return req, request, list
}

// deviceReports answers 'sudo qhost control device'; the two looks end with the code of a missing confirmation.
func deviceReports(argv []string) string {
	args := strings.Join(argv, " ")
	row := func(name, state, outcome, code, reason string) map[string]any {
		return map[string]any{"name": name, "state": state, "outcome": outcome, "code": code, "reason": reason}
	}
	out := map[string]any{"name": "laptop", "fingerprint": "SHA256:demoDemoDemo"}
	switch state := control.DeviceNotProposed; {
	case strings.Contains(args, "device request"):
		out["text"] = devicetext.RequestPrefix + strings.Repeat("Demo", 40) + devicetext.End
	case strings.Contains(args, "device propose"):
		if strings.Contains(args, "--confirm") {
			state = control.ProposalOpen
			out["text"] = devicetext.ListPrefix + strings.Repeat("Demo", 40) + devicetext.End
		}
		out["hosts"] = []any{row("web.example.org", state, "", "", ""), row("new.example.org", state, "", "", ""),
			row("db.example.org:2222", control.DeviceTokenOnly, "", control.CodeCoupledReadOnly, ""), row("old.example.org", control.DeviceTokenOnly, "", control.CodeCoupledUnsupported, ""),
			row("no.example.org", control.ProposalRejected, "", "", "not known here")}
	case strings.Contains(args, "device import"):
		state, code := control.ProposalOpen, ""
		if strings.Contains(args, "--confirm") {
			state, code = control.DeviceAdmitted, "host-key"
		}
		out["hosts"] = []any{row("web.example.org", state, control.DeviceHostNew, "", ""), row("bad.example.org", control.ProposalOpen, control.DeviceHostNew, code, ""),
			row("other.example.org", control.ProposalOpen, control.DeviceHostConflict, "", ""), row("no.example.org", control.ProposalRejected, control.DeviceHostSkipped, "", "")}
	}
	raw, _ := json.Marshal(out)
	return string(raw)
}

// deviceOpen opens the Control area as a person without root, pastes text after the first keys and presses the others.
func deviceOpen(first []string, text func(*testing.T) string, keys ...string) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		controlOpen(demoGroupHosts)(t, m)
		m.root = (&fakeRoot{reports: deviceReports}).hook()
		send(m, first...)
		if text != nil {
			paste(m, text(t))
		}
		send(m, keys...)
	}
}

func deviceRequestText(t *testing.T) string { _, request, _ := demoDevice(t); return request }

func deviceListText(t *testing.T) string { _, _, list := demoDevice(t); return list }

// deviceDialogCases are the forms, questions and messages of Add device.
func deviceDialogCases() []screenCase {
	propose, list := []string{"A", "ctrl+s"}, []string{"A", "pick:next", "ctrl+s"}
	return []screenCase{
		{id: "title:title.ctldevice", window: true, open: deviceOpen([]string{"A"}, nil)},
		{id: "title:title.ctldevicename", window: true, open: deviceOpen([]string{"A", "pick:prev", "ctrl+s"}, nil)},
		{id: "title:title.ctldeviceshown", window: true, open: deviceOpen([]string{"A", "pick:prev", "ctrl+s"}, func(*testing.T) string { return "laptop" }, "ctrl+s", "y")},
		{id: "title:title.ctldevicetext", window: true, open: deviceOpen(propose, nil)},
		{id: "title:title.ctldevicerole", window: true, open: deviceOpen(propose, deviceRequestText, "ctrl+s")},
		{id: "title:title.ctldeviceask", window: true, open: deviceOpen(propose, deviceRequestText, "ctrl+s", "pick:next", "ctrl+s")},
		{id: "title:title.ctldevicelist", window: true, open: deviceOpen(propose, deviceRequestText, "ctrl+s", "pick:next", "ctrl+s", "y")},
		{id: "title:title.ctldeviceimport", window: true, open: deviceOpen(list, nil)},
		{id: "title:title.ctldevicetake", window: true, open: deviceOpen(list, deviceListText, "ctrl+s")},
	}
}

func addDeviceModel(t *testing.T, lang i18n.Lang, h *fakeHosts) (*Model, *fakeRoot) {
	t.Helper()
	m, f := controlModel(t, lang, h, wideWidth, 60), &fakeRoot{reports: deviceReports}
	personHost(m)
	m.root = f.hook()
	return m, f
}

func TestAddDeviceMakesTheTextOfThisStationWithSudo(t *testing.T) {
	m, f := addDeviceModel(t, i18n.English, &fakeHosts{res: control.HostsResult{AreaOn: true}})
	contains(t, m, "No host is coupled", "Add device")
	if !strings.Contains(flat(m.render()), "A brings its hosts here") {
		t.Fatalf("the empty list does not name the way:\n%s", m.render())
	}
	send(m, "A", "ctrl+s")
	paste(m, "laptop")
	send(m, "ctrl+s")
	containsDialog(t, m, "Make the text of this control station as the new device laptop?", "$ sudo qhost control device request --output json laptop")
	if len(f.reqs) != 0 {
		t.Fatal("a command ran before the answer")
	}
	send(m, "y")
	contains(t, m, "This device is laptop", "SHA256:demoDemoDemo", devicetext.RequestPrefix)
	send(m, "c")
	if m.modal == nil || toldResult(m) == "" {
		t.Fatalf("copying closed the text:\n%s", m.render())
	}
	contains(t, m, "This device is laptop")
}

func TestAddDeviceProposesOnlyAfterTheAnswerAndGroupsTheHosts(t *testing.T) {
	m, f := addDeviceModel(t, i18n.English, demoGroupHosts())
	req, request, _ := demoDevice(t)
	send(m, "A", "ctrl+s")
	paste(m, devicetext.Wrap(request))
	send(m, "ctrl+s")
	contains(t, m, "laptop", req.Fingerprint(), "please choose")
	send(m, "ctrl+s")
	if len(f.reqs) != 0 || !strings.Contains(shown(m), "Choose the role") {
		t.Fatalf("a role was taken that nobody chose:\n%s", m.render())
	}
	send(m, "pick:next", "pick:next", "down", "pick:next", "ctrl+s")
	want := []string{"device", "propose", "--stdin", "--output", "json", "--role=propose", "--group=Customers"}
	if got := f.lastArgs(t); !slices.Equal(got, append(slices.Clone(want), "--plan")) || string(f.stdins[len(f.stdins)-1]) != request+"\n" {
		t.Fatalf("the look ran %q", got)
	}
	screen := shown(m)
	for _, words := range []string{"Propose the device laptop with the role propose? Hosts that get the proposal: 2.", "gets the proposal: web.example.org, new.example.org", "only with a token: db.example.org:2222",
		"which cannot propose", "an earlier release of Qatlas Host", "Reason of the administrator: not known here", "--confirm"} {
		if !strings.Contains(screen, words) {
			t.Fatalf("the question lacks %q:\n%s", words, screen)
		}
	}
	runs := len(f.built)
	send(m, "n")
	if len(f.built) != runs {
		t.Fatal("a cancelled proposal ran")
	}
}

func TestAddDeviceTakesTheListAndNamesWhatStandsInTheWay(t *testing.T) {
	m, f := addDeviceModel(t, i18n.English, demoHosts())
	_, request, list := demoDevice(t)
	send(m, "A", "pick:next", "ctrl+s")
	paste(m, request)
	send(m, "ctrl+s")
	contains(t, m, "This list cannot be used")
	paste(m, list)
	send(m, "ctrl+s")
	containsDialog(t, m, "Take over the hosts of this list? New ones: 2.", "new: web.example.org, bad.example.org", "another host key at this address: other.example.org", "stays out, rejected: no.example.org")
	send(m, "y")
	if got := string(f.stdins[len(f.stdins)-1]); got != list+"\n" {
		t.Fatalf("standard input %q", got)
	}
	containsDialog(t, m, "The list is taken over", "lets this control station in: web.example.org", "host key changed: bad.example.org")
}

// demoWaitingHosts are hosts of a list: one whose administrator has not decided, one that is down and one that lets this
// station in.
func demoWaitingHosts() *fakeHosts {
	h := demoProposeHosts()
	wait := h.res.Hosts[1]
	wait.State, wait.Reason, wait.Admission, wait.Role = control.HostWaiting, "", control.ProposalOpen, control.StationRolePropose
	down := wait
	down.Name, down.Address, down.Port, down.State, down.Reason = "new.example.org", "new.example.org", 22, control.HostUnreachable, "no-connection"
	h.res.Hosts = []control.HostEntry{h.res.Hosts[0], wait, down}
	return h
}

func TestAWaitingHostShowsItsStandAndIsNotAskedForProposals(t *testing.T) {
	h := demoWaitingHosts()
	m := controlModel(t, i18n.English, h, 200, 60)
	contains(t, m, "waiting for admission: open", "Its view shows the next step")
	send(m, "down", "enter")
	contains(t, m, "has not let this one in yet", "Next step: An administrator of the host compares the key", "ID of this station on the host")
	if screen := m.render(); h.lists != 0 || strings.Contains(screen, "Proposals ─") || strings.Contains(screen, "Install updates") || strings.Contains(screen, "backup keys") {
		t.Fatalf("%d reads of the proposals:\n%s", h.lists, screen)
	}
	// Once the host lets the station in, the open view reads the proposals by itself.
	h.res.Hosts[1].State, h.res.Hosts[1].Admission = control.HostReachable, ""
	send(m, "R", "R")
	if contains(t, m, "Install updates"); h.lists == 0 {
		t.Fatal("the proposals of an admitted host were not read")
	}
	send(m, "esc", "down", "enter")
	contains(t, m, "unreachable", "Admission", "No connection to the address")
}

func TestGoldenControlWaiting(t *testing.T) {
	goldenControl(t, "control.waiting.list", goldenRows+8, demoWaitingHosts)
	goldenControl(t, "control.waiting.host", 34, demoWaitingHosts, "down", "enter")
}

func TestGoldenControlDevice(t *testing.T) {
	for prefix, i := range map[string]int{"control.device.start": 0, "control.device.shown": 2, "control.device.role": 4, "control.device.ask": 5, "control.device.list": 6, "control.device.take": 8} {
		for name, lang := range goldenLangs {
			for size, width := range goldenSizes {
				t.Run(prefix+"."+name+"."+size, func(t *testing.T) {
					m := newTestModel(t, lang, demoBackend(), width, 50)
					deviceDialogCases()[i].open(t, m)
					screen := m.render()
					checkScreen(t, screen, width, 50)
					checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
