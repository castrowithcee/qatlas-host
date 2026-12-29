package stationtui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/crypto/ssh"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

// deviceTexts are the two texts of an invented device, over keys made for the test.
func deviceTexts(t testing.TB) (request, list string) {
	t.Helper()
	signer, _ := pairclienttest.NewKey(t)
	escrow, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if request, err = devicetext.EncodeRequest(devicetext.Request{Name: "laptop", Key: base64.StdEncoding.EncodeToString(signer.PublicKey().Marshal()), Escrow: escrow.Recipient()}); err != nil {
		t.Fatal(err)
	}
	if list, err = devicetext.EncodeList(devicetext.List{Device: ssh.FingerprintSHA256(signer.PublicKey()), Hosts: []devicetext.Host{{Address: "web.example.org", Port: 22,
		HostKeyType: "ssh-ed25519", HostKeyFingerprint: ssh.FingerprintSHA256(signer.PublicKey()), ID: "laptop", Role: control.StationRoleRead, State: control.ProposalOpen}}}); err != nil {
		t.Fatal(err)
	}
	return request, list
}

// deviceAnswer is what fakeStation answers to 'control device', with a host in every stand a person has to act on.
func deviceAnswer(args []string) ([]byte, error) {
	row := func(name, state, outcome, code string) map[string]any {
		return map[string]any{"name": name, "state": state, "outcome": outcome, "code": code, "reason": "an invented reason"}
	}
	out := map[string]any{"name": "laptop", "fingerprint": "SHA256:" + strings.Repeat("Ab1", 14) + "A", "text": devicetext.ListPrefix + strings.Repeat("A", 300) + devicetext.End}
	switch args[2] {
	case "propose":
		out["hosts"] = []any{row("web.example.org", control.DeviceNotProposed, "", ""), row("db.example.org", control.DeviceTokenOnly, "", control.CodeCoupledReadOnly),
			row("old.example.org", control.DeviceTokenOnly, "", control.CodeCoupledUnsupported), row("off.example.org", control.DeviceNotRead, "", control.CodeCoupledUnreachable),
			row("no.example.org", control.ProposalRejected, "", "")}
	case "import":
		out["hosts"] = []any{row("web.example.org", control.ProposalOpen, control.DeviceHostNew, ""), row("db.example.org", control.DeviceAdmitted, control.DeviceHostKept, ""),
			row("no.example.org", control.ProposalRejected, control.DeviceHostSkipped, ""), row("other.example.org", control.ProposalOpen, control.DeviceHostConflict, "")}
	}
	return json.Marshal(out)
}

// newStation is a program whose person made a control station in it.
func newStation(t *testing.T) person {
	t.Helper()
	u := person{t, start(t, english, testConfig(t, english, filepath.Join(t.TempDir(), "control"), nil))}
	u.p.Press("enter")
	paste(u.p, passphrase, passphrase)
	u.p.Press("ctrl+s", "y")
	u.sees("No host is coupled", "add device")
	return u
}

// content is the screen without the columns of the sidebar.
func (u person) content() string {
	lines := strings.Split(ansi.Strip(u.p.View()), "\n")
	for i, line := range lines {
		lines[i] = ansi.TruncateLeft(line, room(u), "")
	}
	return strings.Join(lines, "\n")
}

// reads is sees for texts a window wraps.
func (u person) reads(texts ...string) {
	u.Helper()
	screen := strings.Join(strings.Fields(strings.ReplaceAll(u.content(), "║", " ")), " ")
	for _, text := range texts {
		if !strings.Contains(screen, text) {
			u.Fatalf("the screen does not read %q:\n%s", text, u.p.View())
		}
	}
}

// copies presses the key of the shown text and gives what reaches the clipboard.
func (u person) copies() string {
	u.Helper()
	_, cmd := u.model().Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if cmd == nil {
		u.Fatalf("nothing was copied:\n%s", u.p.View())
	}
	text := fmt.Sprint(cmd())
	// The text is also there to be marked, and stays.
	if shown := strings.Join(strings.Fields(u.content()), ""); !strings.Contains(shown, text) {
		u.Fatalf("the screen does not show the text %q:\n%s", text, u.p.View())
	}
	return text
}

