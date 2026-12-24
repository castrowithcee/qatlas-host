package controlcli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/devicetext"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

// deviceOutput is the structured output of the commands about a new device.
type deviceOutput struct {
	Name, Fingerprint, Text string
	Hosts                   []map[string]any
}

func decodeDevice(t *testing.T, stdout string) deviceOutput {
	t.Helper()
	var out deviceOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("%q: %v", stdout, err)
	}
	return out
}

// wantRun checks the exit code of a command and that its output and its messages hold the words.
func wantRun(t *testing.T, code, want int, stdout, stderr string, inStdout, inStderr []string) {
	t.Helper()
	if code != want {
		t.Fatalf("code %d, want %d, stdout %q, stderr %q", code, want, stdout, stderr)
	}
	for text, words := range map[string][]string{stdout: inStdout, stderr: inStderr} {
		for _, w := range words {
			if !strings.Contains(text, w) {
				t.Fatalf("%q lacks %q", text, w)
			}
		}
	}
}

// deviceRuns are the command lines of a coupled control station and of a new device whose text is made.
func deviceRuns(t *testing.T) (host *pairclienttest.Invited, old, device *ownRun, request string) {
	t.Helper()
	host = pairclienttest.StartInvited(t, "office", backupKey)
	old = &ownRun{t: t, dir: filepath.Join(t.TempDir(), "control"), host: host}
	old.redeem()
	device = &ownRun{t: t, dir: filepath.Join(t.TempDir(), "control"), host: host}
	// The first command on the new device makes its station, and the text is all of its standard output.
	code, request, stderr := device.run("", []string{passphrase, passphrase}, "device", "request", "laptop")
	req, err := devicetext.DecodeRequest(request)
	if err != nil || !strings.HasPrefix(request, devicetext.RequestPrefix) {
		t.Fatalf("request: %v, stdout %q, stderr %q", err, request, stderr)
	}
	wantRun(t, code, 0, request, stderr, nil, []string{"laptop", req.Fingerprint()})
	return host, old, device, request
}

func TestWithoutAConfirmationTheDeviceCommandsOnlyShow(t *testing.T) {
	host, old, device, request := deviceRuns(t)
	code, stdout, stderr := old.run(request, []string{passphrase}, "device", "propose", "--role", "propose", "--stdin")
	wantRun(t, code, 2, stdout, stderr, []string{control.DeviceNotProposed}, []string{"laptop", "SHA256:", "--confirm"})
	if strings.Contains(stdout, devicetext.ListPrefix) || host.DeviceRequests() != 0 {
		t.Fatal("a look sent a proposal or printed the list")
	}
	_, list, _ := old.run(request, []string{passphrase}, "device", "propose", "--role", "propose", "--stdin", "--confirm")
	code, stdout, stderr = device.run(list, []string{passphrase}, "device", "import", "--stdin")
	wantRun(t, code, 2, stdout, stderr, []string{control.DeviceHostNew, host.Fingerprint}, nil)
	code, stdout, _ = device.run("", []string{passphrase}, "hosts", "--output", "json")
	if code != 0 || strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("hosts: code %d, stdout %q", code, stdout)
	}
}

func TestANewDeviceIsRequestedProposedAndImportedAtTheCommandLine(t *testing.T) {
	host, old, device, request := deviceRuns(t)
	propose := []string{"device", "propose", "--role", "propose", "--stdin", "--confirm"}
	code, list, stderr := old.run(request, []string{passphrase}, propose...)
	wantRun(t, code, 0, list, stderr, []string{devicetext.ListPrefix}, []string{control.ProposalOpen})
	if !strings.HasPrefix(list, devicetext.ListPrefix) || strings.Contains(stderr, "sudo qhost control device") {
		t.Fatalf("propose: stdout %q, stderr %q", list, stderr)
	}
	code, stdout, stderr := device.run(list, []string{passphrase}, "device", "import", "--stdin", "--confirm", "--output", "json")
	wantRun(t, code, 0, stdout, stderr, []string{"administrator"}, nil)
	if got := decodeDevice(t, stdout); len(got.Hosts) != 1 || got.Hosts[0]["state"] != control.ProposalOpen {
		t.Fatalf("import = %+v", got)
	}
	code, stdout, stderr = device.run("", []string{passphrase}, "hosts")
	wantRun(t, code, 0, stdout, stderr, []string{control.HostWaiting, "not admitted"}, nil)
	host.Decide(control.ProposalApplied, "")
	device.hosts()

	code, stdout, stderr = old.run(request, []string{passphrase}, append(propose, "--output", "json")...)
	wantRun(t, code, 0, stdout, stderr, nil, nil)
	if got := decodeDevice(t, stdout); got.Text == "" || got.Name != "laptop" || got.Hosts[0]["state"] != control.ProposalApplied || got.Hosts[0]["submitted"] != false {
		t.Fatalf("again = %+v", got)
	}
}

func TestTheDeviceCommandsRefuseWhatTheyCannotUse(t *testing.T) {
	b := newFake(false, nil)
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"device", "request", "Lap Top"}, 2, "lowercase letters"},
		{[]string{"device", "propose", "--stdin"}, 2, "--role is required"},
		{[]string{"device", "propose", "--role", "admin", "--stdin"}, 2, "--role is required"},
		{[]string{"device", "propose", "--role", "read"}, 2, "--stdin"},
		{[]string{"device", "propose", "--role", "read", "--stdin"}, 2, "no text was entered"},
		{[]string{"device", "request", "laptop", "--agent"}, 1, "not for an agent"},
		{[]string{"device", "propose", "--role", "read", "--stdin", "--agent"}, 1, "not for an agent"},
		{[]string{"device", "import", "--stdin", "--agent"}, 1, "not for an agent"},
	} {
		if code, _, stderr := runControl(t, b, terminalOf(), c.args...); code != c.code || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: code %d, stderr %q", c.args, code, stderr)
		}
	}
	if len(*b.asked) != 0 || *b.opened != 0 {
		t.Fatalf("asked %v, opened %d times", *b.asked, *b.opened)
	}
	run := &ownRun{t: t, dir: existingStation(t)}
	for text, want := range map[string]string{
		"qhost-hosts-AAAA.\n": "damaged", "qhost-device-AAAA.\n": "the text of a new device", "qhost-hosts-AAAA\n": "not complete", "\x1b[31m\n": "no text of qhost",
		"qhost-hosts-" + strings.Repeat("A", devicetext.MaxSize) + ".\n": "too large",
	} {
		code, _, stderr := run.run(text, nil, "device", "import", "--stdin", "--confirm")
		if code != 2 || !strings.Contains(stderr, want) || strings.Contains(stderr, "\x1b") || len(run.asked) != 0 {
			t.Errorf("%.20q: code %d, asked %v, stderr %q", text, code, run.asked, stderr)
		}
	}
}

func TestEachHostThatTakesNoDeviceNamesItsNextStepWithoutTheTextOfTheHost(t *testing.T) {
	hosts := []control.DeviceHost{
		{Name: "a", State: control.DeviceTokenOnly, Code: control.CodeCoupledReadOnly},
		{Name: "b", State: control.DeviceTokenOnly, Code: control.CodeCoupledUnsupported},
		{Name: "c", State: control.DeviceNotRead, Code: control.CodeCoupledUnreachable},
		{Name: "d", State: control.DeviceNotRead, Code: control.CodeRelayDenied},
		{Name: "e", State: control.DeviceUnclear, Code: control.CodeCoupledUnclear},
		{Name: "f", State: control.DeviceNotProposed, Code: control.CodeCoupledRefused, Message: "taken\x1b[31m"},
		{Name: "g", State: control.ProposalRejected, Message: "no"},
	}
	want := []string{"a token", "Update qhost", "run this command again", "qrelay", "nothing twice", "another name", "refused the device"}
	rows := deviceHosts(newFake(true, nil), "table", hosts).Rows
	for i, row := range rows {
		if step := row["next_step"].(string); !strings.Contains(step, want[i]) {
			t.Errorf("%s: %q, want %q", hosts[i].Name, step, want[i])
		}
	}
	if rows[5]["code"] != control.CodeCoupledRefused {
		t.Errorf("code = %q", rows[5]["code"])
	}
	if strings.Contains(rows[5]["reason"].(string), "\x1b") {
		t.Errorf("reason = %q", rows[5]["reason"])
	}
	for _, state := range []string{control.ProposalOpen, control.ProposalRejected, control.ProposalFailed, control.ProposalWithdrawn, control.ProposalExpired,
		control.DeviceUnclear, control.DeviceTokenOnly, control.DeviceNotProposed, control.DeviceNotRead, control.ProposalApplied} {
		if importedStep(newFake(false, nil), control.DeviceImportHost{State: state}) == "" {
			t.Errorf("a host in the state %s has no next step", state)
		}
	}
}