// step opens Add device at the step name, propose or list.
func (u person) step(name string) {
	u.Helper()
	u.p.Press("A")
	form, ok := u.model().windows.Top().(*kittui.Form)
	if !ok {
		u.Fatalf("Add device is not open:\n%s", u.p.View())
	}
	for range 2 {
		if string(form.Values()["step"].Choice) != name {
			u.p.Press("enter", "down", "enter")
		}
	}
	u.p.Press("ctrl+s")
}

// TestAddDevice brings a second control station to a host with real SSH and two real vaults.
func TestAddDevice(t *testing.T) {
	host := pairclienttest.StartInvited(t, "office", "an invented backup key")
	old, device := newStation(t), newStation(t)
	old.pairs(host)

	device.step("name")
	paste(device.p, "Lap Top")
	device.p.Press("ctrl+s")
	device.reads("starts with a letter or digit")
	device.p.Press("esc")
	device.step("name")
	paste(device.p, "laptop")
	device.p.Press("ctrl+s", "y")
	device.reads("This device is laptop", devicetext.RequestPrefix, "SHA256:")
	request := device.copies()
	req, err := devicetext.DecodeRequest(request)
	if err != nil {
		t.Fatalf("copied %q: %v", request, err)
	}
	device.p.Press("esc")

	list := old.proposesDevice(host, request, req.Fingerprint())
	device.takesList(host, list)

	host.Decide(control.ProposalApplied, "")
	device.p.Press("esc", "R")
	device.reads("reachable")
	device.misses("waiting for admission", "Waiting for admission")

	// The second run sends nothing again and has the new state.
	old.p.Press("esc")
	old.step("propose")
	paste(old.p, request)
	old.p.Press("ctrl+s", "enter", "down", "down", "enter", "ctrl+s")
	old.reads("No host gets a proposal now", "applied: "+host.Address)
	if host.DeviceRequests() != 1 {
		t.Fatalf("%d proposals were sent", host.DeviceRequests())
	}
}

// proposesDevice is the way through the second step on the coupled control station; it returns the list.
func (u person) proposesDevice(host *pairclienttest.Invited, request, fingerprint string) string {
	u.Helper()
	u.step("propose")
	paste(u.p, "no text")
	u.p.Press("ctrl+s")
	u.reads("This text cannot be used")
	paste(u.p, devicetext.Wrap(request))
	u.p.Press("ctrl+s")
	u.reads("laptop", fingerprint[:30], "please choose") // the key wraps
	u.p.Press("ctrl+s")
	u.reads("Choose the role the device gets")
	u.p.Press("enter", "down", "down", "enter", "ctrl+s")
	u.reads("Propose the device laptop with the role propose? Hosts that get the proposal: 1.", "gets the proposal: "+host.Address)
	u.misses("sudo", "qhost control")
	if host.DeviceRequests() != 0 {
		u.Fatal("the look sent a proposal")
	}
	u.p.Press("y")
	u.reads("The list of the hosts for laptop", "open: "+host.Address, "Overview > Proposals")
	return u.copies()
}

// takesList is the third step on the new device, whose host waits afterwards.
func (u person) takesList(host *pairclienttest.Invited, list string) {
	u.Helper()
	u.step("list")
	paste(u.p, list)
	u.p.Press("ctrl+s")
	u.reads("Take over the hosts of this list? New ones: 1.", "new: "+host.Address)
	u.p.Press("y")
	u.reads("The list is taken over", "open: "+host.Address, "Next step")
	u.p.Press("esc")
	u.reads("waiting for admission: open", "Its view shows the next step")
	u.p.Press("enter")
	u.reads("has not let this one in yet", "Overview > Proposals")
	u.misses("Reading the proposals", "install updates")
}
